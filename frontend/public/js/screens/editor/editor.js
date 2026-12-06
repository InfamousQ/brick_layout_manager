// Module editor (ui/02, spec/03 section 3; Claude Design "LEGO Module Editor –
// mobile design"). Phone: grid on top, rectangle list in a bottom sheet;
// desktop: the list in a side panel. Every edit goes through commit(), which
// keeps the undo history and starts the autosave (tech/02).

import { api } from '../../core/api.js';
import { h } from '../../core/dom.js';
import { createHistory } from '../../core/history.js';
import { navigate, setLeaveGuard } from '../../core/router.js';
import { createAutosave } from '../../core/save.js';
import { session } from '../../core/session.js';
import { createStore } from '../../core/store.js';
import { colourHex, colourOf } from '../../model/colours.js';
import {
  addRect, duplicateRect, findRect, moveCorner, moveRectTo, rectFromCorners, removeRect, reorder, resize,
  setRectColour, setRectNote, setRectValue, toSaved, topRectAt, withIds,
} from '../../model/module.js';
import { colourPicker, recentColours, rememberColour } from '../../ui/colour-picker.js';
import { confirmDialog } from '../../ui/dialog.js';
import { icon } from '../../ui/icons.js';
import { countText, visibilityBadge } from '../../ui/module-card.js';
import { showToast } from '../../ui/toast.js';
import { copyModuleLink } from '../my-modules.js';
import { showChangedElsewhere } from './changed-elsewhere.js';
import { openDetailsSheet } from './details-sheet.js';
import { createGrid } from './grid.js';
import { renderRectList } from './rect-list.js';

const SAVE_TEXT = {
  saved: 'Saved',
  saving: 'Saving…',
  retrying: 'Not saved – retrying',
  error: 'Not saved',
  conflict: 'Not saved',
};

const finePointer = () => window.matchMedia('(pointer: fine)').matches;

export function mount(root, { id }) {
  const user = session.user;
  if (!user) {
    navigate(`/sign-in?next=${encodeURIComponent(location.pathname)}`, { replace: true });
    return;
  }
  document.body.classList.add('is-editor');
  let alive = true;
  let teardown = () => {};

  const status = h('p', { class: 'muted', role: 'status' }, 'Loading…');
  root.append(h('div', { class: 'editor-message' }, status));

  api('GET', `/api/modules/${encodeURIComponent(id)}`)
    .then(({ module }) => {
      if (!alive) return;
      if (module.owner.id !== user.id) {
        showMessage('Only the owner can edit this module', h('a', { href: `/m/${encodeURIComponent(id)}` }, 'View the module'));
        return;
      }
      teardown = build(root, module);
    })
    .catch((err) => {
      if (!alive) return;
      showMessage(err.status === 404 ? 'Module not found' : 'Something went wrong',
        err.status === 404 ? h('a', { href: '/modules' }, 'Go to My modules') : err.message);
    });

  function showMessage(title, body) {
    document.body.classList.remove('is-editor');
    root.replaceChildren(h('div', { class: 'editor-message' }, h('h1', {}, title), h('p', {}, body)));
  }

  return () => {
    alive = false;
    document.body.classList.remove('is-editor');
    teardown();
  };
}

