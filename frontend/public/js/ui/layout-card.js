// Layout cards (ui/02, rule 93): the gallery's Layouts tab, profiles and the
// front page. Like module cards, with the layout's picture.

import { h } from '../core/dom.js';
import { t, timeAgo, tn } from '../core/i18n.js';
import { layoutCanvas } from '../render/layout-canvas.js';
import { icon } from './icons.js';

const layoutHref = (l) => `/l/${encodeURIComponent(l.id)}`;
const profileHref = (id) => `/u/${encodeURIComponent(id)}`;

export const layoutThumbnail = (layout, library) =>
  h('span', { class: 'thumb', 'aria-hidden': 'true' }, layoutCanvas(layout, library));

// Vertical card: picture, name, owner, size and number of items.
export function layoutCard(layout, library, { showOwner = true } = {}) {
  const href = layoutHref(layout);
  return h('article', { class: 'card' },
    h('a', { href, tabindex: '-1', 'aria-hidden': 'true' }, layoutThumbnail(layout, library)),
    h('div', { class: 'card-body' },
      h('a', { href, class: 'card-title' }, layout.name),
      showOwner
        ? h('p', { class: 'card-meta' }, tn('common.by', { name: h('a', { href: profileHref(layout.owner.id) }, layout.owner.displayName) }))
        : null,
      h('p', { class: 'card-meta' },
        `${t('size.studs', { width: layout.width, height: layout.height })} · ${t('count.items', { count: layout.items.length })}`),
    ),
  );
}

// Horizontal row for "Recently changed layouts" on the front page.
export function recentLayoutRow(layout, library) {
  return h('li', { class: 'row-card' },
    h('a', { href: layoutHref(layout) },
      layoutThumbnail(layout, library),
      h('span', { class: 'row-text' },
        h('span', { class: 'row-title' }, layout.name),
        h('span', { class: 'row-meta' },
          `${t('common.by', { name: layout.owner.displayName })} · ${t('size.short', { width: layout.width, height: layout.height })} · ${t('count.items', { count: layout.items.length })}`),
        h('span', { class: 'row-meta' }, icon('clock', 14), t('time.changed', { time: timeAgo(layout.updatedAt) })),
      ),
    ),
  );
}
