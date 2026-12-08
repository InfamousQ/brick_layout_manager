// A member's public profile (rule 65): display name, bio, website, the number
// of public modules and the modules themselves. Never the email (rule 42).

import { api } from '../core/api.js';
import { externalLink, h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { session } from '../core/session.js';
import { moduleCard } from '../ui/module-card.js';

export function mount(root, { id }) {
  let alive = true;
  const status = h('p', { class: 'muted', role: 'status' }, t('common.loading'));
  root.append(status);

  (async () => {
    try {
      const [{ profile }, gallery] = await Promise.all([
        api('GET', `/api/profiles/${encodeURIComponent(id)}`),
        api('GET', `/api/gallery?owner=${encodeURIComponent(id)}`),
      ]);
      if (!alive) return;
      document.title = t('common.pageTitle', { name: profile.displayName });
      const own = session.user?.id === profile.id;
      const count = t('count.publicModules', { count: profile.publicModules });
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