function build(root, loaded) {
  const id = encodeURIComponent(loaded.id);
  let alive = true;
  let base = loaded.updatedAt; // the version the next save starts from (rule 59)
  const history = createHistory();

  const store = createStore({
    module: withIds(loaded),
    visibility: loaded.visibility,
    selectedId: null,
    mode: 'select',          // 'select' | 'draw'
    pendingCorner: null,     // first corner while drawing
    activeCorner: null,      // 'tl' | 'tr' | 'bl' | 'br' | 'move' – waiting for a tap on the grid
    drawColour: recentColours()[0] ?? 'brick-yellow',
    preview: null,           // the module while a drag is in progress
    saveStatus: 'saved',
    saveMessage: '',
  });
  const get = store.get;

  // --- Saving (rules 14–16, 59, 64) ------------------------------------------------

  const autosave = createAutosave({
    save: () => api('PUT', `/api/modules/${id}`, { ...toSaved(get().module), baseUpdatedAt: base }),
    onSaved: (res) => {
      base = res.module.updatedAt;
      store.set({ visibility: res.module.visibility });
      if (res.madeHidden) showToast('The module is empty, so it’s now hidden.');
    },
    onStatus: (saveStatus, saveMessage) => store.set({ saveStatus, saveMessage }),
    onConflict: () => {
      if (alive) showChangedElsewhere(reload);
    },
  });

  async function reload() {
    const { module } = await api('GET', `/api/modules/${id}`);
    base = module.updatedAt;
    history.clear(); // US-3.13
    autosave.reset();
    store.set({
      module: withIds(module), visibility: module.visibility, selectedId: null, mode: 'select',
      pendingCorner: null, activeCorner: null, preview: null,
    });
    grid.fit();
  }

  // --- Edits -------------------------------------------------------------------

  function commit(module, extra = {}) {
    const s = get();
    if (module !== s.module) {
      history.push({ module: s.module, selectedId: s.selectedId });
      autosave.changed();
    }
    store.set({ module, preview: null, ...extra });
  }

  function restore(snapshot) {
    if (!snapshot) return;
    const keep = findRect(snapshot.module, get().selectedId) ? get().selectedId : null;
    store.set({ module: snapshot.module, selectedId: keep, activeCorner: null, pendingCorner: null, preview: null });
    autosave.changed();
  }
  const undo = () => restore(history.undo({ module: get().module, selectedId: get().selectedId }));
  const redo = () => restore(history.redo({ module: get().module, selectedId: get().selectedId }));

  function setMode(mode) {
    store.set({ mode, pendingCorner: null, activeCorner: null, selectedId: mode === 'draw' ? null : get().selectedId });
  }

  function createRect(a, b) {
    const s = get();
    rememberColour(s.drawColour);
    const { module, id: newId } = addRect(s.module, { ...rectFromCorners(a, b), colour: s.drawColour });
    // The new rectangle is selected and the editor returns to selecting (US-3.1).
    commit(module, { selectedId: newId, mode: 'select', pendingCorner: null });
  }

  const actions = {
    select: (rid) => store.set({ selectedId: rid, activeCorner: null, mode: 'select', pendingCorner: null }),
    setValue: (rid, key, v) => commit(setRectValue(get().module, rid, key, v)),
    setColour: (rid, key) => commit(setRectColour(get().module, rid, key), { drawColour: key }),
    setNote: (rid, text) => {
      const r = findRect(get().module, rid);
      if (r && (r.note ?? '') !== text) commit(setRectNote(get().module, rid, text));
    },
    reorder: (rid, how) => commit(reorder(get().module, rid, how)),
    duplicate: (rid) => {
      // The copy is selected with Move on grid on, so the next tap places it (ui/02).
      const { module, id: copyId } = duplicateRect(get().module, rid);
      if (copyId) commit(module, { selectedId: copyId, activeCorner: 'move' });
    },
    toggleMove: () => store.set({ activeCorner: get().activeCorner === 'move' ? null : 'move' }),
    remove: (rid) => commit(removeRect(get().module, rid), { selectedId: null, activeCorner: null }),
  };

  // --- Grid input --------------------------------------------------------------------

  let drag = null; // { kind, base, offset, startedPending }

  function onTap(info) {
    const s = get();
    if (s.mode === 'draw') {
      if (!info.stud) return;
      if (!s.pendingCorner) store.set({ pendingCorner: info.stud });
      else createRect(s.pendingCorner, info.stud); // the same stud twice is 1 × 1 (rule 13)
      return;
    }
    const sel = s.selectedId ? findRect(s.module, s.selectedId) : null;
    if (sel && info.handle) {
      store.set({ activeCorner: s.activeCorner === info.handle ? null : info.handle });
      return;
    }
    if (sel && s.activeCorner) {
      const module = s.activeCorner === 'move'
        ? moveRectTo(s.module, sel.id, info.nearest.x, info.nearest.y)
        : moveCorner(s.module, sel.id, s.activeCorner, info.nearest);
      commit(module, { activeCorner: null });
      return;
    }
    const hit = info.stud ? topRectAt(s.module, info.stud.x, info.stud.y) : null;
    store.set({ selectedId: hit, activeCorner: null });
  }

  // Desktop: drag to draw, drag a handle to resize, drag a rectangle to move it (ui/02).
  function onDragStart(info) {
    const s = get();
    if (s.mode === 'draw') {
      if (!info.stud && !s.pendingCorner) return false;
      drag = { kind: 'draw', startedPending: !!s.pendingCorner, start: s.pendingCorner ?? info.stud };
      if (!s.pendingCorner) store.set({ pendingCorner: info.stud });
      return true;
    }
    const sel = s.selectedId ? findRect(s.module, s.selectedId) : null;
    if (sel && info.handle) {
      drag = { kind: 'corner', corner: info.handle, base: s.module };
      store.set({ activeCorner: info.handle });
      return true;
    }
    const hitId = info.stud ? topRectAt(s.module, info.stud.x, info.stud.y) : null;
    const target = hitId ? findRect(s.module, hitId) : null;
    if (!target) return false;
    drag = { kind: 'move', id: target.id, base: s.module, offset: { x: info.stud.x - target.x, y: info.stud.y - target.y } };
    store.set({ selectedId: target.id, activeCorner: 'move' });
    return true;
  }

  function dragResult(info) {
    if (drag.kind === 'corner') return moveCorner(drag.base, get().selectedId, drag.corner, info.nearest);
    if (drag.kind === 'move') return moveRectTo(drag.base, drag.id, info.nearest.x - drag.offset.x, info.nearest.y - drag.offset.y);
    return null;
  }

  function onDragMove(info) {
    if (!drag) return;
    if (drag.kind === 'draw') grid.redraw(); // the preview follows the mouse
    else store.set({ preview: dragResult(info) });
  }

  function onDragEnd(info) {
    if (!drag) return;
    const d = drag;
    drag = null;
    if (d.kind === 'draw') {
      const end = info.nearest;
      if (d.startedPending || end.x !== d.start.x || end.y !== d.start.y) createRect(d.start, end);
      return;
    }
    const module = dragResult(info);
    const moved = JSON.stringify(findRect(module, get().selectedId)) !== JSON.stringify(findRect(d.base, get().selectedId));
    if (moved) commit(module, { activeCorner: null });
    else store.set({ preview: null, activeCorner: null });
  }

  const grid = createGrid({ getState: get, onTap, onDragStart, onDragMove, onDragEnd });

  // --- Header, toolbar, hint ---------------------------------------------------------

  const back = h('a', { href: '/modules', class: 'icon-btn', 'aria-label': 'Back to My modules' }, icon('chevron-left', 22));
  back.addEventListener('click', async (e) => {
    e.preventDefault();
    e.stopPropagation();
    await autosave.flush(); // leave as soon as the latest change is saved
    navigate('/modules');
  });

  const nameText = h('span', { class: 'ed-name' });
  const subText = h('span', { class: 'ed-sub' });
  const titleBtn = h('button', { type: 'button', class: 'ed-title' },
    h('span', { class: 'ed-name-line' }, nameText, icon('pencil', 16)),
    subText,
  );
  titleBtn.addEventListener('click', openDetails);
  const saveLabel = h('span', { class: 'save-status', role: 'status', 'aria-live': 'polite' });

  const selectBtn = h('button', { type: 'button' }, icon('select'), 'Select');
  const drawBtn = h('button', { type: 'button' }, icon('draw'), 'Draw');
  selectBtn.addEventListener('click', () => setMode('select'));
  drawBtn.addEventListener('click', () => setMode('draw'));
  const undoBtn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Undo' }, icon('undo', 22));
  const redoBtn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Redo' }, icon('redo', 22));
  undoBtn.addEventListener('click', undo);
  redoBtn.addEventListener('click', redo);

  const hintText = h('span', { class: 'ed-hint-text' });
  const hintColour = h('span', { class: 'ed-hint-colour' });
  const cancelBtn = h('button', { type: 'button', class: 'btn btn-secondary ed-cancel' }, 'Cancel');
  cancelBtn.addEventListener('click', () => store.set({ pendingCorner: null, activeCorner: null }));

  const listEl = h('ul', { class: 'rect-list' });
  const countEl = h('span', { class: 'muted' });
  const drawColourBox = h('div', { class: 'draw-colour' });
  const listScroll = h('div', { class: 'ed-list-scroll' }, drawColourBox, listEl);

  const editor = h('div', { class: 'editor' },
    h('header', { class: 'ed-header' }, back, titleBtn, saveLabel),
    h('div', { class: 'ed-body' },
      h('div', { class: 'ed-main' },
        h('div', { class: 'ed-toolbar' },
          h('div', { class: 'segmented', role: 'group', 'aria-label': 'Editing mode' }, selectBtn, drawBtn),
          h('span', { class: 'ed-spacer' }),
          undoBtn, redoBtn,
        ),
        h('div', { class: 'ed-hint' }, hintText, hintColour, cancelBtn),
        grid.el,
      ),
      h('section', { class: 'ed-panel', 'aria-label': 'Rectangles' },
        h('div', { class: 'ed-panel-head' },
          h('h2', {}, 'Rectangles ', countEl),
          h('span', { class: 'ed-panel-note' }, 'Top of list is drawn on top'),
        ),
        listScroll,
      ),
    ),
  );
  root.replaceChildren(editor);

  // --- Rendering ---------------------------------------------------------------------

  function hint(s) {
    const fine = finePointer();
    if (s.mode === 'draw') {
      if (!s.pendingCorner) return fine ? 'Click the first corner, or drag out the rectangle' : 'Tap the first corner of the new rectangle';
      return 'Tap the opposite corner – the same stud again makes 1 × 1';
    }
    if (s.activeCorner === 'move') return 'Tap where the top-left corner should go';
    if (s.activeCorner) return 'Tap the stud where this corner should go';
    if (s.selectedId) return fine ? 'Drag a corner or the rectangle, or edit the values' : 'Tap a corner handle to move it, or edit below';
    return s.module.rectangles.length ? 'Tap a rectangle to select it' : 'Choose Draw to add the first rectangle';
  }

  function renderChrome(s) {
    const m = s.module;
    const shownName = m.name || 'Untitled module';
    nameText.textContent = shownName;
    document.title = `${shownName} – Brick Layout Manager`;
    subText.replaceChildren(`${m.width} × ${m.height} studs · `, visibilityBadge(s.visibility));
    titleBtn.setAttribute('aria-label', `${shownName}, ${m.width} × ${m.height} studs, ${s.visibility === 'public' ? 'public' : 'hidden'}. Module details`);

    saveLabel.textContent = s.saveStatus === 'error' && s.saveMessage ? `Not saved – ${s.saveMessage}` : SAVE_TEXT[s.saveStatus];
    saveLabel.dataset.status = s.saveStatus;

    selectBtn.setAttribute('aria-pressed', s.mode === 'select' ? 'true' : 'false');
    drawBtn.setAttribute('aria-pressed', s.mode === 'draw' ? 'true' : 'false');
    undoBtn.disabled = !history.canUndo;
    redoBtn.disabled = !history.canRedo;

    hintText.textContent = hint(s);
    cancelBtn.hidden = !(s.pendingCorner || s.activeCorner);
    if (s.mode === 'draw') {
      const chip = h('span', { class: 'chip', 'aria-hidden': 'true' });
      chip.style.background = colourHex(s.drawColour);
      hintColour.replaceChildren(chip, colourOf(s.drawColour)?.name ?? '');
      hintColour.hidden = false;
    } else {
      hintColour.hidden = true;
    }
    countEl.textContent = String(m.rectangles.length);
  }

  function renderList(s, prev) {
    // Keep focus on the same control when the list is rebuilt.
    const focusId = document.activeElement?.id;
    if (s.mode === 'draw') {
      drawColourBox.replaceChildren(colourPicker({
        title: 'Colour for new rectangles', value: s.drawColour, idPrefix: 'draw',
        onPick: (key) => store.set({ drawColour: key }),
      }));
      drawColourBox.hidden = false;
      if (prev?.mode !== 'draw') listScroll.scrollTop = 0; // show the colour for new rectangles
    } else {
      drawColourBox.hidden = true;
      drawColourBox.replaceChildren();
    }
    renderRectList(listEl, s, actions);
    if (!s.module.rectangles.length) {
      listEl.append(h('li', { class: 'muted rect-empty' }, s.mode === 'draw' ? 'Tap two corners on the grid.' : 'No rectangles yet.'));
    }
    if (focusId && document.activeElement?.id !== focusId) document.getElementById(focusId)?.focus();
    // Selecting on the grid scrolls the list to the row (ui/02).
    if (s.selectedId && s.selectedId !== prev?.selectedId) {
      document.getElementById(`row-${s.selectedId}`)?.closest('li')?.scrollIntoView({ block: 'nearest' });
    }
  }

  store.subscribe((s, prev) => {
    renderChrome(s);
    grid.redraw();
    if (s.module !== prev.module || s.selectedId !== prev.selectedId || s.mode !== prev.mode
        || s.drawColour !== prev.drawColour || s.activeCorner !== prev.activeCorner) {
      renderList(s, prev);
    }
  });
  renderChrome(get());
  renderList(get(), null);

  // --- Module details ------------------------------------------------------------------

  function openDetails() {
    store.set({ pendingCorner: null, activeCorner: null });
    openDetailsSheet({
      getState: get,
      setDetails: (changes) => {
        const m = get().module;
        if (Object.entries(changes).some(([k, v]) => m[k] !== v)) commit({ ...m, ...changes });
      },
      resize: (w, hgt) => {
        const module = resize(get().module, w, hgt);
        commit(module, { selectedId: findRect(module, get().selectedId) ? get().selectedId : null });
      },
      setVisibility: async (visibility) => {
        // The server checks the saved rectangles (rule 64), so save first.
        if (!(await autosave.flush())) throw new Error('The latest changes aren’t saved yet. Try again in a moment.');
        const { module } = await api('PUT', `/api/modules/${id}/visibility`, { visibility });
        store.set({ visibility: module.visibility });
      },
      copyLink: () => copyModuleLink({ id: loaded.id, visibility: get().visibility }),
      deleteModule: async () => {
        const m = get().module;
        const ok = await confirmDialog({
          title: `Delete “${m.name || 'Untitled module'}”?`,
          text: `The module and its ${countText(m.rectangles.length, 'rectangle', 'rectangles')} are deleted permanently.`,
        });
        if (!ok) return false;
        autosave.stop();
        try {
          await api('DELETE', `/api/modules/${id}`);
        } catch (err) {
          showToast(err.message);
          return false;
        }
        navigate('/modules', { force: true });
        return true;
      },
    });
  }

  // --- Keyboard (ui/01) ------------------------------------------------------------------

  function onKey(e) {
    if (document.querySelector('dialog[open]')) return;
    const typing = e.target.closest?.('input, textarea, select');
    const mod = e.ctrlKey || e.metaKey;
    if (mod && e.key.toLowerCase() === 'z' && !typing) {
      e.preventDefault();
      if (e.shiftKey) redo();
      else undo();
      return;
    }
    if (mod && e.key.toLowerCase() === 'y' && !typing) {
      e.preventDefault();
      redo();
      return;
    }
    if (typing || mod || e.altKey) return;
    const s = get();
    if (e.key === 'Escape') {
      if (s.pendingCorner || s.activeCorner) store.set({ pendingCorner: null, activeCorner: null });
      else store.set({ selectedId: null });
      return;
    }
    if (!s.selectedId || s.mode !== 'select') return;
    const r = findRect(s.module, s.selectedId);
    const step = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key];
    if (step && r && !e.target.closest?.('button')) {
      e.preventDefault();
      commit(moveRectTo(s.module, r.id, r.x + step[0], r.y + step[1]));
    } else if (e.key === 'Delete' || (e.key === 'Backspace' && !e.target.closest?.('button'))) {
      e.preventDefault();
      actions.remove(s.selectedId);
    }
  }
  document.addEventListener('keydown', onKey);

  // --- Leaving with unsaved changes (rule 16) -----------------------------------------

  const unsavedQuestion = 'Your latest changes aren’t saved yet. Leave anyway?';
  setLeaveGuard(() => !autosave.pending() || window.confirm(unsavedQuestion));
  function onBeforeUnload(e) {
    if (autosave.pending()) {
      e.preventDefault();
      e.returnValue = '';
    }
  }
  window.addEventListener('beforeunload', onBeforeUnload);

  return () => {
    alive = false;
    autosave.stop();
    grid.destroy();
    document.removeEventListener('keydown', onKey);
    window.removeEventListener('beforeunload', onBeforeUnload);
  };
}
