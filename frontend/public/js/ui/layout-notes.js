// Layout notes (rules 98–100, ui/02): a layout's owner leaves a comment or a
// question on one placed item; everyone who can see the layout reads it and
// members reply. Three places show them:
//   - the layout view: the notes listed by item, removed items last
//     (layoutNotesSection),
//   - the layout editor: the selected item's notes in a sheet, with Add a
//     note (openItemNotes),
//   - the owner's module or layout: Notes from layouts, the notes about it
//     from every layout it's placed in (notesFromLayouts, rule 99).
// The threads themselves are comment threads (comment-thread.js).

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { session } from '../core/session.js';
import { composer, renderThread, revealLinkedComment } from './comment-thread.js';
import { dialogId, openDialog } from './dialog.js';
import { icon } from './icons.js';

const isAdmin = () => !!session.user?.roles?.includes('admin');

// The name of the item a group of notes is on.
function groupName(g) {
  if (g.name) return g.name;
  return t('layouts.notAvailable');
}

// Notes in a layout's view (US-8.5, US-8.6). layout: the layout as the API
// sends it; onShowItem(itemId) highlights the item in the picture. Returns
// { el, focusItem(itemId) }; el is empty while the layout has no notes.
export function layoutNotesSection({ layout, onShowItem }) {
  const el = h('section', { class: 'layout-notes', id: 'notes', hidden: true });
  const path = `/api/layouts/${encodeURIComponent(layout.id)}/notes`;
  const order = new Map(layout.items.map((it, i) => [it.id, i]));
  const unfolded = new Set();
  let first = true;

  async function load() {
    let data;
    try {
      data = await api('GET', path);
    } catch {
      el.hidden = true;
      return;
    }
    const user = session.user;
    const live = data.items.filter((g) => !g.removed).sort((a, b) => (order.get(a.itemId) ?? 0) - (order.get(b.itemId) ?? 0));
    const removed = data.items.filter((g) => g.removed);
    el.hidden = !data.items.length;
    const group = (g) => {
      const title = h('span', { class: 'notes-item-name' }, groupName(g));
      const owner = g.owner ? h('span', { class: 'muted' }, ` ${t('common.by', { name: g.owner.displayName })}`) : null;
      let headEl;
      if (!g.removed && onShowItem) {
        headEl = h('button', { type: 'button', class: 'notes-item-head link-btn', 'aria-label': t('notes.showItem', { name: groupName(g) }) },
          icon(g.kind === 'layout' ? 'layout' : 'module', 16), title, owner);
        headEl.addEventListener('click', () => onShowItem(g.itemId));
      } else {
        headEl = h('p', { class: 'notes-item-head' }, icon(g.kind === 'layout' ? 'layout' : 'module', 16), title, owner);
      }
      return h('li', { class: 'notes-item', id: `notes-${g.itemId}` },
        headEl,
        renderThread(g.notes, {
          canReply: !!user,
          canModerate: () => isAdmin() || user?.id === layout.owner.id || (!!g.owner && user?.id === g.owner.id),
          onChange: load,
          noun: 'note',
          unfolded,
        }),
      );
    };
    el.replaceChildren(...[
      h('h2', {}, t('notes.title')),
      h('p', { class: 'muted' }, t('notes.intro', { name: layout.owner.displayName })),
      live.length ? h('ul', { class: 'notes-items' }, live.map(group)) : null,
      removed.length ? h('h3', { class: 'notes-removed' }, t('notes.removed')) : null,
      removed.length ? h('ul', { class: 'notes-items' }, removed.map(group)) : null,
    ].filter(Boolean));
    if (first) {
      first = false;
      revealLinkedComment(el);
    }
  }
  load();

  return {
    el,
    // Scrolls to an item's notes (a tap on its marker in the picture).
    focusItem(itemId) {
      const target = el.querySelector(`#notes-${CSS.escape(itemId)}`);
      if (!target) return;
      target.scrollIntoView({ block: 'start', behavior: 'smooth' });
      target.querySelector('.notes-item-head')?.focus?.({ preventScroll: true });
    },
  };
}

