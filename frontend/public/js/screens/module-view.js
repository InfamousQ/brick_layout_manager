// Module view (ui/02): read-only, without notes or the plate list (rule 4).
// A module the viewer may not see looks like a missing one (rule 49). The
// owner gets an Edit button and the visibility badge.

import { api } from '../core/api.js';
import { externalLink, h } from '../core/dom.js';
import { t, timeAgo, tn } from '../core/i18n.js';
import { session } from '../core/session.js';
import { moduleCanvas } from '../render/module-canvas.js';
import { icon } from '../ui/icons.js';
import { editorHref, sizeText, visibilityBadge } from '../ui/module-card.js';

export function mount(root, { id }) {
  let alive = true;
  root.append(h('p', { class: 'muted', role: 'status' }, t('common.loading')));

  (async () => {
    try {
      const { module: m } = await api('GET', `/api/modules/${encodeURIComponent(id)}`);
      if (!alive) return;
      document.title = t('common.pageTitle', { name: m.name });
      const own = session.user?.id === m.owner.id;
      const isAdmin = session.user?.roles?.includes('admin');
      root.replaceChildren(
        h('div', { class: 'page-head' },
          h('div', { class: 'view-title' },
            h('h1', {}, m.name),
            h('div', { class: 'meta' },
              h('span', {}, tn('common.by', { name: h('a', { href: `/u/${encodeURIComponent(m.owner.id)}` }, m.owner.displayName) })),
              h('span', {}, sizeText(m)),
              h('span', {}, t('time.changed', { time: timeAgo(m.updatedAt) })),
              own || isAdmin ? visibilityBadge(m.visibility) : null,
            ),
          ),
          own && m.visibility !== 'admin-hidden'
            ? h('a', { href: editorHref(m), class: 'btn btn-lg' }, icon('pencil'), t('moduleView.edit'))
            : null,
        ),
        h('div', { class: 'module-large' }, moduleCanvas(m)),
        m.description || m.projectUrl
          ? h('section', { class: 'panel module-about' },
              m.description ? h('p', { class: 'plain-text' }, m.description) : null,
              m.projectUrl ? h('p', {}, externalLink(m.projectUrl, t('moduleView.projectPage'))) : null,
            )
          : '',
      );
    } catch (err) {
      if (!alive) return;
      root.replaceChildren(
        h('h1', {}, err.status === 404 ? t('moduleView.notFoundTitle') : t('common.somethingWrong')),
        h('p', { class: 'muted' }, err.status === 404 ? t('moduleView.notFoundText') : err.message),
        h('p', {}, h('a', { href: '/gallery' }, t('common.browseModules'))),
      );
    }
  })();

  return () => {
    alive = false;
  };
}
