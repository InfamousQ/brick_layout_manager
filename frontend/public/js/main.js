// Boot: health check (test banner), load the session, start the router.

import { api } from './core/api.js';
import { h } from './core/dom.js';
import { addRoute, canLeave, navigate, setNotFound, startRouter } from './core/router.js';
import { loadSession, session, signOut } from './core/session.js';
import { loadSettings, siteSettings, subscribeSettings } from './core/settings.js';
import * as account from './screens/account.js';
import * as admin from './screens/admin.js';
import * as editor from './screens/editor/editor.js';
import * as gallery from './screens/gallery.js';
import * as home from './screens/home.js';
import * as moduleView from './screens/module-view.js';
import * as myModules from './screens/my-modules.js';
import * as notFound from './screens/not-found.js';
import * as profile from './screens/profile.js';
import * as signIn from './screens/sign-in.js';
import * as signUp from './screens/sign-up.js';
import { icon, logo } from './ui/icons.js';
import { menuButton } from './ui/menu.js';

addRoute('/', home);
addRoute('/gallery', gallery);
addRoute('/modules', myModules);
addRoute('/modules/:id/edit', editor);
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

// Top bar (ui/02): Modules (the gallery) and My modules, with the account
// menu; on phones everything is in the ☰ panel.
function renderNav() {
  const user = session.user;
  const path = location.pathname;
  const current = (href) => (href === '/modules' ? path === '/modules' : path === href) ? 'page' : null;
  const links = [['/gallery', 'Modules'], ...(user ? [['/modules', 'My modules']] : [])];
  const isAdmin = user?.roles.includes('admin');

  const menuToggle = h('button', {
    type: 'button', class: 'icon-btn nav-menu-button', 'aria-expanded': panelOpen ? 'true' : 'false',
    'aria-label': panelOpen ? 'Close menu' : 'Open menu', 'aria-controls': 'nav-panel',
  }, icon(panelOpen ? 'close' : 'menu', 22));
  menuToggle.addEventListener('click', () => {
    panelOpen = !panelOpen;
    renderNav();
  });

  const panel = h('div', { class: 'nav-panel', id: 'nav-panel', hidden: !panelOpen },
    links.map(([href, label]) => h('a', { href, 'aria-current': current(href) }, label)),
    user
      ? [
          h('a', { href: `/u/${encodeURIComponent(user.id)}`, 'aria-current': current(`/u/${user.id}`) }, 'My profile'),
          h('a', { href: '/account', 'aria-current': current('/account') }, 'Account'),
          isAdmin ? h('a', { href: '/admin/members', 'aria-current': path.startsWith('/admin') ? 'page' : null }, 'Admin') : null,
          h('hr', { 'aria-hidden': 'true' }),
          h('button', { type: 'button', onclick: doSignOut }, 'Sign out'),
        ]
      : [siteSettings.signUpOpen ? h('a', { href: '/sign-up' }, 'Sign up') : null],
  );
  panel.addEventListener('click', (e) => {
    if (e.target.closest('a, button')) {
      panelOpen = false;
      panel.hidden = true;
    }
  });

  const auth = user
    ? menuButton({
        label: `Account menu for ${user.displayName}`,
        buttonClass: 'account-button',
        content: [h('span', { class: 'avatar', 'aria-hidden': 'true' }, initials(user.displayName)), user.displayName, icon('chevron-down', 16)],
        items: [
          { label: 'My profile', href: `/u/${encodeURIComponent(user.id)}` },
          { label: 'Account', href: '/account' },
          ...(isAdmin ? [{ label: 'Admin', href: '/admin/members' }] : []),
          'separator',
          { label: 'Sign out', onSelect: doSignOut },
        ],
      }).el
    : h('div', { class: 'nav-auth' },
        h('a', { href: `/sign-in${path === '/' || path.startsWith('/sign') ? '' : `?next=${encodeURIComponent(path)}`}`, class: 'btn btn-secondary' }, 'Sign in'),
        siteSettings.signUpOpen ? h('a', { href: '/sign-up', class: 'btn wide-only' }, 'Sign up') : null,
      );

  nav.replaceChildren(
    h('a', { href: '/', class: 'brand' }, logo(), h('span', {}, 'Brick Layout Manager')),
    h('div', { class: 'nav-links' }, links.map(([href, label]) => h('a', { href, class: 'nav-link', 'aria-current': current(href) }, label))),
    h('span', { class: 'nav-spacer' }),
    auth,
    menuToggle,
    panel,
  );
}

session.subscribe(renderNav);
subscribeSettings(renderNav); // e.g. sign-up closed while the page is open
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
