// Module cards (ui/02) and the pieces they share: thumbnails, visibility
// badges and "changed 2 hours ago".

import { h } from '../core/dom.js';
import { moduleCanvas } from '../render/module-canvas.js';
import { icon } from './icons.js';

const moduleHref = (m) => `/m/${encodeURIComponent(m.id)}`;
export const editorHref = (m) => `/modules/${encodeURIComponent(m.id)}/edit`;
const profileHref = (id) => `/u/${encodeURIComponent(id)}`;

// Visibility badge (ui/01): Public, Hidden or Hidden by an admin (locked).
export function visibilityBadge(visibility) {
  switch (visibility) {
    case 'public': return h('span', { class: 'badge badge-public' }, 'Public');
    case 'hidden': return h('span', { class: 'badge badge-hidden' }, 'Hidden');
    case 'admin-hidden': return h('span', { class: 'badge badge-locked' }, icon('lock', 12), 'Hidden by an admin');
  }
  return null;
}

export function thumbnail(module) {
  return h('span', { class: 'thumb', 'aria-hidden': 'true' }, moduleCanvas(module));
}

export const sizeText = (m) => `${m.width} × ${m.height} studs`;
export const countText = (n, one, many) => `${n} ${n === 1 ? one : many}`;

// "5 minutes ago", "yesterday", "3 days ago", or a date.
export function timeAgo(iso, now = Date.now()) {
  const s = Math.max(0, (now - new Date(iso).getTime()) / 1000);
  if (s < 60) return 'just now';
  const m = Math.floor(s / 60);
  if (m < 60) return countText(m, 'minute ago', 'minutes ago');
  const hrs = Math.floor(m / 60);
  if (hrs < 24) return countText(hrs, 'hour ago', 'hours ago');
  const d = Math.floor(hrs / 24);
  if (d === 1) return 'yesterday';
  if (d < 30) return `${d} days ago`;
  return new Date(iso).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' });
}

// Vertical card for the gallery and profiles: thumbnail, name, owner, size.
export function moduleCard(module, { showOwner = true } = {}) {
  const href = moduleHref(module);
  return h('article', { class: 'card' },
    h('a', { href, tabindex: '-1', 'aria-hidden': 'true' }, thumbnail(module)),
    h('div', { class: 'card-body' },
      h('a', { href, class: 'card-title' }, module.name),
      showOwner
        ? h('p', { class: 'card-meta' }, 'by ', h('a', { href: profileHref(module.owner.id) }, module.owner.displayName))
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
        h('span', { class: 'row-meta' }, `by ${module.owner.displayName} · ${module.width} × ${module.height}`),
        h('span', { class: 'row-meta' }, icon('clock', 14), `Changed ${timeAgo(module.updatedAt)}`),
      ),
    ),
  );
}
