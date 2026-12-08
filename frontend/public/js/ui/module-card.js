// Module cards (ui/02) and the pieces they share: thumbnails, visibility
// badges and sizes.

import { h } from '../core/dom.js';
import { t, timeAgo, tn } from '../core/i18n.js';
import { moduleCanvas } from '../render/module-canvas.js';
import { icon } from './icons.js';

const moduleHref = (m) => `/m/${encodeURIComponent(m.id)}`;
export const editorHref = (m) => `/modules/${encodeURIComponent(m.id)}/edit`;
const profileHref = (id) => `/u/${encodeURIComponent(id)}`;

// Visibility badge (ui/01): Public, Hidden or Hidden by an admin (locked).
export function visibilityBadge(visibility) {
  switch (visibility) {
    case 'public': return h('span', { class: 'badge badge-public' }, t('visibility.public'));
    case 'hidden': return h('span', { class: 'badge badge-hidden' }, t('visibility.hidden'));
    case 'admin-hidden': return h('span', { class: 'badge badge-locked' }, icon('lock', 12), t('visibility.adminHidden'));
  }
  return null;
}

export function thumbnail(module) {
  return h('span', { class: 'thumb', 'aria-hidden': 'true' }, moduleCanvas(module));
}

export const sizeText = (m) => t('size.studs', { width: m.width, height: m.height });

// "by <owner>", with the owner's name as a link to their profile.
const byOwner = (owner) => tn('common.by', { name: h('a', { href: profileHref(owner.id) }, owner.displayName) });

// Vertical card for the gallery and profiles: thumbnail, name, owner, size.
export function moduleCard(module, { showOwner = true } = {}) {
  const href = moduleHref(module);
  return h('article', { class: 'card' },
    h('a', { href, tabindex: '-1', 'aria-hidden': 'true' }, thumbnail(module)),
    h('div', { class: 'card-body' },
      h('a', { href, class: 'card-title' }, module.name),
      showOwner
        ? h('p', { class: 'card-meta' }, byOwner(module.owner))
        : null,
      h('p', { class: 'card-meta' }, sizeText(module)),
    ),
  );
}

// Horizontal card for "Recently changed modules" on the front page.
export function recentRow(module) {
  return h('li', { class: 'row-card' },
    h('a', { href: moduleHref(module) },
      thumbnail(module),
      h('span', { class: 'row-text' },
        h('span', { class: 'row-title' }, module.name),
        h('span', { class: 'row-meta' },
          `${t('common.by', { name: module.owner.displayName })} · ${t('size.short', { width: module.width, height: module.height })}`),
        h('span', { class: 'row-meta' }, icon('clock', 14), t('time.changed', { time: timeAgo(module.updatedAt) })),
      ),
    ),
  );
}
