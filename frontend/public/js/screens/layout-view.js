// Layout view (ui/02, US-7.8): the layout as a picture, its description, what
// it contains, each with how many times it's used, and the builders whose
// modules are in it. A layout the viewer may not see looks like a missing one
// (rule 49). The owner gets Edit; everyone gets Share.
//
// The picture is the server's SVG (rule 104), placed in the page: every
// placed module in it carries data-module and data-owner, and each nested
// layout is a group with data-layout, so pointing at a row highlights every
// copy of a module or layout, or all of a builder's modules, at any depth
// (rule 105, US-7.10).

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { t, timeAgo, tn } from '../core/i18n.js';
import { session } from '../core/session.js';
import { placed } from '../model/layout.js';
import { layoutCanvas } from '../render/layout-canvas.js';
import { loadPicture } from '../render/svg-picture.js';
import { icon } from '../ui/icons.js';
import { sizeText, visibilityBadge } from '../ui/module-card.js';
import { layoutEditorHref } from '../ui/new-layout-dialog.js';
import { shareButton } from '../ui/share-dialog.js';
import { itemHref, itemName } from './layout-editor/item-list.js';

const MAX_DEPTH = 16; // layouts can't loop (rule 87); this only guards the walk

// What a row highlights in the picture: a CSS selector for the elements to
// keep, everything else being faded.
const css = (v) => CSS.escape(v);
const moduleSelector = (id) => `[data-module="${css(id)}"]`;
const layoutSelector = (id) => `[data-layout="${css(id)}"] [data-module], [data-layout="${css(id)}"] [data-unavailable]`;
const ownerSelector = (id) => `[data-module][data-owner="${css(id)}"]`;

// Highlighting in the picture (rule 105). A row highlights while it's
// hovered or focused; tapping its button keeps the highlight until it's
// tapped again or another row's is.
function createHighlighter() {
  let svg = null;
  let hovered = null; // selector
  let pinned = null;  // { selector, button }

  function apply() {
    if (!svg) return;
    const selector = hovered ?? pinned?.selector ?? null;
    for (const el of svg.querySelectorAll('.is-hl')) el.classList.remove('is-hl');
    svg.classList.toggle('is-highlighting', !!selector);
    if (selector) for (const el of svg.querySelectorAll(selector)) el.classList.add('is-hl');
  }

  // A list row that highlights `selector`; returns its pin button.
  function bind(row, selector, label) {
    const button = h('button', {
      type: 'button', class: 'icon-btn hl-btn', 'aria-pressed': 'false', 'aria-label': label, title: label,
    }, icon('eye', 18));
    const on = () => {
      hovered = selector;
      apply();
    };
    const off = () => {
      if (hovered === selector) hovered = null;
      apply();
    };
    row.addEventListener('pointerenter', (e) => e.pointerType === 'mouse' && on());
    row.addEventListener('pointerleave', (e) => e.pointerType === 'mouse' && off());
    row.addEventListener('focusin', on);
    row.addEventListener('focusout', off);
    const toggle = () => {
      const was = pinned?.button === button;
      pinned?.button.setAttribute('aria-pressed', 'false');
      pinned?.button.closest('li')?.classList.remove('is-pinned');
      pinned = was ? null : { selector, button };
      if (!was) {
        button.setAttribute('aria-pressed', 'true');
        row.classList.add('is-pinned');
      }
      hovered = null; // a tap shows the pinned state at once
      apply();
    };
    button.addEventListener('click', toggle);
    // A tap on the row outside its links does the same, for fingers.
    row.addEventListener('click', (e) => {
      if (!e.target.closest('a, button')) toggle();
    });
    return button;
  }

  return {
    bind,
    setPicture(el) {
      svg = el;
      apply();
    },
  };
}

// The layout's direct contents, one entry per module or layout, in the order
// they first appear.
function contents(layout, library, hl) {
  const byRef = new Map();
  for (const it of layout.items) {
    const key = `${it.kind}:${it.ref}`;
    const entry = byRef.get(key) ?? { item: it, count: 0 };
    entry.count++;
    byRef.set(key, entry);
  }
  return [...byRef.values()].map(({ item, count }) => {
    const p = placed(item, library);
    const name = itemName(item, library);
    const row = h('li', {});
    row.append(
      h('span', { class: 'contents-count' }, `${count} ×`),
      icon(item.kind === 'module' ? 'module' : 'layout', 16),
      p.available ? h('a', { href: itemHref(item) }, name) : h('span', { class: 'muted' }, name),
      p.available ? h('span', { class: 'muted' }, ` ${t('common.by', { name: p.thing.owner.displayName })}`) : null,
    );
    if (p.available) {
      const selector = item.kind === 'module' ? moduleSelector(item.ref) : layoutSelector(item.ref);
      row.prepend(hl.bind(row, selector, t('layouts.showInPicture', { name })));
    }
    return row;
  });
}

