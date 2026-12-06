// Admin panel (ui/02, Admin): two tabs.
// - Members (/admin/members; /admin leads there): every member with email, roles, status and module
//   count; search by name or email; a ⋯ menu per member to give or remove the
//   Admin and Display coordinator roles and to block or unblock (US-5.1–5.3).
// - Settings (/admin/settings): app-wide switches – for now whether sign-up
//   is open (rule 81) – and what the server sees of the admin's own address,
//   to check the rate limits' CLIENT_IP_HEADER setting (tech/04).

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { navigate } from '../core/router.js';
import { loadSession, session } from '../core/session.js';
import { updateSettings } from '../core/settings.js';
import { confirmDialog } from '../ui/dialog.js';
import { dotsIcon, icon } from '../ui/icons.js';
import { menuButton } from '../ui/menu.js';
import { countText } from '../ui/module-card.js';
import { showToast } from '../ui/toast.js';

const TABS = [
  ['members', 'Members'],
  ['settings', 'Settings'],
];

const ROLE_NAMES = { admin: 'Admin', coordinator: 'Display coordinator' };

const initials = (name) => name.split(/\s+/).filter(Boolean).slice(0, 2).map((w) => [...w][0].toUpperCase()).join('');
const dateText = (iso) => new Date(iso).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' });

export function mount(root, params) {
  const user = session.user;
  if (!user) {
    navigate(`/sign-in?next=${encodeURIComponent(location.pathname)}`, { replace: true });
    return;
  }
  if (!params.tab) {
    navigate('/admin/members', { replace: true });
    return;
  }
  const tab = params.tab;
  if (!user.roles.includes('admin') || !TABS.some(([t]) => t === tab)) {
    root.append(
      h('div', { class: 'narrow panel auth' },
        h('h1', {}, 'Page not found'),
        h('p', {}, h('a', { href: '/' }, 'Go to the front page')),
      ),
    );
    return;
  }

  const state = { alive: true, cleanups: [] };
  const body = h('div', { class: 'admin-body' });
  root.append(
    h('div', { class: 'page-head' },
      h('div', {}, h('h1', {}, 'Admin'), h('p', {}, 'Members and settings for the whole site.')),
    ),
    h('nav', { class: 'tabs', 'aria-label': 'Admin sections' },
      TABS.map(([t, label]) => h('a', { href: `/admin/${t}`, 'aria-current': t === tab ? 'page' : null }, label)),
    ),
    body,
  );
  if (tab === 'settings') settingsTab(body, state);
  else membersTab(body, state);

  return () => {
    state.alive = false;
    for (const fn of state.cleanups) fn();
  };
}

// After an admin changes their own account (lost the admin role, blocked
// themselves), the session decides where they can go.
async function refreshSelf() {
  try {
    await loadSession();
  } catch {
    session.set(null);
  }
  if (!session.user?.roles.includes('admin')) navigate('/', { replace: true, force: true });
}

// --- Members -------------------------------------------------------------------------

