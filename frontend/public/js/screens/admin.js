// Admin panel (ui/02, Admin): two tabs.
// - Members (/admin/members; /admin leads there): every member with email, roles, status and module
//   count; search by name or email; a ⋯ menu per member to give or remove the
//   Admin and Display coordinator roles and to block or unblock (US-5.1–5.3).
// - Settings (/admin/settings): app-wide switches – for now whether sign-up
//   is open (rule 81) – and what the server sees of the admin's own address,
//   to check the rate limits' CLIENT_IP_HEADER setting (tech/04).

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { formatDate, t } from '../core/i18n.js';
import { navigate } from '../core/router.js';
import { loadSession, session } from '../core/session.js';
import { updateSettings } from '../core/settings.js';
import { confirmDialog } from '../ui/dialog.js';
import { dotsIcon, icon } from '../ui/icons.js';
import { menuButton } from '../ui/menu.js';
import { showToast } from '../ui/toast.js';

const TABS = [
  ['members', 'admin.tabMembers'],
  ['settings', 'admin.tabSettings'],
];

const ROLE_NAMES = { admin: 'admin.roleAdmin', coordinator: 'admin.roleCoordinator' };

const initials = (name) => name.split(/\s+/).filter(Boolean).slice(0, 2).map((w) => [...w][0].toUpperCase()).join('');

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
  if (!user.roles.includes('admin') || !TABS.some(([name]) => name === tab)) {
    root.append(
      h('div', { class: 'narrow panel auth' },
        h('h1', {}, t('common.pageNotFound')),
        h('p', {}, h('a', { href: '/' }, t('admin.frontPage'))),
      ),
    );
    return;
  }

  const state = { alive: true, cleanups: [] };
  const body = h('div', { class: 'admin-body' });
  root.append(
    h('div', { class: 'page-head' },
      h('div', {}, h('h1', {}, t('admin.title')), h('p', {}, t('admin.intro'))),
    ),
    h('nav', { class: 'tabs', 'aria-label': t('admin.sections') },
      TABS.map(([name, label]) => h('a', { href: `/admin/${name}`, 'aria-current': name === tab ? 'page' : null }, t(label))),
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

  const search = h('input', { type: 'search', placeholder: t('admin.searchPlaceholder'), 'aria-label': t('admin.searchLabel') });
  search.addEventListener('input', () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      q = search.value.trim();
      load({ reset: true });
    }, 250);
  });
  const list = h('ul', { class: 'rows member-rows' });
  const status = h('p', { class: 'muted', role: 'status' }, t('common.loading'));
  const more = h('button', { type: 'button', class: 'btn btn-secondary load-more', hidden: true }, t('common.loadMore'));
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
      status.textContent = list.children.length ? '' : q ? t('admin.noMatch', { q }) : t('admin.noMembers');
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
    const label = self ? t('admin.you', { name: m.displayName }) : m.displayName;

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
      const name = { name: m.displayName };
      if (has(role)) {
        if (self && role === 'admin') {
          const ok = await confirmDialog({
            title: t('admin.removeOwnAdminTitle'),
            text: t('admin.removeOwnAdminText'),
            confirmLabel: t('admin.remove'),
          });
          if (!ok) return;
        }
        change({ roles: m.roles.filter((r) => r !== role) },
          t(role === 'admin' ? 'admin.noLongerAdmin' : 'admin.noLongerCoordinator', name));
      } else {
        if (role === 'admin') {
          const ok = await confirmDialog({
            title: t('admin.makeAdminTitle', name),
            text: t('admin.makeAdminText'),
            confirmLabel: t('admin.makeAdmin'),
            danger: false,
          });
          if (!ok) return;
        }
        change({ roles: [...m.roles, role] }, t(role === 'admin' ? 'admin.nowAdmin' : 'admin.nowCoordinator', name));
      }
    }

    async function toggleBlock() {
      if (blocked) {
        change({ status: 'active' }, t('admin.unblocked', { name: m.displayName }));
        return;
      }
      const ok = await confirmDialog({
        title: self ? t('admin.blockSelfTitle') : t('admin.blockTitle', { name: m.displayName }),
        text: self ? t('admin.blockSelfText') : t('admin.blockText'),
        confirmLabel: t('admin.block'),
      });
      if (ok) change({ status: 'blocked' }, t('admin.blocked', { name: m.displayName }));
    }

    const menu = menuButton({
      label: t('admin.actionsFor', { name: m.displayName }),
      content: dotsIcon(),
      items: () => [
        ...(blocked ? [] : [{ label: t('admin.viewProfile'), icon: 'external', href: `/u/${encodeURIComponent(m.id)}` }, 'separator']),
        { label: has('admin') ? t('admin.removeAdmin') : t('admin.makeAdmin'), icon: 'lock', onSelect: () => toggleRole('admin') },
        {
          label: has('coordinator') ? t('admin.removeCoordinator') : t('admin.makeCoordinator'),
          icon: 'check', onSelect: () => toggleRole('coordinator'),
        },
        'separator',
        blocked
          ? { label: t('admin.unblock'), icon: 'check', onSelect: toggleBlock }
          : { label: t('admin.block'), icon: 'close', danger: true, onSelect: toggleBlock },
      ],
    });

    const badges = [
      ...['admin', 'coordinator'].filter(has).map((r) => h('span', { class: 'badge badge-role' }, t(ROLE_NAMES[r]))),
      blocked ? h('span', { class: 'badge badge-blocked' }, t('admin.badgeBlocked')) : null,
      m.emailConfirmed ? null : h('span', { class: 'badge badge-hidden' }, t('admin.badgeUnconfirmed')),
    ].filter(Boolean);

    const row = h('li', { class: `row-card member-row${blocked ? ' locked' : ''}` },
      h('div', { class: 'row-main' },
        h('span', { class: 'avatar', 'aria-hidden': 'true' }, initials(m.displayName)),
        h('span', { class: 'row-text' },
          h('span', { class: 'row-title' }, label),
          h('span', { class: 'row-meta member-email' }, m.email),
          badges.length ? h('span', { class: 'row-meta' }, badges) : null,
          h('span', { class: 'row-meta' }, t('admin.joined', { modules: t('count.modules', { count: m.modules }), date: formatDate(m.createdAt) })),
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
  const signUpText = h('span', { class: 'field-hint' }, t('common.loading'));
  const signUpError = h('p', { class: 'field-error', role: 'alert', hidden: true });
  const client = h('dl', { class: 'facts' });
  const clientNotice = h('div', { class: 'notice', hidden: true });

  function show(data) {
    const open = data.settings.signUpOpen;
    updateSettings({ signUpOpen: open });
    signUpSwitch.setAttribute('aria-checked', open ? 'true' : 'false');
    signUpSwitch.disabled = false;
    signUpText.textContent = open ? t('admin.signUpOpenText') : t('admin.signUpClosedText');

    const c = data.client;
    const fact = (term, value) => [h('dt', {}, term), h('dd', {}, value || '–')];
    client.replaceChildren(
      ...fact(t('admin.factAddress'), c.address),
      ...fact(t('admin.factFrom'), !c.header ? t('admin.fromUnset')
        : c.headerOK ? t('admin.fromHeader', { header: c.header }) : t('admin.fromUnreadable', { header: c.header })),
      ...fact(t('admin.factConnection'), c.remoteAddr),
      ...fact('X-Forwarded-For', c.xForwardedFor),
      ...fact('X-Real-IP', c.xRealIp),
    );
    clientNotice.replaceChildren(icon('warning'),
      h('span', {}, c.header ? t('admin.noticeUnreadable', { header: c.header }) : t('admin.noticeUnset')));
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
      showToast(open ? t('admin.signUpNowOpen') : t('admin.signUpNowClosed'));
    } catch (err) {
      signUpError.textContent = err.message;
      signUpError.hidden = false;
      signUpSwitch.disabled = false;
    }
  });

  body.append(
    h('section', { class: 'panel settings-section', 'aria-labelledby': 'settings-accounts' },
      h('h2', { id: 'settings-accounts' }, t('admin.accounts')),
      h('div', { class: 'switch-row' },
        h('span', { class: 'switch-text' }, h('span', { class: 'field-label', id: 'setting-sign-up' }, t('admin.signUpOpen')), signUpText),
        signUpSwitch,
      ),
      signUpError,
      h('p', { class: 'field-hint' }, t('admin.firstAccount')),
    ),
    h('section', { class: 'panel settings-section', 'aria-labelledby': 'settings-limits' },
      h('h2', { id: 'settings-limits' }, t('admin.visitorAddresses')),
      h('p', { class: 'field-hint' }, t('admin.addressesIntro')),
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
