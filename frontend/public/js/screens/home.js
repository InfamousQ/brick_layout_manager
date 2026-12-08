// Front page (ui/02; Claude Design "LEGO Layout Manager – Front page", phase 1
// parts). Visitors get the introduction, members a welcome with New module;
// both see the recently changed public modules. Events and displays come in
// a later phase.

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { session } from '../core/session.js';
import { siteSettings } from '../core/settings.js';
import { icon } from '../ui/icons.js';
import { recentRow } from '../ui/module-card.js';
import { openNewModuleDialog } from '../ui/new-module-dialog.js';
import { moduleCanvas } from '../render/module-canvas.js';

const RECENT_COUNT = 6;

// The picture in the introduction: a park with a fountain, drawn like any
// module. It is decoration (hidden from screen readers), so its name isn't
// translated.
const HERO_MODULE = {
  name: 'Park with fountain', width: 32, height: 32,
  plates: [
    [1, 1, 32, 32, 'bright-green'], [1, 15, 32, 3, 'brick-yellow'], [15, 1, 3, 32, 'brick-yellow'],
    [12, 12, 9, 9, 'medium-stone-grey'], [14, 14, 5, 5, 'medium-azur'], [3, 3, 6, 6, 'earth-green'],
    [24, 24, 6, 6, 'earth-green'], [24, 4, 6, 5, 'light-purple'], [4, 24, 6, 5, 'bright-yellow'],
  ].map(([x, y, width, height, colour]) => ({ x, y, width, height, colour })),
};

function intro() {
  return h('section', { class: 'hero', 'aria-labelledby': 'intro-title' },
    h('div', { class: 'hero-text' },
      h('h1', { id: 'intro-title' }, t('home.introTitle')),
      h('p', {}, siteSettings.signUpOpen ? t('home.introOpen') : t('home.introClosed')),
      h('div', { class: 'actions' },
        siteSettings.signUpOpen ? h('a', { href: '/sign-up', class: 'btn btn-lg' }, t('common.createAccount')) : null,
        h('a', { href: '/gallery', class: 'btn btn-lg btn-secondary' }, t('common.browseModules')),
      ),
    ),
    h('div', { class: 'hero-art', 'aria-hidden': 'true' }, moduleCanvas(HERO_MODULE)),
  );
}

function welcome(user) {
  const summary = h('p', {}, ' ');
  const newBtn = h('button', { type: 'button', class: 'btn btn-lg' }, icon('plus', 20), t('common.newModule'));
  newBtn.addEventListener('click', openNewModuleDialog);
  api('GET', '/api/modules')
    .then(({ modules }) => {
      const pub = modules.filter((m) => m.visibility === 'public').length;
      summary.replaceChildren(
        modules.length ? `${t('home.summary', { count: modules.length, public: pub })} ` : t('home.noModules'),
        modules.length ? h('a', { href: '/modules' }, t('home.openMyModules')) : '',
      );
    })
    .catch(() => summary.replaceChildren(h('a', { href: '/modules' }, t('home.openMyModules'))));
  return h('section', { class: 'welcome', 'aria-labelledby': 'welcome-title' },
    h('div', {},
      h('h1', { id: 'welcome-title' }, t('home.welcome', { name: user.displayName })),
      summary,
    ),
    newBtn,
  );
}

export function mount(root) {
  let alive = true;
  const user = session.user;
  const list = h('ul', { class: 'rows' });
  const status = h('p', { class: 'muted', role: 'status' }, t('common.loading'));

  root.append(
    h('div', { class: 'home' },
      user ? welcome(user) : intro(),
      h('section', { 'aria-labelledby': 'recent-title' },
        h('div', { class: 'section-head' },
          h('h2', { id: 'recent-title' }, t('home.recent')),
          h('a', { href: '/gallery' }, t('home.browseAll')),
        ),
        list,
        status,
      ),
    ),
  );

  api('GET', '/api/gallery')
    .then(({ modules }) => {
      if (!alive) return;
      list.replaceChildren(...modules.slice(0, RECENT_COUNT).map(recentRow));
      status.textContent = modules.length ? '' : t('common.noPublicModules');
      status.hidden = modules.length > 0;
    })
    .catch((err) => {
      if (alive) status.textContent = err.message;
    });

  return () => {
    alive = false;
  };
}