// Every member with modules anywhere in the layout, nested layouts included,
// with how many: most first, then by name.
function builders(layout, library) {
  const byOwner = new Map();
  const walk = (l, depth) => {
    for (const it of l.items) {
      const p = placed(it, library);
      if (!p.available) continue;
      if (it.kind === 'layout') {
        if (depth < MAX_DEPTH) walk(p.thing, depth + 1);
        continue;
      }
      const o = p.thing.owner;
      const entry = byOwner.get(o.id) ?? { owner: o, count: 0 };
      entry.count++;
      byOwner.set(o.id, entry);
    }
  };
  walk(layout, 0);
  return [...byOwner.values()].sort((a, b) => b.count - a.count || a.owner.displayName.localeCompare(b.owner.displayName));
}

function builderRows(list, hl) {
  return list.map(({ owner, count }) => {
    const row = h('li', {},
      h('a', { href: `/u/${encodeURIComponent(owner.id)}` }, owner.displayName),
      h('span', { class: 'muted' }, t('layouts.builderModules', { count })),
    );
    row.prepend(hl.bind(row, ownerSelector(owner.id), t('layouts.showBuilder', { name: owner.displayName })));
    return row;
  });
}

export function mount(root, { id }) {
  let alive = true;
  root.append(h('p', { class: 'muted', role: 'status' }, t('common.loading')));

  (async () => {
    try {
      const { layout: l, library } = await api('GET', `/api/layouts/${encodeURIComponent(id)}`);
      if (!alive) return;
      document.title = t('common.pageTitle', { name: l.name });
      const own = session.user?.id === l.owner.id;
      const isAdmin = session.user?.roles?.includes('admin');
      const hl = createHighlighter();
      const pictureBox = h('div', { class: 'module-large layout-large picture' });
      loadPicture('layout', l.id)
        .then((svg) => {
          if (!alive) return;
          pictureBox.replaceChildren(svg);
          hl.setPicture(svg);
        })
        // The canvas drawing stands in (without highlighting) if the picture can't be had.
        .catch(() => alive && pictureBox.replaceChildren(layoutCanvas(l, library)));
      const people = builders(l, library);
      root.replaceChildren(
        h('div', { class: 'page-head' },
          h('div', { class: 'view-title' },
            h('h1', {}, l.name),
            h('div', { class: 'meta' },
              h('span', {}, tn('common.by', { name: h('a', { href: `/u/${encodeURIComponent(l.owner.id)}` }, l.owner.displayName) })),
              h('span', {}, sizeText(l)),
              h('span', {}, t('time.changed', { time: timeAgo(l.updatedAt) })),
              own || isAdmin ? visibilityBadge(l.visibility) : null,
            ),
          ),
          h('div', { class: 'view-actions' },
            shareButton({ kind: 'layout', id: l.id, name: l.name, visibility: l.visibility }),
            own && l.visibility !== 'admin-hidden'
              ? h('a', { href: layoutEditorHref(l), class: 'btn btn-lg' }, icon('pencil'), t('moduleView.edit'))
              : null,
          ),
        ),
        pictureBox,
        l.description ? h('section', { class: 'panel module-about' }, h('p', { class: 'plain-text' }, l.description)) : '',
        h('section', { class: 'layout-contents' },
          h('h2', {}, t('layouts.contents')),
          l.items.length ? h('ul', { class: 'contents' }, contents(l, library, hl)) : h('p', { class: 'muted' }, t('layouts.noItems')),
        ),
        people.length
          ? h('section', { class: 'layout-contents' },
              h('h2', {}, t('layouts.builders')),
              h('ul', { class: 'contents' }, builderRows(people, hl)),
            )
          : '',
      );
    } catch (err) {
      if (!alive) return;
      root.replaceChildren(
        h('h1', {}, err.status === 404 ? t('layouts.notFoundTitle') : t('common.somethingWrong')),
        h('p', { class: 'muted' }, err.status === 404 ? t('layouts.notFoundText') : err.message),
        h('p', {}, h('a', { href: '/gallery' }, t('common.browseModules'))),
      );
    }
  })();

  return () => {
    alive = false;
  };
}
