// Module editor (ui/02, spec/03 section 3; Claude Design "LEGO Module Editor –
// mobile design"). Phone: grid on top, plate list in a bottom sheet;
// desktop: the list in a side panel. Every edit goes through commit(), which
// keeps the undo history and starts the autosave (tech/02).

import { api } from '../../core/api.js';
import { h } from '../../core/dom.js';
import { t } from '../../core/i18n.js';
import { createHistory } from '../../core/history.js';
import { navigate, setLeaveGuard } from '../../core/router.js';
import { createAutosave } from '../../core/save.js';
import { session } from '../../core/session.js';
import { createStore } from '../../core/store.js';
import { colourHex, colourOf } from '../../model/colours.js';
import {
  addPlate, duplicatePlate, findPlate, moveCorner, movePlateTo, plateFromCorners, removePlate, reorder, resize,
  setPlateColour, setPlateNote, setPlateStuds, setPlateValue, toSaved, topPlateAt, withIds,
} from '../../model/module.js';
import { colourPicker, recentColours, rememberColour } from '../../ui/colour-picker.js';
import { confirmDialog } from '../../ui/dialog.js';
import { icon } from '../../ui/icons.js';
import { visibilityBadge } from '../../ui/module-card.js';
import { showToast } from '../../ui/toast.js';
import { copyModuleLink, deleteModuleText } from '../my-modules.js';
import { showChangedElsewhere } from './changed-elsewhere.js';
import { openDetailsSheet } from './details-sheet.js';
import { createGrid } from './grid.js';
import { renderPlateList } from './plate-list.js';

