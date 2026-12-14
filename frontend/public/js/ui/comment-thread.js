// Comment threads (ui/02, "Comment threads"; rules 95–103): one pattern for
// comments on modules and layouts and for layout notes and their replies.
//
// A thread is a tree from the API: { id, parent, author, text, created,
// edited, replies: [...] }, oldest first. It is shown in the member's chosen
// order (rule 103) – the API sends oldest first and the list is turned round
// here for "latest first". Replies are indented with a line on the left; the
// indent stops after 3 levels on phones and 6 on desktop, and deeper replies
// start with "Replying to {name}". Text is plain text (ui/01): inserted as
// text, line breaks kept by CSS.

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { formatNumber, locale, t, timeAgo } from '../core/i18n.js';
import { session } from '../core/session.js';
import { confirmDialog, dialogId } from './dialog.js';
import { dotsIcon, icon } from './icons.js';
import { menuButton } from './menu.js';
import { showToast } from './toast.js';

export const COMMENT_MAX = 2000;
const DESKTOP_LEVELS = 6;
const SHOW_REPLIES = 3;     // a long list of replies shows this many first …
const FOLD_OVER = 5;        // … when it has more than this many

export const latestFirst = () => session.user?.commentOrder === 'latest';

// The member's order (rule 103): the API's oldest first, or turned round.
export function ordered(list) {
  return latestFirst() ? [...list].reverse() : list;
}

// How many comments a tree holds, replies included.
export function countTree(list) {
  return list.reduce((n, c) => n + 1 + countTree(c.replies ?? []), 0);
}

function fullTime(iso) {
  return new Date(iso).toLocaleString(locale(), { dateStyle: 'medium', timeStyle: 'short' });
}

// A text field with Post (or Save) and Cancel, and a counter near the limit.
// onSubmit(text) → Promise; it rejects with the API error, shown under the field.
export function composer({ label, placeholder, submitLabel, value = '', onSubmit, onCancel, autofocus = false }) {
  const id = dialogId('comment-text');
  const area = h('textarea', { id, rows: value ? 4 : 2, value, placeholder, maxlength: COMMENT_MAX + 200 });
  const counter = h('span', { class: 'counter', 'aria-live': 'polite' });
  const error = h('p', { class: 'field-error', role: 'alert', hidden: true });
  const submit = h('button', { type: 'submit', class: 'btn' }, submitLabel);
  const cancel = onCancel ? h('button', { type: 'button', class: 'btn btn-secondary' }, t('common.cancel')) : null;

  function update() {
    const n = area.value.length;
    counter.hidden = n < COMMENT_MAX - 200;
    counter.textContent = `${formatNumber(n)} / ${formatNumber(COMMENT_MAX)}`;
    counter.classList.toggle('over', n > COMMENT_MAX);
    submit.disabled = area.value.trim() === '' || n > COMMENT_MAX;
  }
  area.addEventListener('input', update);
  update();

  const form = h('form', { class: 'comment-form', novalidate: true },
    label ? h('label', { for: id, class: 'visually-hidden' }, label) : null,
    area,
    error,
    h('div', { class: 'comment-form-actions' }, counter, cancel, submit),
  );
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    if (submit.disabled) return;
    submit.disabled = true;
    error.hidden = true;
    try {
      await onSubmit(area.value);
      area.value = '';
    } catch (err) {
      error.textContent = err.fields?.text ?? err.message;
      error.hidden = false;
    }
    update();
  });
  // Ctrl+Enter posts, Esc cancels.
  area.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      form.requestSubmit();
    } else if (e.key === 'Escape' && cancel) {
      e.preventDefault();
      e.stopPropagation();
      onCancel();
    }
  });
  cancel?.addEventListener('click', () => onCancel());
  if (autofocus) queueMicrotask(() => area.focus());
  return { el: form, focus: () => area.focus() };
}

// renderThread(list, opts) → <ul> of comments.
// opts: {
//   canReply: the viewer may reply (a signed-in member who can see it),
//   canModerate(c): the viewer may delete c without having written it
//     (the item's owner, for layout notes also the placed item's owner, admins),
//   onChange(): something was added, edited or deleted – reload the thread,
//   noun: 'comment' | 'note' (the words in the confirm dialog),
// }
export function renderThread(list, opts) {
  const state = { opts, replyingTo: null, editing: null, unfolded: opts.unfolded ?? new Set() };
  const root = h('ul', { class: 'comment-list' });
  const draw = () => {
    root.replaceChildren(...ordered(list).map((c) => commentEl(c, 0, null, state, draw)));
  };
  draw();
  return root;
}

