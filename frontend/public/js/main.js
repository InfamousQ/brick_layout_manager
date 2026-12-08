// Boot: language, health check (test banner), load the session, start the router.

import { api } from './core/api.js';
import { h } from './core/dom.js';
import { initialLanguage, language, LANGUAGES, setLanguage, subscribeLanguage, t } from './core/i18n.js';
import { addRoute, canLeave, navigate, refresh, setNotFound, startRouter } from './core/router.js';
import { loadSession, session, signOut } from './core/session.js';
import { loadSettings, siteSettings, subscribeSettings } from './core/settings.js';
import * as account from './screens/account.js';
import * as admin from './screens/admin.js';
import * as editor from './screens/editor/editor.js';
import * as gallery from './screens/gallery.js';
import * as home from './screens/home.js';
import * as layoutEditor from './screens/layout-editor/layout-editor.js';
import * as layoutView from './screens/layout-view.js';
import * as moduleView from './screens/module-view.js';
import * as myLayouts from './screens/my-layouts.js';
import * as myModules from './screens/my-modules.js';
import * as notFound from './screens/not-found.js';
import * as profile from './screens/profile.js';
import * as signIn from './screens/sign-in.js';
import * as signUp from './screens/sign-up.js';
import { icon, logo } from './ui/icons.js';
import { menuButton } from './ui/menu.js';
import { showToast } from './ui/toast.js';

// Before anything is drawn: the language chosen on this device, or the
// browser's. A signed-in member's account language replaces it below.
setLanguage(initialLanguage());

addRoute('/', home);
addRoute('/gallery', gallery);
addRoute('/gallery/layouts', gallery);
addRoute('/modules', myModules);
addRoute('/modules/:id/edit', editor);
addRoute('/layouts', myLayouts);
addRoute('/layouts/:id/edit', layoutEditor);
addRoute('/l/:id', layoutView);
addRoute('/sign-in', signIn);
addRoute('/sign-up', signUp);
addRoute('/account', account);
addRoute('/admin', admin);
addRoute('/admin/:tab', admin);
addRoute('/u/:id', profile);
addRoute('/m/:id', moduleView);
setNotFound(notFound);

const nav = document.getElementById('nav');
let panelOpen = false;

const initials = (name) => name.split(/\s+/).filter(Boolean).slice(0, 2).map((w) => [...w][0].toUpperCase()).join('');

async function doSignOut() {
  if (!canLeave()) return; // unsaved editor changes (US-1.5)
  await signOut();
  navigate('/', { replace: true, force: true });
}

// Choosing a language (rule 84): kept on this device and, when signed in, on
// the account. The page is drawn again in the new language; a screen with
// unsaved work (the editor) is asked first, as when leaving it.
async function chooseLanguage(code) {
  if (code === language() || !canLeave()) return;
  setLanguage(code, { remember: true });
  if (!session.user) return;
  try {
    const data = await api('PATCH', '/api/me', { language: code });
    session.set(data.user);
  } catch {
    showToast(t('nav.languageNotSaved'));
  }
}

// When the session changes (start-up, sign-in), the account's language wins.
// An account from before languages has none yet: it gets the one in use.
session.subscribe((user) => {
  if (user?.language) setLanguage(user.language, { remember: true });
  else if (user) api('PATCH', '/api/me', { language: language() }).then((data) => session.set(data.user), () => {});
});

function translateFrame() {
  document.getElementById('test-banner').textContent = t('banner.test');
  document.getElementById('nav').setAttribute('aria-label', t('nav.main'));
}

subscribeLanguage(() => {
  translateFrame();
  renderNav();
  refresh();
});

function languageMenu() {
  const current = LANGUAGES.find((l) => l.code === language());
  return h('div', { class: 'lang-wide' }, menuButton({
    label: t('nav.languageMenu', { language: current.name }),
    buttonClass: 'lang-button',
    content: [icon('globe', 18), current.code.toUpperCase()],
    items: () => LANGUAGES.map((l) => ({
      label: l.name, lang: l.code, checked: l.code === language(), onSelect: () => chooseLanguage(l.code),
    })),
  }).el);
}

// On phones, the ☰ panel ends with the three languages side by side.
function languageRow() {
  return h('div', { class: 'nav-langs', role: 'group', 'aria-label': t('nav.language') },
    LANGUAGES.map((l) => h('button', {
      type: 'button', lang: l.code, 'aria-pressed': l.code === language() ? 'true' : 'false',
      onclick: () => chooseLanguage(l.code),
    }, l.name)));
}

