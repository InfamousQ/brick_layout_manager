// Layout view (ui/02, US-7.8): the layout as a picture, its description and
// what it contains, each with how many times it's used. A layout the viewer
// may not see looks like a missing one (rule 49). The owner gets Edit.

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { t, timeAgo, tn } from '../core/i18n.js';
import { session } from '../core/session.js';
import { placed } from '../model/layout.js';
import { layoutCanvas } from '../render/layout-canvas.js';
import { icon } from '../ui/icons.js';
import { sizeText, visibilityBadge } from '../ui/module-card.js';
import { layoutEditorHref } from '../ui/new-layout-dialog.js';
import { itemHref, itemName } from './layout-editor/item-list.js';

// The layout's direct contents, one entry per module or layout, in the order
// they first appear.
function contents(layout, library) {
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
    return h('li', {},
      h('span', { class: 'contents-count' }, `${count} ×`),
      icon(item.kind === 'module' ? 'module' : 'layout', 16),
      p.available ? h('a', { href: itemHref(item) }, name) : h('span', { class: 'muted' }, name),
      p.available ? h('span', { class: 'muted' }, ` ${t('common.by', { name: p.thing.owner.displayName })}`) : null,
    );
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
          own && l.visibility !== 'admin-hidden'
            ? h('a', { href: layoutEditorHref(l), class: 'btn btn-lg' }, icon('pencil'), t('moduleView.edit'))
            : null,
        ),
        h('div', { class: 'module-large layout-large' }, layoutCanvas(l, library)),
        l.description ? h('section', { class: 'panel module-about' }, h('p', { class: 'plain-text' }, l.description)) : '',
        h('section', { class: 'layout-contents' },
          h('h2', {}, t('layouts.contents')),
          l.items.length ? h('ul', { class: 'contents' }, contents(l, library)) : h('p', { class: 'muted' }, t('layouts.noItems')),
        ),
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
