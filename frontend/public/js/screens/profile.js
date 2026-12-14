// A member's public profile (rules 65, 93): display name, bio, website, the
// number of public layouts and modules, and the layouts and modules
// themselves – layouts first; the Layouts heading is there even when the
// member has none. Never the email (rule 42). On their own profile, a member
// also gets New layout and New module, and sees Discussions: everything
// they've written (rule 102).

import { api } from '../core/api.js';
import { externalLink, h } from '../core/dom.js';
import { t, timeAgo } from '../core/i18n.js';
import { session } from '../core/session.js';
import { composer } from '../ui/comment-thread.js';
import { confirmDialog } from '../ui/dialog.js';
import { dotsIcon } from '../ui/icons.js';
import { menuButton } from '../ui/menu.js';
import { showToast } from '../ui/toast.js';
import { layoutCard } from '../ui/layout-card.js';
import { moduleCard } from '../ui/module-card.js';
import { newLayoutButton } from '../ui/new-layout-dialog.js';
import { newModuleButton } from '../ui/new-module-dialog.js';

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
        h('div', { class: 'section-head' }, h('h2', {}, t('profile.layouts')), own ? newLayoutButton() : null),
        layouts.layouts.length ? layoutCards : h('p', { class: 'muted' }, t('common.none')),
        layouts.nextOffset != null ? h('p', { class: 'muted' }, t('profile.showingRecent', { count: layouts.layouts.length })) : '',
        h('div', { class: 'section-head' }, h('h2', {}, t('profile.modules')), own ? newModuleButton() : null),
        gallery.modules.length ? cards : h('p', { class: 'muted' }, t('common.noPublicModules')),
        gallery.nextOffset != null ? h('p', { class: 'muted' }, t('profile.showingRecent', { count: gallery.modules.length })) : '',
        own ? discussions() : '',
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

// --- Discussions (rule 102, US-8.9) -----------------------------------------------

const pageHref = (kind, id) => `/${kind === 'layout' ? 'l' : 'm'}/${encodeURIComponent(id)}`;

// What an entry is on, linking there: "On Corner shop", or for a layout note
// "Note on Straight road in Club layout 2027".
function whereText(e) {
  if (!e.on) return null;
  const anchor = `#comment-${encodeURIComponent(e.id)}`;
  if (e.kind === 'comment' || e.kind === 'reply') {
    return h('span', {}, t('discussions.on'), ' ', h('a', { href: pageHref(e.on.kind, e.on.id) + anchor }, e.on.name));
  }
  const item = e.item?.name ?? t('layouts.notAvailable');
  // The layout, when they may open it; otherwise their own module or layout,
  // where Notes from layouts shows the note (rule 99).
  const layout = e.on.canOpen ? h('a', { href: pageHref('layout', e.on.id) + anchor }, e.on.name) : h('span', {}, e.on.name);
  const itemEl = !e.on.canOpen && e.item?.name ? h('a', { href: pageHref(e.item.kind, e.item.id) }, item) : h('span', {}, item);
  return h('span', {},
    t('discussions.noteOn'), ' ', itemEl, ' ', t('discussions.in'), ' ', layout,
    e.removed ? h('span', { class: 'muted' }, ` · ${t('notes.removedMark')}`) : null,
  );
}

const REASONS = {
  not_available: 'discussions.notAvailable',
  comments_off: 'discussions.commentsOff',
  parent_hidden: 'discussions.parentHidden',
};

function discussions() {
  const list = h('ul', { class: 'discussions' });
  const more = h('button', { type: 'button', class: 'btn btn-secondary', hidden: true }, t('discussions.showMore'));
  const section = h('section', { class: 'discussions-section' },
    h('div', { class: 'section-head' }, h('h2', {}, t('discussions.title'))),
    h('p', { class: 'muted' }, t('discussions.intro')),
    list, more,
  );
  let next = 0;

  async function load(reset = false) {
    if (reset) next = 0;
    more.disabled = true;
    let data;
    try {
      data = await api('GET', `/api/me/discussions?offset=${next}`);
    } catch (err) {
      list.replaceChildren(h('li', { class: 'muted' }, err.message));
      return;
    }
    const rows = data.entries.map((e) => entry(e));
    if (reset) list.replaceChildren(...rows);
    else list.append(...rows);
    if (!list.children.length) list.replaceChildren(h('li', { class: 'muted' }, t('common.none')));
    next = data.nextOffset;
    more.hidden = next == null;
    more.disabled = false;
  }
  more.addEventListener('click', () => load());

  function entry(e) {
    const li = h('li', { class: `discussion${e.visible ? '' : ' is-muted'}` });
    const text = h('p', { class: 'plain-text discussion-text clamped', tabindex: '0', title: t('discussions.showAll') }, e.text);
    const toggle = () => text.classList.toggle('clamped');
    text.addEventListener('click', toggle);
    text.addEventListener('keydown', (ev) => {
      if (ev.key === 'Enter') toggle();
    });
    const menu = menuButton({
      label: t('comments.actions', { name: session.user.displayName }),
      content: dotsIcon(18),
      buttonClass: 'icon-btn comment-menu',
      items: [
        { label: t('comments.edit'), icon: 'pencil', onSelect: () => edit() },
        { label: t('common.delete'), icon: 'trash', danger: true, onSelect: () => remove() },
      ],
    });
    function draw(body) {
      li.replaceChildren(...[
        h('div', { class: 'comment-head' },
          h('span', { class: 'discussion-where' }, whereText(e) ?? h('span', { class: 'muted' }, t(`discussions.kind.${e.kind}`))),
          menu.el,
        ),
        h('p', { class: 'discussion-meta muted' },
          [
            e.replyTo ? t('discussions.replyTo', { name: e.replyTo }) : null,
            timeAgo(e.created),
            e.edited ? t('comments.edited') : null,
          ].filter(Boolean).join(' · '),
        ),
        e.visible ? null : h('p', { class: 'discussion-hidden' }, t('discussions.notVisible', { reason: t(REASONS[e.reason] ?? 'discussions.notAvailable') })),
        body,
      ].filter(Boolean));
    }
    function edit() {
      draw(composer({
        label: t('comments.edit'), value: e.text, submitLabel: t('common.save'), autofocus: true,
        onSubmit: async (value) => {
          const { comment } = await api('PATCH', `/api/comments/${encodeURIComponent(e.id)}`, { text: value });
          e.text = comment.text;
          e.edited = comment.edited;
          text.textContent = e.text;
          draw(text);
        },
        onCancel: () => draw(text),
      }).el);
    }
    async function remove() {
      const note = e.kind === 'note' || e.kind === 'note-reply';
      const title = e.replies
        ? t(note ? 'comments.deleteNoteWithReplies' : 'comments.deleteWithReplies', { count: e.replies })
        : t(note ? 'comments.deleteNoteTitle' : 'comments.deleteTitle');
      if (!await confirmDialog({ title, text: t('comments.deleteText') })) return;
      try {
        await api('DELETE', `/api/comments/${encodeURIComponent(e.id)}`);
      } catch (err) {
        showToast(err.message);
        return;
      }
      load(true); // replies of their own under it may have gone too
    }
    draw(text);
    return li;
  }

  load(true);
  return section;
}