function membersTab(body, state) {
  let q = '';
  let offset = 0;
  let loadId = 0;
  let searchTimer = null;
  state.cleanups.push(() => clearTimeout(searchTimer));

  const search = h('input', { type: 'search', placeholder: 'Name or email', 'aria-label': 'Search members' });
  search.addEventListener('input', () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      q = search.value.trim();
      load({ reset: true });
    }, 250);
  });
  const list = h('ul', { class: 'rows member-rows' });
  const status = h('p', { class: 'muted', role: 'status' }, 'Loading…');
  const more = h('button', { type: 'button', class: 'btn btn-secondary load-more', hidden: true }, 'Load more');
  more.addEventListener('click', () => load({ reset: false }));

  async function load({ reset }) {
    const id = ++loadId;
    if (reset) offset = 0;
    more.disabled = true;
    try {
      const data = await api('GET', `/api/admin/users?q=${encodeURIComponent(q)}&offset=${offset}`);
      if (!state.alive || id !== loadId) return;
      const rows = data.users.map(memberRow);
      if (reset) list.replaceChildren(...rows);
      else list.append(...rows);
      more.hidden = data.nextOffset == null;
      if (data.nextOffset != null) offset = data.nextOffset;
      status.textContent = list.children.length ? '' : q ? `No members match “${q}”.` : 'No members yet.';
      status.hidden = list.children.length > 0;
    } catch (err) {
      if (!state.alive || id !== loadId) return; // a newer search has taken over
      status.textContent = err.message;
      status.hidden = false;
    } finally {
      more.disabled = false;
    }
  }

  function memberRow(m) {
    const self = m.id === session.user?.id;
    const blocked = m.status === 'blocked';
    const has = (role) => m.roles.includes(role);
    const label = `${m.displayName}${self ? ' (you)' : ''}`;

    async function change(body, done) {
      try {
        const { user } = await api('PATCH', `/api/admin/users/${encodeURIComponent(m.id)}`, body);
        if (!state.alive) return;
        row.replaceWith(memberRow(user));
        showToast(done);
        if (self) await refreshSelf();
      } catch (err) {
        showToast(err.message);
      }
    }

    async function toggleRole(role) {
      const name = ROLE_NAMES[role];
      if (has(role)) {
        if (self && role === 'admin') {
          const ok = await confirmDialog({
            title: 'Remove your own admin role?',
            text: 'You lose access to the admin panel at once. Another admin can give it back.',
            confirmLabel: 'Remove',
          });
          if (!ok) return;
        }
        change({ roles: m.roles.filter((r) => r !== role) }, `${m.displayName} is no longer ${name === 'Admin' ? 'an admin' : 'a display coordinator'}.`);
      } else {
        if (role === 'admin') {
          const ok = await confirmDialog({
            title: `Make “${m.displayName}” an admin?`,
            text: 'Admins can block members, change anyone’s roles and change the site’s settings.',
            confirmLabel: 'Make admin',
            danger: false,
          });
          if (!ok) return;
        }
        change({ roles: [...m.roles, role] }, `${m.displayName} is now ${role === 'admin' ? 'an admin' : 'a display coordinator'}.`);
      }
    }

    async function toggleBlock() {
      if (blocked) {
        change({ status: 'active' }, `${m.displayName} is unblocked.`);
        return;
      }
      const ok = await confirmDialog({
        title: self ? 'Block your own account?' : `Block “${m.displayName}”?`,
        text: `${self ? 'You are' : 'They are'} signed out everywhere and can’t sign in. Public modules are hidden from everyone but admins until the account is unblocked.`,
        confirmLabel: 'Block',
      });
      if (ok) change({ status: 'blocked' }, `${m.displayName} is blocked.`);
    }

    const menu = menuButton({
      label: `Actions for ${m.displayName}`,
      content: dotsIcon(),
      items: () => [
        ...(blocked ? [] : [{ label: 'View profile', icon: 'external', href: `/u/${encodeURIComponent(m.id)}` }, 'separator']),
        { label: has('admin') ? 'Remove admin role' : 'Make admin', icon: 'lock', onSelect: () => toggleRole('admin') },
        {
          label: has('coordinator') ? 'Remove display coordinator role' : 'Make display coordinator',
          icon: 'check', onSelect: () => toggleRole('coordinator'),
        },
        'separator',
        blocked
          ? { label: 'Unblock', icon: 'check', onSelect: toggleBlock }
          : { label: 'Block', icon: 'close', danger: true, onSelect: toggleBlock },
      ],
    });

    const badges = [
      ...['admin', 'coordinator'].filter(has).map((r) => h('span', { class: 'badge badge-role' }, ROLE_NAMES[r])),
      blocked ? h('span', { class: 'badge badge-blocked' }, 'Blocked') : null,
      m.emailConfirmed ? null : h('span', { class: 'badge badge-hidden' }, 'Email not confirmed'),
    ].filter(Boolean);

    const row = h('li', { class: `row-card member-row${blocked ? ' locked' : ''}` },
      h('div', { class: 'row-main' },
        h('span', { class: 'avatar', 'aria-hidden': 'true' }, initials(m.displayName)),
        h('span', { class: 'row-text' },
          h('span', { class: 'row-title' }, label),
          h('span', { class: 'row-meta member-email' }, m.email),
          badges.length ? h('span', { class: 'row-meta' }, badges) : null,
          h('span', { class: 'row-meta' }, `${countText(m.modules, 'module', 'modules')} · Joined ${dateText(m.createdAt)}`),
        ),
      ),
      menu.el,
    );
    return row;
  }

  body.append(
    h('div', { class: 'toolbar' }, h('div', { class: 'search-field' }, icon('search'), search)),
    list, status, more,
  );
  load({ reset: true });
}

