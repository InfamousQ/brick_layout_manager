// Layout editor (ui/02, spec/03 section 7; rules 85–92). Built like the
// module editor: full screen, grid on top and the item list in a bottom
// sheet on phones, the list in a side panel on desktop. Every edit goes
// through commit(), which keeps the undo history and starts the autosave.

import { api } from '../../core/api.js';
import { h } from '../../core/dom.js';
import { t } from '../../core/i18n.js';
import { createHistory } from '../../core/history.js';
import { navigate, setLeaveGuard } from '../../core/router.js';
import { createAutosave } from '../../core/save.js';
import { session } from '../../core/session.js';
import { createStore } from '../../core/store.js';
import {
  addItem, contains, copyUse, duplicateItem, findItem, mergeLibrary, moveItem, problems, removeItem, reorderItem, rotateItem, toSaved,
  topItemAt, withItemIds,
} from '../../model/layout.js';
import { confirmDialog } from '../../ui/dialog.js';
import { icon } from '../../ui/icons.js';
import { openItemNotes } from '../../ui/layout-notes.js';
import { visibilityBadge } from '../../ui/module-card.js';
import { showToast } from '../../ui/toast.js';
import { showChangedElsewhere } from '../editor/changed-elsewhere.js';
import { copyLayoutLink, deleteLayoutText } from '../my-layouts.js';
import { openAddPicker } from './add-picker.js';
import { openLayoutDetails } from './details-sheet.js';
import { itemName, renderItemList } from './item-list.js';
import { createLayoutGrid } from './layout-grid.js';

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

  root.append(h('div', { class: 'editor-message' }, h('p', { class: 'muted', role: 'status' }, t('common.loading'))));

  api('GET', `/api/layouts/${encodeURIComponent(id)}`)
    .then(({ layout, library }) => {
      if (!alive) return;
      if (layout.owner.id !== user.id || layout.visibility === 'admin-hidden') {
        showMessage(t('layouts.onlyOwner'), h('a', { href: `/l/${encodeURIComponent(id)}` }, t('layouts.viewLayout')));
        return;
      }
      teardown = build(root, layout, library, user);
    })
    .catch((err) => {
      if (!alive) return;
      showMessage(err.status === 404 ? t('layouts.notFoundTitle') : t('common.somethingWrong'),
        err.status === 404 ? h('a', { href: '/layouts' }, t('layouts.goMyLayouts')) : err.message);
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

function build(root, loaded, loadedLibrary, user) {
  const id = encodeURIComponent(loaded.id);
  let alive = true;
  let base = loaded.updatedAt; // the version the next save starts from (rule 92)
  const history = createHistory();

  const initial = withItemIds(loaded);
  // How many layout notes are on each item (rule 98), for its row and marker.
  const countsOf = (l) => new Map(l.items.map((it) => [it.id, it.notes ?? 0]));
  const store = createStore({
    layout: initial,
    library: loadedLibrary,
    problems: problems(initial, loadedLibrary),
    visibility: loaded.visibility,
    copies: loaded.copies ?? 1, // rule 94; saved on its own, not with the items
    commentsOn: loaded.commentsOn !== false, // rule 96; saved on its own too
    noteCounts: countsOf(initial),
    selectedId: null,
    preview: null,           // the layout while an item is dragged
    saveStatus: 'saved',
    saveMessage: '',
  });
  const get = store.get;

  // Problems (US-7.5) are worked out once per change of the layout or library.
  function set(change) {
    const s = get();
    const layout = change.layout ?? s.layout;
    const library = change.library ?? s.library;
    if (layout !== s.layout || library !== s.library) change = { ...change, problems: problems(layout, library) };
    store.set(change);
  }

  // --- Saving (rule 92) ------------------------------------------------------------

  const autosave = createAutosave({
    save: () => api('PUT', `/api/layouts/${id}`, { ...toSaved(get().layout), baseUpdatedAt: base }),
    onSaved: (res) => {
      base = res.layout.updatedAt;
      set({
        visibility: res.layout.visibility,
        library: mergeLibrary(get().library, res.library),
        noteCounts: new Map([...get().noteCounts, ...countsOf(res.layout)]),
      });
    },
    onStatus: (saveStatus, saveMessage) => store.set({ saveStatus, saveMessage }),
    onConflict: () => {
      if (alive) showChangedElsewhere(reload, { text: t('layouts.changedText') });
    },
  });

  async function reload() {
    const { layout, library } = await api('GET', `/api/layouts/${id}`);
    base = layout.updatedAt;
    history.clear();
    autosave.reset();
    const l = withItemIds(layout);
    set({
      layout: l, library, visibility: layout.visibility, copies: layout.copies ?? 1, commentsOn: layout.commentsOn !== false,
      noteCounts: countsOf(l), selectedId: null, preview: null,
    });
    grid.fit();
  }

  // --- Edits -------------------------------------------------------------------

  function commit(layout, extra = {}) {
    const s = get();
    if (layout !== s.layout) {
      history.push({ layout: s.layout, selectedId: s.selectedId });
      autosave.changed();
    }
    set({ layout, preview: null, ...extra });
  }

  function restore(snapshot) {
    if (!snapshot) return;
    const keep = findItem(snapshot.layout, get().selectedId) ? get().selectedId : null;
    set({ layout: snapshot.layout, selectedId: keep, preview: null });
    autosave.changed();
  }
  const undo = () => restore(history.undo({ layout: get().layout, selectedId: get().selectedId }));
  const redo = () => restore(history.redo({ layout: get().layout, selectedId: get().selectedId }));

  const actions = {
    select: (iid) => store.set({ selectedId: iid }),
    move: (iid, x, y) => commit(moveItem(get().layout, get().library, iid, x, y)),
    rotate: (iid) => {
      const before = get().layout;
      const after = rotateItem(before, get().library, iid);
      if (after === before) showToast(t('layouts.cantRotate'));
      else commit(after);
    },
    reorder: (iid, how) => commit(reorderItem(get().layout, iid, how)),
    duplicate: (iid) => {
      // The copy is selected, so it can be moved straight away (US-7.6).
      const { layout, id: copyId, full } = duplicateItem(get().layout, get().library, iid);
      if (full) showToast(t('layouts.full'));
      if (copyId) commit(layout, { selectedId: copyId });
    },
    remove: (iid) => {
      // Its notes stay with the layout, under Removed from the layout (rule 100).
      const n = get().noteCounts.get(iid) ?? 0;
      commit(removeItem(get().layout, iid), { selectedId: null });
      if (n) showToast(t('notes.removedToast', { count: n }));
    },
    // The item's layout notes (US-8.5). A note needs the item in the saved
    // layout, so unsaved changes are saved first.
    notes: async (iid) => {
      if (!await autosave.flush()) {
        showToast(t('notes.saveFirst'));
        return;
      }
      const it = findItem(get().layout, iid);
      if (!it) return;
      openItemNotes({
        layoutId: loaded.id, itemId: iid, title: itemName(it, get().library),
        onCount: (n) => {
          if (n !== (get().noteCounts.get(iid) ?? 0)) store.set({ noteCounts: new Map(get().noteCounts).set(iid, n) });
        },
      });
    },
  };

  // Adding from the picker (US-7.3). Returns an error text, or null when added.
  async function onPick({ kind, thing }) {
    let library = get().library;
    if (kind === 'module') {
      library = mergeLibrary(library, { modules: { [thing.id]: thing } });
    } else {
      if (contains(library, thing.id, loaded.id)) return t('layouts.wouldLoop');
      try {
        await api('GET', `/api/layouts/${id}/can-contain/${encodeURIComponent(thing.id)}`);
        const res = await api('GET', `/api/layouts/${encodeURIComponent(thing.id)}`);
        library = mergeLibrary(library, { ...res.library, layouts: { ...res.library.layouts, [thing.id]: res.layout } });
      } catch (err) {
        return err.status === 409 ? t('layouts.wouldLoop') : err.message;
      }
    }
    const c = grid.centre();
    const res = addItem(get().layout, library, { kind, ref: thing.id }, c.x, c.y);
    if (!res.id) return res.full ? t('layouts.full') : t('layouts.tooBig', { width: get().layout.width, height: get().layout.height });
    set({ library });
    commit(res.layout, { selectedId: res.id });
    return null;
  }

  // --- Grid input --------------------------------------------------------------------

  let drag = null; // { id, from: { x, y }, base }

  function onTap(info) {
    const s = get();
    const hit = info.stud ? topItemAt(s.layout, s.library, info.stud.x, info.stud.y) : null;
    store.set({ selectedId: hit });
  }

  // A drag that starts on an item moves it (and selects it); elsewhere the grid pans.
  function onDragStart(info) {
    const s = get();
    const x = Math.floor(info.at.x) + 1;
    const y = Math.floor(info.at.y) + 1;
    const hit = topItemAt(s.layout, s.library, x, y);
    if (!hit) return false;
    const it = findItem(s.layout, hit);
    drag = { id: hit, from: { x: it.x, y: it.y }, base: s.layout };
    store.set({ selectedId: hit });
    return true;
  }

  function dragResult(info) {
    const dx = Math.round(info.at.x - info.start.x);
    const dy = Math.round(info.at.y - info.start.y);
    return moveItem(drag.base, get().library, drag.id, drag.from.x + dx, drag.from.y + dy);
  }

  function onDragMove(info) {
    if (drag) set({ preview: dragResult(info) });
  }

  function onDragEnd(info) {
    if (!drag) return;
    const layout = dragResult(info);
    drag = null;
    if (layout !== get().layout) commit(layout);
    else set({ preview: null });
  }

  const grid = createLayoutGrid({ getState: get, onTap, onDragStart, onDragMove, onDragEnd });

  // --- Header, list, hint ------------------------------------------------------------

  const back = h('a', { href: '/layouts', class: 'icon-btn', 'aria-label': t('layouts.back') }, icon('chevron-left', 22));
  back.addEventListener('click', async (e) => {
    e.preventDefault();
    e.stopPropagation();
    await autosave.flush();
    navigate('/layouts');
  });

  const nameText = h('span', { class: 'ed-name' });
  const subText = h('span', { class: 'ed-sub' });
  const titleBtn = h('button', { type: 'button', class: 'ed-title' },
    h('span', { class: 'ed-name-line' }, nameText, icon('pencil', 16)),
    subText,
  );
  titleBtn.addEventListener('click', openDetails);
  const saveLabel = h('span', { class: 'save-status', role: 'status', 'aria-live': 'polite' });

  const undoBtn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': t('editor.undo') }, icon('undo', 22));
  const redoBtn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': t('editor.redo') }, icon('redo', 22));
  undoBtn.addEventListener('click', undo);
  redoBtn.addEventListener('click', redo);

  const addBtn = h('button', { type: 'button', class: 'draw-new' }, icon('plus'), t('layouts.add'));
  addBtn.addEventListener('click', () => openAddPicker({
    layoutId: loaded.id, userId: user.id, onPick, use: () => copyUse(get().layout, get().library),
  }));

  const hintText = h('span', { class: 'ed-hint-text' });
  const listEl = h('ul', { class: 'plate-list' });
  const countEl = h('span', { class: 'muted' });

  const editor = h('div', { class: 'editor' },
    h('header', { class: 'ed-header' }, back, titleBtn, saveLabel, h('span', { class: 'ed-undo' }, undoBtn, redoBtn)),
    h('div', { class: 'ed-body' },
      h('div', { class: 'ed-main' },
        h('div', { class: 'ed-hint' }, hintText),
        grid.el,
      ),
      h('section', { class: 'ed-panel', 'aria-label': t('layouts.items') },
        h('div', { class: 'ed-panel-head' },
          h('h2', {}, `${t('layouts.items')} `, countEl),
          h('span', { class: 'ed-panel-note' }, t('editor.topOnTop')),
        ),
        h('div', { class: 'ed-list-scroll' }, addBtn, listEl),
      ),
    ),
  );
  root.replaceChildren(editor);

  // --- Rendering ---------------------------------------------------------------------

  function hint(s) {
    const warned = [...s.problems.values()].filter((p) => p.overlaps || p.outside || p.tooMany).length;
    if (warned) return t('layouts.hintProblems', { count: warned });
    if (!s.layout.items.length) return t('layouts.hintEmpty');
    if (s.selectedId) return t(finePointer() ? 'layouts.hintSelectedMouse' : 'layouts.hintSelected');
    return t('layouts.hintMove');
  }

  function renderChrome(s) {
    const l = s.layout;
    const shownName = l.name || t('common.untitledLayout');
    const size = t('size.studs', { width: l.width, height: l.height });
    nameText.textContent = shownName;
    document.title = t('common.pageTitle', { name: shownName });
    subText.replaceChildren(`${size} · `, visibilityBadge(s.visibility));
    titleBtn.setAttribute('aria-label', t('layouts.titleButton', { name: shownName, size }));
    saveLabel.textContent = s.saveStatus === 'error' && s.saveMessage
      ? t('editor.notSavedBecause', { reason: s.saveMessage })
      : t(SAVE_TEXT[s.saveStatus]);
    saveLabel.dataset.status = s.saveStatus;
    undoBtn.disabled = !history.canUndo;
    redoBtn.disabled = !history.canRedo;
    hintText.textContent = hint(s);
    countEl.textContent = String(l.items.length);
  }

  function renderList(s, prev) {
    const focusId = document.activeElement?.id;
    renderItemList(listEl, s, user.id, actions);
    if (!s.layout.items.length) listEl.append(h('li', { class: 'muted plate-empty' }, t('layouts.noItems')));
    if (focusId && document.activeElement?.id !== focusId) document.getElementById(focusId)?.focus();
    if (s.selectedId && s.selectedId !== prev?.selectedId) {
      document.getElementById(`row-${s.selectedId}`)?.closest('li')?.scrollIntoView({ block: 'nearest' });
    }
  }

  store.subscribe((s, prev) => {
    renderChrome(s);
    grid.redraw();
    // While dragging, only the grid changes.
    if (s.layout !== prev.layout || s.library !== prev.library || s.selectedId !== prev.selectedId || s.noteCounts !== prev.noteCounts) {
      renderList(s, prev);
    }
  });
  renderChrome(get());
  renderList(get(), null);

  // --- Layout details ------------------------------------------------------------------

  function openDetails() {
    openLayoutDetails({
      getState: get,
      setDetails: (changes) => {
        const l = get().layout;
        if (Object.entries(changes).some(([k, v]) => l[k] !== v)) commit({ ...l, ...changes });
      },
      resize: (width, height) => commit({ ...get().layout, width, height }),
      setVisibility: async (visibility) => {
        const { layout } = await api('PUT', `/api/layouts/${id}/visibility`, { visibility });
        store.set({ visibility: layout.visibility });
      },
      setCopies: async (copies) => {
        const { layout } = await api('PUT', `/api/layouts/${id}/copies`, { copies });
        store.set({ copies: layout.copies });
      },
      setCommentsOn: async (on) => {
        const { layout } = await api('PUT', `/api/layouts/${id}/comments-on`, { on });
        store.set({ commentsOn: layout.commentsOn });
      },
      copyLink: () => copyLayoutLink({ id: loaded.id, visibility: get().visibility }),
      deleteLayout: async () => {
        const l = get().layout;
        const ok = await confirmDialog({
          title: t('layouts.deleteTitle', { name: l.name || t('common.untitledLayout') }),
          text: deleteLayoutText(),
        });
        if (!ok) return false;
        autosave.stop();
        try {
          await api('DELETE', `/api/layouts/${id}`);
        } catch (err) {
          showToast(err.message);
          return false;
        }
        navigate('/layouts', { force: true });
        return true;
      },
    });
  }

  // --- Keyboard (ui/01, US-7.4) ----------------------------------------------------------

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
      store.set({ selectedId: null });
      return;
    }
    const it = s.selectedId ? findItem(s.layout, s.selectedId) : null;
    if (!it) return;
    // On a focused button or link, arrows and Backspace are left alone.
    const onControl = !!e.target.closest?.('button, a');
    const n = e.shiftKey ? 8 : 1;
    const step = { ArrowLeft: [-n, 0], ArrowRight: [n, 0], ArrowUp: [0, -n], ArrowDown: [0, n] }[e.key];
    if (step && !onControl) {
      e.preventDefault();
      actions.move(it.id, it.x + step[0], it.y + step[1]);
    } else if (e.key === 'r' || e.key === 'R') {
      e.preventDefault();
      actions.rotate(it.id);
    } else if (e.key === 'Delete' || (e.key === 'Backspace' && !onControl)) {
      e.preventDefault();
      actions.remove(it.id);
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
