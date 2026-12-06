// Module view (ui/02): read-only, without notes or the rectangle list (rule 4).
// A module the viewer may not see looks like a missing one (rule 49). The
// owner gets an Edit button and the visibility badge.

import { api } from '../core/api.js';
import { externalLink, h } from '../core/dom.js';
import { session } from '../core/session.js';
import { moduleCanvas } from '../render/module-canvas.js';
import { icon } from '../ui/icons.js';
import { editorHref, sizeText, timeAgo, visibilityBadge } from '../ui/module-card.js';

export function mount(root, { id }) {
  let alive = true;
  root.append(h('p', { class: 'muted', role: 'status' }, 'Loading…'));

  (async () => {
    try {
      const { module: m } = await api('GET', `/api/modules/${encodeURIComponent(id)}`);
      if (!alive) return;
      document.title = `${m.name} – Brick Layout Manager`;
      const own = session.user?.id === m.owner.id;
      const isAdmin = session.user?.roles?.includes('admin');
      root.replaceChildren(
        h('div', { class: 'page-head' },
          h('div', { class: 'view-title' },
            h('h1', {}, m.name),
            h('div', { class: 'meta' },
              h('span', {}, 'by ', h('a', { href: `/u/${encodeURIComponent(m.owner.id)}` }, m.owner.displayName)),
              h('span', {}, sizeText(m)),
              h('span', {}, `Changed ${timeAgo(m.updatedAt)}`),
              own || isAdmin ? visibilityBadge(m.visibility) : null,
            ),
          ),
          own && m.visibility !== 'admin-hidden'
            ? h('a', { href: editorHref(m), class: 'btn btn-lg' }, icon('pencil'), 'Edit')
            : null,
        ),
        h('div', { class: 'module-large' }, moduleCanvas(m)),
        m.description || m.projectUrl
          ? h('section', { class: 'panel module-about' },
              m.description ? h('p', { class: 'plain-text' }, m.description) : null,
              m.projectUrl ? h('p', {}, externalLink(m.projectUrl, 'Project page')) : null,
            )
          : '',
      );
    } catch (err) {
      if (!alive) return;
      root.replaceChildren(
        h('h1', {}, err.status === 404 ? 'Module not found' : 'Something went wrong'),
        h('p', { class: 'muted' }, err.status === 404 ? 'This module doesn’t exist or isn’t public.' : err.message),
        h('p', {}, h('a', { href: '/gallery' }, 'Browse modules')),
      );
    }
  })();

  return () => {
    alive = false;
  };
}