// --- Settings ---------------------------------------------------------------------

function settingsTab(body, state) {
  const signUpSwitch = h('button', { type: 'button', role: 'switch', class: 'switch', 'aria-labelledby': 'setting-sign-up', disabled: true });
  const signUpText = h('span', { class: 'field-hint' }, 'Loading…');
  const signUpError = h('p', { class: 'field-error', role: 'alert', hidden: true });
  const client = h('dl', { class: 'facts' });
  const clientNotice = h('div', { class: 'notice', hidden: true });

  function show(data) {
    const open = data.settings.signUpOpen;
    updateSettings({ signUpOpen: open });
    signUpSwitch.setAttribute('aria-checked', open ? 'true' : 'false');
    signUpSwitch.disabled = false;
    signUpText.textContent = open
      ? 'Open: anyone can create an account.'
      : 'Closed: no one can create an account. Members can still sign in, and the Sign up links are hidden.';

    const c = data.client;
    const fact = (term, value) => [h('dt', {}, term), h('dd', {}, value || '–')];
    client.replaceChildren(
      ...fact('Your address as the server sees it', c.address),
      ...fact('Read from', !c.header ? 'the connection (CLIENT_IP_HEADER isn’t set)'
        : c.headerOK ? `${c.header} header (CLIENT_IP_HEADER)` : `the connection (nothing readable in ${c.header})`),
      ...fact('Connection address', c.remoteAddr),
      ...fact('X-Forwarded-For', c.xForwardedFor),
      ...fact('X-Real-IP', c.xRealIp),
    );
    clientNotice.replaceChildren(icon('warning'),
      h('span', {}, c.header
        ? `Your request has no readable address in the ${c.header} header, so the connection’s address is used. Every visitor may then share one address, and the rate limits apply to all of them together. If another header above shows your own address, set CLIENT_IP_HEADER to its name in the app’s environment settings.`
        : 'CLIENT_IP_HEADER isn’t set, so every visitor may share one address and the rate limits apply to all of them together. If one of the headers above shows your own address, set CLIENT_IP_HEADER to its name in the app’s environment settings.'));
    clientNotice.hidden = Boolean(c.header) && c.headerOK;
  }

  signUpSwitch.addEventListener('click', async () => {
    signUpError.hidden = true;
    signUpSwitch.disabled = true;
    const open = signUpSwitch.getAttribute('aria-checked') !== 'true';
    try {
      const data = await api('PATCH', '/api/admin/settings', { signUpOpen: open });
      if (!state.alive) return;
      show(data);
      showToast(open ? 'Sign-up is open.' : 'Sign-up is closed.');
    } catch (err) {
      signUpError.textContent = err.message;
      signUpError.hidden = false;
      signUpSwitch.disabled = false;
    }
  });

  body.append(
    h('section', { class: 'panel settings-section', 'aria-labelledby': 'settings-accounts' },
      h('h2', { id: 'settings-accounts' }, 'Accounts'),
      h('div', { class: 'switch-row' },
        h('span', { class: 'switch-text' }, h('span', { class: 'field-label', id: 'setting-sign-up' }, 'Sign-up open'), signUpText),
        signUpSwitch,
      ),
      signUpError,
      h('p', { class: 'field-hint' }, 'While the site has no accounts, sign-up stays possible, so the first account (the admin) can always be made.'),
    ),
    h('section', { class: 'panel settings-section', 'aria-labelledby': 'settings-limits' },
      h('h2', { id: 'settings-limits' }, 'Visitor addresses'),
      h('p', { class: 'field-hint' }, 'Sign-up and sign-in are limited per visitor address. This is what the server sees of your own request.'),
      clientNotice,
      client,
    ),
  );

  api('GET', '/api/admin/settings')
    .then((data) => state.alive && show(data))
    .catch((err) => {
      if (state.alive) signUpText.textContent = err.message;
    });
}