const SAVE_TEXT = {
  saved: 'editor.saved',
  saving: 'editor.saving',
  retrying: 'editor.retrying',
  error: 'editor.notSaved',
  conflict: 'editor.notSaved',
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

  const status = h('p', { class: 'muted', role: 'status' }, t('common.loading'));
  root.append(h('div', { class: 'editor-message' }, status));

  api('GET', `/api/modules/${encodeURIComponent(id)}`)
    .then(({ module }) => {
      if (!alive) return;
      if (module.owner.id !== user.id) {
        showMessage(t('editor.onlyOwner'), h('a', { href: `/m/${encodeURIComponent(id)}` }, t('editor.viewModule')));
        return;
      }
      teardown = build(root, module);
    })
    .catch((err) => {
      if (!alive) return;
      showMessage(err.status === 404 ? t('moduleView.notFoundTitle') : t('common.somethingWrong'),
        err.status === 404 ? h('a', { href: '/modules' }, t('editor.goMyModules')) : err.message);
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
    copies: loaded.copies ?? 1, // rule 94; saved on its own, not with the plates
    commentsOn: loaded.commentsOn !== false, // rule 96; saved on its own too
    selectedId: null,
    drawing: false,          // "Draw new plate" is on; otherwise taps select (ui/02)
    pendingCorner: null,     // first corner while drawing
    activeCorner: null,      // 'tl' | 'tr' | 'bl' | 'br' – the corner handle being dragged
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
      if (res.madeHidden) showToast(t('editor.madeHidden'));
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
      module: withIds(module), visibility: module.visibility, copies: module.copies ?? 1, commentsOn: module.commentsOn !== false,
      selectedId: null, drawing: false,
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
    const keep = findPlate(snapshot.module, get().selectedId) ? get().selectedId : null;
    store.set({ module: snapshot.module, selectedId: keep, activeCorner: null, pendingCorner: null, preview: null });
    autosave.changed();
  }
  const undo = () => restore(history.undo({ module: get().module, selectedId: get().selectedId }));
  const redo = () => restore(history.redo({ module: get().module, selectedId: get().selectedId }));

  // Drawing a new plate is the only mode; the editor otherwise selects.
  function setDrawing(on) {
    store.set({ drawing: on, pendingCorner: null, activeCorner: null, selectedId: on ? null : get().selectedId });
  }

  function createPlate(a, b) {
    const s = get();
    rememberColour(s.drawColour);
    const { module, id: newId } = addPlate(s.module, { ...plateFromCorners(a, b), colour: s.drawColour });
    // The new plate is selected and drawing ends (US-3.1).
    commit(module, { selectedId: newId, drawing: false, pendingCorner: null });
  }

  const actions = {
    select: (rid) => store.set({ selectedId: rid, activeCorner: null, drawing: false, pendingCorner: null }),
    setValue: (rid, key, v) => commit(setPlateValue(get().module, rid, key, v)),
    setColour: (rid, key) => commit(setPlateColour(get().module, rid, key), { drawColour: key }),
    setStuds: (rid, on) => commit(setPlateStuds(get().module, rid, on)),
    setNote: (rid, text) => {
      const r = findPlate(get().module, rid);
      if (r && (r.note ?? '') !== text) commit(setPlateNote(get().module, rid, text));
    },
    reorder: (rid, how) => commit(reorder(get().module, rid, how)),
    duplicate: (rid) => {
      // The copy is selected, ready for its corners or values to be changed (ui/02).
      const { module, id: copyId } = duplicatePlate(get().module, rid);
      if (copyId) commit(module, { selectedId: copyId });
    },
    remove: (rid) => commit(removePlate(get().module, rid), { selectedId: null, activeCorner: null }),
  };

  // --- Grid input --------------------------------------------------------------------

  let drag = null; // { kind, base, corner, start, startedPending }

  // Tapping the grid draws only while drawing a new plate. Otherwise it
  // only selects: a plate is changed by dragging its corner handles or
  // editing its values (US-3.5).
  function onTap(info) {
    const s = get();
    if (s.drawing) {
      if (!info.stud) return;
      if (!s.pendingCorner) store.set({ pendingCorner: info.stud });
      else createPlate(s.pendingCorner, info.stud); // the same stud twice is 1 × 1 (rule 13)
      return;
    }
    if (info.handle) return; // a tap on a handle keeps the selection
    const hit = info.stud ? topPlateAt(s.module, info.stud.x, info.stud.y) : null;
    store.set({ selectedId: hit, activeCorner: null });
  }

  // Drag a corner handle to resize (mouse, pen or finger); with a mouse or pen,
  // drag while drawing a new plate (ui/02). The grid only starts a touch drag on a handle.
  function onDragStart(info) {
    const s = get();
    if (s.drawing) {
      if (!info.stud && !s.pendingCorner) return false;
      drag = { kind: 'draw', startedPending: !!s.pendingCorner, start: s.pendingCorner ?? info.stud };
      if (!s.pendingCorner) store.set({ pendingCorner: info.stud });
      return true;
    }
    const sel = s.selectedId ? findPlate(s.module, s.selectedId) : null;
    if (sel && info.handle) {
      drag = { kind: 'corner', corner: info.handle, base: s.module };
      store.set({ activeCorner: info.handle });
      return true;
    }
    return false;
  }

  function dragResult(d, info) {
    return moveCorner(d.base, get().selectedId, d.corner, info.nearest);
  }

  function onDragMove(info) {
    if (!drag) return;
    if (drag.kind === 'draw') grid.redraw(); // the preview follows the mouse
    else store.set({ preview: dragResult(drag, info) });
  }

  function onDragEnd(info) {
    if (!drag) return;
    const d = drag;
    drag = null;
    if (d.kind === 'draw') {
      const end = info.nearest;
      if (d.startedPending || end.x !== d.start.x || end.y !== d.start.y) createPlate(d.start, end);
      return;
    }
    const module = dragResult(d, info);
    const moved = JSON.stringify(findPlate(module, get().selectedId)) !== JSON.stringify(findPlate(d.base, get().selectedId));
    if (moved) commit(module, { activeCorner: null });
    else store.set({ preview: null, activeCorner: null });
  }

  const grid = createGrid({ getState: get, onTap, onDragStart, onDragMove, onDragEnd });

  // --- Header, toolbar, hint ---------------------------------------------------------

  const back = h('a', { href: '/modules', class: 'icon-btn', 'aria-label': t('editor.back') }, icon('chevron-left', 22));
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

  // "Draw new plate" is the first item of the plate list (ui/02);
  // pressed again, it stops drawing.
  const drawBtn = h('button', { type: 'button', class: 'draw-new', 'aria-pressed': 'false' });
  drawBtn.addEventListener('click', () => setDrawing(!get().drawing));
  const undoBtn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': t('editor.undo') }, icon('undo', 22));
  const redoBtn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': t('editor.redo') }, icon('redo', 22));
  undoBtn.addEventListener('click', undo);
  redoBtn.addEventListener('click', redo);

  const hintText = h('span', { class: 'ed-hint-text' });
  const hintColour = h('span', { class: 'ed-hint-colour' });
  const cancelBtn = h('button', { type: 'button', class: 'btn btn-secondary ed-cancel' }, t('common.cancel'));
  cancelBtn.addEventListener('click', () => setDrawing(false));

  const listEl = h('ul', { class: 'plate-list' });
  const countEl = h('span', { class: 'muted' });
  const drawColourBox = h('div', { class: 'draw-colour' });
  const listScroll = h('div', { class: 'ed-list-scroll' }, drawBtn, drawColourBox, listEl);

  const editor = h('div', { class: 'editor' },
    h('header', { class: 'ed-header' }, back, titleBtn, saveLabel, h('span', { class: 'ed-undo' }, undoBtn, redoBtn)),
    h('div', { class: 'ed-body' },
      h('div', { class: 'ed-main' },
        h('div', { class: 'ed-hint' }, hintText, hintColour, cancelBtn),
        grid.el,
      ),
      h('section', { class: 'ed-panel', 'aria-label': t('editor.plates') },
        h('div', { class: 'ed-panel-head' },
          h('h2', {}, `${t('editor.plates')} `, countEl),
          h('span', { class: 'ed-panel-note' }, t('editor.topOnTop')),
        ),
        listScroll,
      ),
    ),
  );
  root.replaceChildren(editor);

  // --- Rendering ---------------------------------------------------------------------

  function hint(s) {
    const fine = finePointer();
    if (s.drawing) {
      if (!s.pendingCorner) return t(fine ? 'editor.hintFirstCornerMouse' : 'editor.hintFirstCorner');
      return t('editor.hintSecondCorner');
    }
    if (s.selectedId) return t(fine ? 'editor.hintSelectedMouse' : 'editor.hintSelected');
    return t(s.module.plates.length ? 'editor.hintSelect' : 'editor.hintEmpty');
  }

  function renderChrome(s) {
    const m = s.module;
    const shownName = m.name || t('common.untitledModule');
    const size = t('size.studs', { width: m.width, height: m.height });
    nameText.textContent = shownName;
    document.title = t('common.pageTitle', { name: shownName });
    subText.replaceChildren(`${size} · `, visibilityBadge(s.visibility));
    titleBtn.setAttribute('aria-label', t(s.visibility === 'public' ? 'editor.titlePublic' : 'editor.titleHidden', { name: shownName, size }));

    saveLabel.textContent = s.saveStatus === 'error' && s.saveMessage
      ? t('editor.notSavedBecause', { reason: s.saveMessage })
      : t(SAVE_TEXT[s.saveStatus]);
    saveLabel.dataset.status = s.saveStatus;

    drawBtn.setAttribute('aria-pressed', s.drawing ? 'true' : 'false');
    drawBtn.replaceChildren(...(s.drawing ? [icon('close'), t('editor.cancelDrawing')] : [icon('draw'), t('editor.drawNew')]));
    undoBtn.disabled = !history.canUndo;
    redoBtn.disabled = !history.canRedo;

    hintText.textContent = hint(s);
    cancelBtn.hidden = !s.drawing;
    if (s.drawing) {
      const chip = h('span', { class: 'chip', 'aria-hidden': 'true' });
      chip.style.background = colourHex(s.drawColour);
      hintColour.replaceChildren(chip, colourOf(s.drawColour)?.name ?? '');
      hintColour.hidden = false;
    } else {
      hintColour.hidden = true;
    }
    countEl.textContent = String(m.plates.length);
  }

  function renderList(s, prev) {
    // Keep focus on the same control when the list is rebuilt.
    const focusId = document.activeElement?.id;
    if (s.drawing) {
      drawColourBox.replaceChildren(colourPicker({
        title: t('editor.drawColour'), value: s.drawColour, idPrefix: 'draw',
        onPick: (key) => store.set({ drawColour: key }),
      }));
      drawColourBox.hidden = false;
      if (!prev?.drawing) listScroll.scrollTop = 0; // show the colour for new plates
    } else {
      drawColourBox.hidden = true;
      drawColourBox.replaceChildren();
    }
    renderPlateList(listEl, s, actions);
    if (!s.module.plates.length) {
      listEl.append(h('li', { class: 'muted plate-empty' }, s.drawing ? t('editor.tapTwoCorners') : t('editor.noPlates')));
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
    if (s.module !== prev.module || s.selectedId !== prev.selectedId || s.drawing !== prev.drawing
        || s.drawColour !== prev.drawColour) {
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
        commit(module, { selectedId: findPlate(module, get().selectedId) ? get().selectedId : null });
      },
      setVisibility: async (visibility) => {
        // The server checks the saved plates (rule 64), so save first.
        if (!(await autosave.flush())) throw new Error(t('editor.notSavedYet'));
        const { module } = await api('PUT', `/api/modules/${id}/visibility`, { visibility });
        store.set({ visibility: module.visibility });
      },
      setCopies: async (copies) => {
        const { module } = await api('PUT', `/api/modules/${id}/copies`, { copies });
        store.set({ copies: module.copies });
      },
      setCommentsOn: async (on) => {
        const { module } = await api('PUT', `/api/modules/${id}/comments-on`, { on });
        store.set({ commentsOn: module.commentsOn });
      },
      copyLink: () => copyModuleLink({ id: loaded.id, visibility: get().visibility }),
      deleteModule: async () => {
        const m = get().module;
        const ok = await confirmDialog({
          title: t('myModules.deleteTitle', { name: m.name || t('common.untitledModule') }),
          text: deleteModuleText(m),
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
      if (s.drawing) setDrawing(false);
      else store.set({ selectedId: null });
      return;
    }
    if (!s.selectedId || s.drawing) return;
    const r = findPlate(s.module, s.selectedId);
    const step = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key];
    if (step && r && !e.target.closest?.('button')) {
      e.preventDefault();
      commit(movePlateTo(s.module, r.id, r.x + step[0], r.y + step[1]));
    } else if (e.key === 'Delete' || (e.key === 'Backspace' && !e.target.closest?.('button'))) {
      e.preventDefault();
      actions.remove(s.selectedId);
    }
  }
  document.addEventListener('keydown', onKey);

  // --- Leaving with unsaved changes (rule 16) -----------------------------------------

  setLeaveGuard(() => !autosave.pending() || window.confirm(t('editor.leaveUnsaved')));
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
