// Gallery (ui/02), called "Modules" in the navigation: all public modules,
// newest change first, with search and "Load more". Open to everyone (rule 57).

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { navigate } from '../core/router.js';
import { icon } from '../ui/icons.js';
import { moduleCard } from '../ui/module-card.js';

export function mount(root, params, query) {
  const q = (query.get('q') ?? '').trim();
  let offset = 0;
  let alive = true;

  const input = h('input', {
    type: 'search', name: 'q', value: q, placeholder: t('gallery.searchPlaceholder'), 'aria-label': t('gallery.searchLabel'),
  });
  const form = h('form', { class: 'toolbar', role: 'search' },
    h('div', { class: 'search-field' }, icon('search'), input),
    h('button', { type: 'submit', class: 'btn btn-secondary' }, t('common.search')),
  );
  form.addEventListener('submit', (e) => {
    e.preventDefault();
    const value = input.value.trim();
    navigate(value ? `/gallery?q=${encodeURIComponent(value)}` : '/gallery');
  });

  const cards = h('div', { class: 'cards' });
  const status = h('p', { class: 'muted', role: 'status' });
  const more = h('button', { type: 'button', class: 'btn btn-secondary load-more', hidden: true }, t('common.loadMore'));
  more.addEventListener('click', load);

  async function load() {
    more.disabled = true;
    try {
      const data = await api('GET', `/api/gallery?q=${encodeURIComponent(q)}&offset=${offset}`);
      if (!alive) return;
      for (const m of data.modules) cards.append(moduleCard(m));
      more.hidden = data.nextOffset == null;
      if (data.nextOffset != null) offset = data.nextOffset;
      if (cards.children.length === 0) {
        status.textContent = q ? t('gallery.noMatch', { q }) : t('common.noPublicModules');
      }
    } catch (err) {
      if (alive) status.textContent = err.message;
    } finally {
      more.disabled = false;
    }
  }

  root.append(
    h('div', { class: 'page-head' },
      h('div', {}, h('h1', {}, t('gallery.title')), h('p', {}, t('gallery.intro'))),
    ),
    form, cards, status, more,
  );
  load();
  return () => {
    alive = false;
  };
}