// One comment at `depth` (0 for the top level) with its replies under it.
function commentEl(c, depth, parent, state, draw) {
  const { opts } = state;
  const user = session.user;
  const own = !!user && user.id === c.author.id;
  const canDelete = own || (!!user && opts.canModerate?.(c));
  const li = h('li', { class: 'comment', id: `comment-${c.id}`, 'data-depth': String(depth) });

  const head = h('div', { class: 'comment-head' },
    h('a', { href: `/u/${encodeURIComponent(c.author.id)}`, class: 'comment-author' }, c.author.displayName),
    h('time', { datetime: c.created, title: fullTime(c.created) }, timeAgo(c.created)),
    c.edited ? h('span', { class: 'muted', title: fullTime(c.edited) }, `· ${t('comments.edited')}`) : null,
  );
  if (own || canDelete) {
    const items = [];
    if (own) items.push({ label: t('comments.edit'), icon: 'pencil', onSelect: () => { state.editing = c.id; state.replyingTo = null; draw(); } });
    if (canDelete) items.push({ label: t('common.delete'), icon: 'trash', danger: true, onSelect: () => remove(c, opts) });
    head.append(menuButton({ label: t('comments.actions', { name: c.author.displayName }), content: dotsIcon(18), buttonClass: 'icon-btn comment-menu', items }).el);
  }
  li.append(head);

  // Below the last indented level, say whom a reply answers.
  if (parent && depth >= 4) {
    li.append(h('p', { class: `reply-to${depth > DESKTOP_LEVELS ? '' : ' phone-only'}` }, t('comments.replyingTo', { name: parent.author.displayName })));
  }

  if (state.editing === c.id) {
    li.append(composer({
      label: t('comments.edit'), value: c.text, submitLabel: t('common.save'), autofocus: true,
      onSubmit: async (text) => {
        await api('PATCH', `/api/comments/${encodeURIComponent(c.id)}`, { text });
        state.editing = null;
        opts.onChange();
      },
      onCancel: () => {
        state.editing = null;
        draw();
      },
    }).el);
  } else {
    li.append(h('p', { class: 'plain-text comment-text' }, c.text));
  }

  if (opts.canReply && state.editing !== c.id) {
    const replyBtn = h('button', { type: 'button', class: 'link-btn comment-reply-btn' }, icon('comment', 16), t('comments.reply'));
    replyBtn.addEventListener('click', () => {
      state.replyingTo = state.replyingTo === c.id ? null : c.id;
      state.editing = null;
      draw();
    });
    li.append(h('div', { class: 'comment-actions' }, replyBtn));
  }
  if (state.replyingTo === c.id) {
    li.append(composer({
      label: t('comments.replyTo', { name: c.author.displayName }),
      placeholder: t('comments.replyPlaceholder'), submitLabel: t('comments.post'), autofocus: true,
      onSubmit: async (text) => {
        await api('POST', `/api/comments/${encodeURIComponent(c.id)}/replies`, { text });
        state.replyingTo = null;
        state.unfolded.add(c.id); // the new reply is shown
        opts.onChange();
      },
      onCancel: () => {
        state.replyingTo = null;
        draw();
      },
    }).el);
  }

  const replies = ordered(c.replies ?? []);
  if (replies.length) {
    const folded = replies.length > FOLD_OVER && !state.unfolded.has(c.id);
    const shown = folded ? replies.slice(0, SHOW_REPLIES) : replies;
    const children = shown.map((r) => commentEl(r, depth + 1, c, state, draw));
    // Desktop indents 6 levels; deeper replies line up with the last level.
    const nested = depth + 1 <= DESKTOP_LEVELS;
    const more = folded ? moreButton(replies.length - shown.length, () => {
      state.unfolded.add(c.id);
      draw();
    }) : null;
    if (nested) {
      li.append(h('ul', { class: 'comment-replies', 'data-level': String(depth + 1) }, children, more));
    } else {
      // Not nested any further: the replies follow this comment in its own list.
      li.append(h('ul', { class: 'comment-replies flat' }, children, more));
    }
  }
  return li;
}

function moreButton(n, onClick) {
  const b = h('button', { type: 'button', class: 'link-btn' }, t('comments.showMore', { count: n }));
  b.addEventListener('click', onClick);
  return h('li', { class: 'comment-more' }, b);
}

