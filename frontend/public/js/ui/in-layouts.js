// "In layouts" on a module's or layout's page (ui/02, US-7.8): the layouts
// that place it themselves – not through another layout – that the viewer
// may see, each linking to its layout view, most recently changed first.
// The server leaves out the ones the viewer may not see (rule 49). The
// section stays hidden while there are none, or if they can't be loaded.

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { icon } from './icons.js';

// kind: 'module' or 'layout'; id: its ID.
export function inLayoutsSection({ kind, id }) {
  const el = h('section', { class: 'layout-contents in-layouts', hidden: true });
  const path = `/api/${kind === 'layout' ? 'layouts' : 'modules'}/${encodeURIComponent(id)}/in-layouts`;
  api('GET', path)
    .then(({ layouts }) => {
      if (!layouts.length) return;
      el.replaceChildren(
        h('h2', {}, t('inLayouts.title')),
        h('ul', { class: 'contents' }, layouts.map((l) => h('li', {},
          icon('layout', 16),
          h('a', { href: `/l/${encodeURIComponent(l.id)}` }, l.name),
          h('span', { class: 'muted' }, ` ${t('common.by', { name: l.owner.displayName })}`),
          l.times > 1 ? h('span', { class: 'muted' }, `· ${t('inLayouts.times', { count: l.times })}`) : null,
        ))),
      );
      el.hidden = false;
    })
    .catch(() => {
      // Not essential to the page: leave the section out.
    });
  return el;
}