// Notes from layouts (US-8.7, rule 99): for the owner of a module or layout,
// the notes about it from every layout it's placed in, newest first, with
// the layout's name (a link when they may open it) and owner.
export function notesFromLayouts({ kind, id }) {
  const list = h('div', { class: 'notes-from' }, h('p', { class: 'muted' }, t('common.loading')));
  const path = `/api/${kind === 'layout' ? 'layouts' : 'modules'}/${encodeURIComponent(id)}/layout-notes`;
  const unfolded = new Set();

  async function load() {
    let data;
    try {
      data = await api('GET', path);
    } catch (err) {
      list.replaceChildren(h('p', { class: 'muted' }, err.message));
      return;
    }
    if (!data.layouts.length) {
      list.replaceChildren(h('p', { class: 'muted' }, t('common.none')));
      return;
    }
    list.replaceChildren(h('ul', { class: 'notes-items' }, data.layouts.map((g) => {
      const name = g.layout.canOpen
        ? h('a', { href: `/l/${encodeURIComponent(g.layout.id)}#notes-${encodeURIComponent(g.itemId)}` }, g.layout.name)
        : h('span', {}, g.layout.name);
      return h('li', { class: 'notes-item' },
        h('p', { class: 'notes-item-head' },
          icon('layout', 16), name,
          h('span', { class: 'muted' }, ` ${t('common.by', { name: g.layout.owner.displayName })}`),
          g.removed ? h('span', { class: 'muted' }, ` · ${t('notes.removedMark')}`) : null,
        ),
        renderThread(g.notes, { canReply: true, canModerate: () => true, onChange: load, noun: 'note', unfolded }),
      );
    })));
  }
  load();
  return list;
}

// The Notes sheet of a placed item in the layout editor (US-8.5): its notes
// as a thread, and Add a note. onCount(n) gets the number of notes on the
// item after each change, for the item's row and its marker.
export function openItemNotes({ layoutId, itemId, title, onCount }) {
  const titleId = dialogId('notes-title');
  const path = `/api/layouts/${encodeURIComponent(layoutId)}/notes`;
  const body = h('div', { class: 'notes-sheet-list' }, h('p', { class: 'muted' }, t('common.loading')));
  const unfolded = new Set();
  const user = session.user;

  async function load() {
    let group;
    try {
      const data = await api('GET', path);
      group = data.items.find((g) => g.itemId === itemId);
    } catch (err) {
      body.replaceChildren(h('p', { class: 'muted' }, err.message));
      return;
    }
    const notes = group?.notes ?? [];
    onCount?.(notes.length);
    body.replaceChildren(notes.length
      ? renderThread(notes, { canReply: true, canModerate: () => true, onChange: load, noun: 'note', unfolded })
      : h('p', { class: 'muted' }, t('notes.noneOnItem')));
  }

  const add = composer({
    label: t('notes.add'), placeholder: t('notes.addPlaceholder'), submitLabel: t('notes.addButton'),
    onSubmit: async (text) => {
      await api('POST', path, { itemId, text });
      await load();
    },
  });
  const done = h('button', { type: 'button', class: 'btn' }, t('common.done'));
  const d = openDialog(
    h('div', { class: 'sheet-body' },
      h('div', { class: 'sheet-grip', 'aria-hidden': 'true' }),
      h('div', { class: 'sheet-head' }, h('h2', { id: titleId }, t('notes.sheetTitle', { name: title })), done),
      h('p', { class: 'muted' }, t('notes.sheetIntro')),
      user ? add.el : null,
      body,
    ),
    { className: 'sheet', labelledBy: titleId },
  );
  done.addEventListener('click', () => d.close('done'));
  load();
  return d;
}

// "Notes · 2" on an item's row: the notes themselves, not their replies.
export const notesLabel = (n) => (n ? t('notes.buttonCount', { count: n }) : t('notes.button'));
