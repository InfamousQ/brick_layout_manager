// Module view (ui/02): read-only, without notes or the plate list (rule 4).
// A module the viewer may not see looks like a missing one (rule 49). The
// owner gets an Edit button and the visibility badge; everyone gets Share.
// The picture is the server's SVG, the one that is shared (rule 104).
// Under it: the layouts it's in that the viewer may see, for the owner the
// notes about the module from layouts (rule 99), and for everyone the
// comments (rule 95).

import { api } from '../core/api.js';
import { externalLink, h } from '../core/dom.js';
import { t, timeAgo, tn } from '../core/i18n.js';
import { session } from '../core/session.js';
import { moduleCanvas } from '../render/module-canvas.js';
import { loadPicture } from '../render/svg-picture.js';
import { commentsSection } from '../ui/comment-thread.js';
import { icon } from '../ui/icons.js';
import { inLayoutsSection } from '../ui/in-layouts.js';
import { notesFromLayouts } from '../ui/layout-notes.js';
import { editorHref, sizeText, visibilityBadge } from '../ui/module-card.js';
import { shareButton } from '../ui/share-dialog.js';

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
      const pictureBox = h('div', { class: 'module-large picture' });
      // The canvas drawing stands in if the picture can't be had.
      loadPicture('module', m.id)
        .then((svg) => alive && pictureBox.replaceChildren(svg))
        .catch(() => alive && pictureBox.replaceChildren(moduleCanvas(m)));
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
          h('div', { class: 'view-actions' },
            shareButton({ kind: 'module', id: m.id, name: m.name, visibility: m.visibility }),
            own && m.visibility !== 'admin-hidden'
              ? h('a', { href: editorHref(m), class: 'btn btn-lg' }, icon('pencil'), t('moduleView.edit'))
              : null,
          ),
        ),
        pictureBox,
        m.description || m.projectUrl
          ? h('section', { class: 'panel module-about' },
              m.description ? h('p', { class: 'plain-text' }, m.description) : null,
              m.projectUrl ? h('p', {}, externalLink(m.projectUrl, t('moduleView.projectPage'))) : null,
            )
          : '',
        inLayoutsSection({ kind: 'module', id: m.id }),
        own
          ? h('section', { class: 'layout-notes' },
              h('h2', {}, t('notes.fromLayouts')),
              notesFromLayouts({ kind: 'module', id: m.id }),
            )
          : '',
        commentsSection({ kind: 'module', id: m.id, ownerId: m.owner.id }),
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