// Top bar (ui/02): Layouts and Modules (the public lists), the language and
// the account menu; on phones everything is in the ☰ panel.
function renderNav() {
  const user = session.user;
  const path = location.pathname;
  const current = (href) => (path === href ? 'page' : null);
  const links = [['/gallery/layouts', t('nav.layouts')], ['/gallery', t('nav.modules')]];
  const isAdmin = user?.roles.includes('admin');

  const menuToggle = h('button', {
    type: 'button', class: 'icon-btn nav-menu-button', 'aria-expanded': panelOpen ? 'true' : 'false',
    'aria-label': panelOpen ? t('nav.closeMenu') : t('nav.openMenu'), 'aria-controls': 'nav-panel',
  }, icon(panelOpen ? 'close' : 'menu', 22));
  menuToggle.addEventListener('click', () => {
    panelOpen = !panelOpen;
    renderNav();
  });

  const panel = h('div', { class: 'nav-panel', id: 'nav-panel', hidden: !panelOpen },
    links.map(([href, label]) => h('a', { href, 'aria-current': current(href) }, label)),
    user
      ? [
          h('a', { href: `/u/${encodeURIComponent(user.id)}`, 'aria-current': current(`/u/${user.id}`) }, t('nav.myProfile')),
          h('a', { href: '/account', 'aria-current': current('/account') }, t('nav.account')),
          isAdmin ? h('a', { href: '/admin/members', 'aria-current': path.startsWith('/admin') ? 'page' : null }, t('nav.admin')) : null,
          h('hr', { 'aria-hidden': 'true' }),
          h('button', { type: 'button', onclick: doSignOut }, t('common.signOut')),
        ]
      : [siteSettings.signUpOpen ? h('a', { href: '/sign-up' }, t('common.signUp')) : null],
    h('hr', { 'aria-hidden': 'true' }),
    languageRow(),
  );
  panel.addEventListener('click', (e) => {
    if (e.target.closest('a, button')) {
      panelOpen = false;
      panel.hidden = true;
    }
  });

  const auth = user
    ? menuButton({
        label: t('nav.accountMenu', { name: user.displayName }),
        buttonClass: 'account-button',
        content: [h('span', { class: 'avatar', 'aria-hidden': 'true' }, initials(user.displayName)), user.displayName, icon('chevron-down', 16)],
        items: [
          { label: t('nav.myProfile'), href: `/u/${encodeURIComponent(user.id)}` },
          { label: t('nav.account'), href: '/account' },
          ...(isAdmin ? [{ label: t('nav.admin'), href: '/admin/members' }] : []),
          'separator',
          { label: t('common.signOut'), onSelect: doSignOut },
        ],
      }).el
    : h('div', { class: 'nav-auth' },
        h('a', { href: `/sign-in${path === '/' || path.startsWith('/sign') ? '' : `?next=${encodeURIComponent(path)}`}`, class: 'btn btn-secondary' }, t('common.signIn')),
        siteSettings.signUpOpen ? h('a', { href: '/sign-up', class: 'btn wide-only' }, t('common.signUp')) : null,
      );

  nav.replaceChildren(
    h('a', { href: '/', class: 'brand' }, logo(), h('span', {}, 'Brick Layout Manager')),
    h('div', { class: 'nav-links' }, links.map(([href, label]) => h('a', { href, class: 'nav-link', 'aria-current': current(href) }, label))),
    h('span', { class: 'nav-spacer' }),
    languageMenu(),
    auth,
    menuToggle,
    panel,
  );
}

session.subscribe(renderNav);
subscribeSettings(renderNav); // e.g. sign-up closed while the page is open
translateFrame();
document.addEventListener('routechange', () => {
  panelOpen = false;
  renderNav();
});

api('GET', '/api/health')
  .then((health) => {
    document.getElementById('test-banner').hidden = !health.testMode;
  })
  .catch(() => {});

// Both at once. If settings fail, the defaults stay (sign-up offered; the
// server decides); if the session fails, the app still works for visitors.
const [, sessionResult] = await Promise.allSettled([loadSettings(), loadSession()]);
if (sessionResult.status === 'rejected') session.set(null);
renderNav();
startRouter(document.getElementById('app'));
