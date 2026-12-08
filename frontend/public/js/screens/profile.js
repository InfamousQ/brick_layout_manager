// A member's public profile (rules 65, 93): display name, bio, website, the
// number of public layouts and modules, and the layouts and modules
// themselves – layouts first; the Layouts heading is there even when the
// member has none. Never the email (rule 42).

import { api } from '../core/api.js';
import { externalLink, h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { session } from '../core/session.js';
import { layoutCard } from '../ui/layout-card.js';
import { moduleCard } from '../ui/module-card.js';

export function mount(root, { id }) {
  let alive = true;
  const status = h('p', { class: 'muted', role: 'status' }, t('common.loading'));
  root.append(status);

  (async () => {
    try {
      const [{ profile }, gallery, layouts] = await Promise.all([
        api('GET', `/api/profiles/${encodeURIComponent(id)}`),
        api('GET', `/api/gallery?owner=${encodeURIComponent(id)}`),
        api('GET', `/api/gallery/layouts?owner=${encodeURIComponent(id)}`),
      ]);
      if (!alive) return;
      document.title = t('common.pageTitle', { name: profile.displayName });
      const own = session.user?.id === profile.id;
      const count = `${t('count.publicLayouts', { count: profile.publicLayouts })} · ${t('count.publicModules', { count: profile.publicModules })}`;
      const layoutCards = h('div', { class: 'cards' }, layouts.layouts.map((l) => layoutCard(l, layouts.library, { showOwner: false })));
      const cards = h('div', { class: 'cards' }, gallery.modules.map((m) => moduleCard(m, { showOwner: false })));
      root.replaceChildren(
        h('section', { class: 'panel profile-head' },
          h('h1', {}, profile.displayName),
          profile.bio ? h('p', { class: 'plain-text' }, profile.bio) : null,
          h('div', { class: 'meta' },
            h('span', {}, count),
            profile.websiteUrl ? externalLink(profile.websiteUrl, t('common.website')) : null,
            own ? h('a', { href: '/account' }, t('profile.edit')) : null,
          ),
        ),
        h('div', { class: 'section-head' }, h('h2', {}, t('profile.layouts'))),
        layouts.layouts.length ? layoutCards : h('p', { class: 'muted' }, t('common.none')),
        layouts.nextOffset != null ? h('p', { class: 'muted' }, t('profile.showingRecent', { count: layouts.layouts.length })) : '',
        h('div', { class: 'section-head' }, h('h2', {}, t('profile.modules'))),
        gallery.modules.length ? cards : h('p', { class: 'muted' }, t('common.noPublicModules')),
        gallery.nextOffset != null ? h('p', { class: 'muted' }, t('profile.showingRecent', { count: gallery.modules.length })) : '',
      );
    } catch (err) {
      if (!alive) return;
      root.replaceChildren(
        h('h1', {}, err.status === 404 ? t('profile.notFoundTitle') : t('common.somethingWrong')),
        h('p', {}, err.status === 404 ? t('profile.notFoundText') : err.message),
        h('p', {}, h('a', { href: '/gallery' }, t('common.browseModules'))),
      );
    }
  })();

  return () => {
    alive = false;
  };
}