async function remove(c, opts) {
  const n = countTree(c.replies ?? []);
  const note = opts.noun === 'note';
  const title = n
    ? t(note ? 'comments.deleteNoteWithReplies' : 'comments.deleteWithReplies', { count: n })
    : t(note ? 'comments.deleteNoteTitle' : 'comments.deleteTitle');
  if (!await confirmDialog({ title, text: t('comments.deleteText') })) return;
  try {
    await api('DELETE', `/api/comments/${encodeURIComponent(c.id)}`);
  } catch (err) {
    showToast(err.message);
  }
  opts.onChange();
}

// When the address points at a comment (#comment-…), scroll to it and mark it.
export function revealLinkedComment(container) {
  const m = /^#(comment-[\w-]+)$/.exec(location.hash);
  if (!m) return;
  const el = container.querySelector(`#${CSS.escape(m[1])}`);
  if (!el) return;
  el.classList.add('is-linked');
  el.scrollIntoView({ block: 'center' });
}

// The Comments section under a module or layout view (US-8.1, US-8.2):
// heading with the count, the field for members, *Sign in to comment* for
// visitors, the thread, or *Comments are turned off*.
// kind: 'module' | 'layout'; ownerId: the item's owner (who may delete any comment).
export function commentsSection({ kind, id, ownerId }) {
  const heading = h('h2', {}, t('comments.title'));
  const body = h('div', { class: 'comments-body' }, h('p', { class: 'muted' }, t('common.loading')));
  const el = h('section', { class: 'comments', id: 'comments', 'aria-labelledby': dialogId('comments') }, heading, body);
  heading.id = el.getAttribute('aria-labelledby');
  const path = `/api/${kind === 'layout' ? 'layouts' : 'modules'}/${encodeURIComponent(id)}/comments`;
  const unfolded = new Set();
  let first = true;

  async function load() {
    let data;
    try {
      data = await api('GET', path);
    } catch (err) {
      body.replaceChildren(h('p', { class: 'muted' }, err.message));
      return;
    }
    const user = session.user;
    heading.textContent = data.count ? t('comments.titleCount', { count: data.count }) : t('comments.title');
    if (!data.commentsOn) {
      body.replaceChildren(h('p', { class: 'muted' }, t('comments.off')));
      return;
    }
    const isAdmin = !!user?.roles?.includes('admin');
    const write = user
      ? composer({
          label: t('comments.write'), placeholder: t('comments.write'), submitLabel: t('comments.post'),
          onSubmit: async (text) => {
            await api('POST', path, { text });
            await load();
          },
        }).el
      : h('p', { class: 'muted' }, h('a', { href: `/sign-in?next=${encodeURIComponent(location.pathname)}` }, t('comments.signIn')));
    body.replaceChildren(
      write,
      data.comments.length
        ? renderThread(data.comments, {
            canReply: !!user,
            canModerate: () => isAdmin || user?.id === ownerId,
            onChange: load,
            unfolded,
          })
        : h('p', { class: 'muted' }, t('comments.none')),
    );
    if (first) {
      first = false;
      revealLinkedComment(body);
    }
  }
  load();
  return el;
}

// The Comments switch in Module details and Layout details (US-8.4, rule 96):
// turning comments off hides them without deleting them. Saved at once, on
// its own – it isn't an edit, so "last changed" stays.
// kind: 'module' | 'layout'; save(on) → Promise (rejects with the API error).
export function commentsSwitch({ kind, on, save }) {
  const labelId = dialogId('comments-on');
  const sw = h('button', { type: 'button', role: 'switch', class: 'switch', 'aria-labelledby': labelId });
  const hint = h('span', { class: 'field-hint' });
  const error = h('p', { class: 'field-error', role: 'alert', hidden: true });
  let current = on;
  const show = () => {
    sw.setAttribute('aria-checked', current ? 'true' : 'false');
    hint.textContent = t(current
      ? (kind === 'layout' ? 'comments.switchOnLayout' : 'comments.switchOnModule')
      : 'comments.switchOff');
  };
  sw.addEventListener('click', async () => {
    error.hidden = true;
    sw.disabled = true;
    try {
      await save(!current);
      current = !current;
    } catch (err) {
      error.textContent = err.message;
      error.hidden = false;
    }
    sw.disabled = false;
    show();
  });
  show();
  return h('div', { class: 'field' },
    h('div', { class: 'switch-row' },
      h('span', { class: 'switch-text' }, h('span', { class: 'field-label', id: labelId }, t('comments.title')), hint),
      sw,
    ),
    error,
  );
}
