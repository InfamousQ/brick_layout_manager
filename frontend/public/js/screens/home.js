// Front page (ui/02; Claude Design "LEGO Layout Manager – Front page", phase 1
// parts). Visitors get the introduction, members a welcome; both see the
// recently changed public layouts first (rule 93), then the modules, each
// heading with Browse all and, for members, New layout / New module. Events
// and displays come in a later phase.

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { session } from '../core/session.js';
import { siteSettings } from '../core/settings.js';
import { icon } from '../ui/icons.js';
import { recentLayoutRow } from '../ui/layout-card.js';
import { recentRow } from '../ui/module-card.js';
import { openNewLayoutDialog } from '../ui/new-layout-dialog.js';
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
  );
}

// A section heading with Browse all and, for members, a New … button.
function sectionHead(id, title, browseHref, newLabel, onNew) {
  let newBtn = null;
  if (newLabel) {
    newBtn = h('button', { type: 'button', class: 'btn' }, icon('plus', 18), newLabel);
    newBtn.addEventListener('click', onNew);
  }
  return h('div', { class: 'section-head' },
    h('h2', { id }, title),
    h('div', { class: 'section-actions' }, h('a', { href: browseHref }, t('home.browseAll')), newBtn),
  );
}

export function mount(root) {
  let alive = true;
  const user = session.user;
  const layoutList = h('ul', { class: 'rows' });
  const layoutStatus = h('p', { class: 'muted', role: 'status' }, t('common.loading'));
  const list = h('ul', { class: 'rows' });
  const status = h('p', { class: 'muted', role: 'status' }, t('common.loading'));

  root.append(
    h('div', { class: 'home' },
      user ? welcome(user) : intro(),
      h('section', { 'aria-labelledby': 'recent-layouts-title' },
        sectionHead('recent-layouts-title', t('home.recentLayouts'), '/gallery/layouts', user && t('layouts.new'), openNewLayoutDialog),
        layoutList,
        layoutStatus,
      ),
      h('section', { 'aria-labelledby': 'recent-title' },
        sectionHead('recent-title', t('home.recent'), '/gallery', user && t('common.newModule'), openNewModuleDialog),
        list,
        status,
      ),
    ),
  );

  api('GET', '/api/gallery/layouts')
    .then(({ layouts, library }) => {
      if (!alive) return;
      layoutList.replaceChildren(...layouts.slice(0, RECENT_COUNT).map((l) => recentLayoutRow(l, library)));
      layoutStatus.textContent = layouts.length ? '' : t('common.none');
      layoutStatus.hidden = layouts.length > 0;
    })
    .catch((err) => {
      if (alive) layoutStatus.textContent = err.message;
    });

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
