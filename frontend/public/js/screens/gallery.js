// Gallery (ui/02): public layouts (/gallery/layouts, rule 93) or public
// modules (/gallery, rule 57) by every builder – Layouts and Modules in the
// navigation – newest change first, with search and "Load more". Open to
// everyone; members also get New layout or New module.

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { navigate } from '../core/router.js';
import { session } from '../core/session.js';
import { icon } from '../ui/icons.js';
import { layoutCard } from '../ui/layout-card.js';
import { moduleCard } from '../ui/module-card.js';
import { newLayoutButton } from '../ui/new-layout-dialog.js';
import { newModuleButton } from '../ui/new-module-dialog.js';

export function mount(root, params, query) {
  const layouts = location.pathname === '/gallery/layouts';
  const path = layouts ? '/gallery/layouts' : '/gallery';
  const q = (query.get('q') ?? '').trim();
  let offset = 0;
  let alive = true;

  const input = h('input', {
    type: 'search', name: 'q', value: q,
    placeholder: t(layouts ? 'gallery.searchLayoutsPlaceholder' : 'gallery.searchPlaceholder'),
    'aria-label': t(layouts ? 'gallery.searchLayoutsLabel' : 'gallery.searchLabel'),
  });
  const form = h('form', { class: 'toolbar', role: 'search' },
    h('div', { class: 'search-field' }, icon('search'), input),
    h('button', { type: 'submit', class: 'btn btn-secondary' }, t('common.search')),
  );
  form.addEventListener('submit', (e) => {
    e.preventDefault();
    const value = input.value.trim();
    navigate(value ? `${path}?q=${encodeURIComponent(value)}` : path);
  });

  const cards = h('div', { class: 'cards' });
  const status = h('p', { class: 'muted', role: 'status' });
  const more = h('button', { type: 'button', class: 'btn btn-secondary load-more', hidden: true }, t('common.loadMore'));
  more.addEventListener('click', load);

  async function load() {
    more.disabled = true;
    try {
      const data = await api('GET', `/api${path}?q=${encodeURIComponent(q)}&offset=${offset}`);
      if (!alive) return;
      if (layouts) for (const l of data.layouts) cards.append(layoutCard(l, data.library));
      else for (const m of data.modules) cards.append(moduleCard(m));
      more.hidden = data.nextOffset == null;
      if (data.nextOffset != null) offset = data.nextOffset;
      if (cards.children.length === 0) {
        status.textContent = layouts
          ? (q ? t('gallery.noMatchLayouts', { q }) : t('common.noPublicLayouts'))
          : (q ? t('gallery.noMatch', { q }) : t('common.noPublicModules'));
      }
    } catch (err) {
      if (alive) status.textContent = err.message;
    } finally {
      more.disabled = false;
    }
  }

  root.append(
    h('div', { class: 'page-head' },
      h('div', {}, h('h1', {}, t(layouts ? 'nav.layouts' : 'nav.modules')), h('p', {}, t(layouts ? 'gallery.introLayouts' : 'gallery.intro'))),
      session.user ? (layouts ? newLayoutButton({ large: true }) : newModuleButton({ large: true })) : null,
    ),
    form, cards, status, more,
  );
  load();
  return () => {
    alive = false;
  };
}
