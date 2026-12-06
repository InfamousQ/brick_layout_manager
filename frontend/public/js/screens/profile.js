// A member's public profile (rule 65): display name, bio, website, the number
// of public modules and the modules themselves. Never the email (rule 42).

import { api } from '../core/api.js';
import { externalLink, h } from '../core/dom.js';
import { session } from '../core/session.js';
import { moduleCard } from '../ui/module-card.js';

export function mount(root, { id }) {
  let alive = true;
  const status = h('p', { class: 'muted', role: 'status' }, 'Loading…');
  root.append(status);

  (async () => {
    try {
      const [{ profile }, gallery] = await Promise.all([
        api('GET', `/api/profiles/${encodeURIComponent(id)}`),
        api('GET', `/api/gallery?owner=${encodeURIComponent(id)}`),
      ]);
      if (!alive) return;
      document.title = `${profile.displayName} – Brick Layout Manager`;
      const own = session.user?.id === profile.id;
      const count = profile.publicModules === 1 ? '1 public module' : `${profile.publicModules} public modules`;
      const cards = h('div', { class: 'cards' }, gallery.modules.map((m) => moduleCard(m, { showOwner: false })));
      root.replaceChildren(
        h('section', { class: 'panel profile-head' },
          h('h1', {}, profile.displayName),
          profile.bio ? h('p', { class: 'plain-text' }, profile.bio) : null,
          h('div', { class: 'meta' },
            h('span', {}, count),
            profile.websiteUrl ? externalLink(profile.websiteUrl, 'Website') : null,
            own ? h('a', { href: '/account' }, 'Edit profile') : null,
          ),
        ),
        h('div', { class: 'section-head' }, h('h2', {}, 'Modules')),
        gallery.modules.length ? cards : h('p', { class: 'muted' }, 'No public modules yet.'),
        gallery.nextOffset != null ? h('p', { class: 'muted' }, 'Showing the 24 most recently changed.') : '',
      );
    } catch (err) {
      if (!alive) return;
      root.replaceChildren(
        h('h1', {}, err.status === 404 ? 'Member not found' : 'Something went wrong'),
        h('p', {}, err.status === 404 ? 'This member doesn’t exist.' : err.message),
        h('p', {}, h('a', { href: '/gallery' }, 'Browse modules')),
      );
    }
  })();

  return () => {
    alive = false;
  };
}
