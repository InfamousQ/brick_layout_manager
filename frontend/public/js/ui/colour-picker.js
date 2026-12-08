// Colour picker (ui/02): a row of recently used colours plus "All colours",
// which opens every colour grouped by family, with names. Recent colours are
// kept on this device only (US-3.2): the last 8 used.

import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { COLOURS, colourOf, FAMILIES } from '../model/colours.js';
import { dialogId, openDialog } from './dialog.js';
import { icon } from './icons.js';

const STORAGE_KEY = 'blm.recentColours';
const RECENT_MAX = 8;
// Until something has been used on this device: common baseplate colours.
const STARTER = ['white', 'medium-stone-grey', 'dark-stone-grey', 'black', 'brick-yellow', 'reddish-brown', 'dark-green', 'bright-blue'];

export function recentColours() {
  try {
    const list = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? '[]').filter((k) => colourOf(k));
    return list.length ? list.slice(0, RECENT_MAX) : STARTER;
  } catch {
    return STARTER;
  }
}

export function rememberColour(key) {
  const list = [key, ...recentColours().filter((k) => k !== key)].slice(0, RECENT_MAX);
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(list));
  } catch {
    // Private mode or full storage: recent colours just aren't remembered.
  }
}

// The official LEGO name, with the BrickLink name when it differs (ui/01).
// Colour names stay in English in every language (rule 84).
export function colourLabel(key) {
  const c = colourOf(key);
  if (!c) return key;
  return c.bricklink !== c.name ? t('colours.withBricklink', { name: c.name, bricklink: c.bricklink }) : c.name;
}

function swatch(key, selected, onPick, id) {
  const c = colourOf(key);
  const b = h('button', {
    type: 'button', class: 'swatch', id, 'aria-label': colourLabel(key), 'aria-pressed': selected ? 'true' : 'false', title: c.name,
  });
  b.style.background = c.hex; // set from JS: the CSP allows it, inline style attributes it doesn't
  b.addEventListener('click', () => onPick(key));
  return b;
}

// title: e.g. "Colour" or "Colour for new plates". idPrefix keeps focus
// on the same swatch when the editor rebuilds the picker.
export function colourPicker({ title, value, onPick, idPrefix }) {
  const c = colourOf(value);
  const recent = recentColours();
  const keys = recent.includes(value) ? recent : [value, ...recent.slice(0, RECENT_MAX - 1)];
  const pick = (key) => {
    rememberColour(key);
    onPick(key);
  };
  const all = h('button', { type: 'button', class: 'swatch-all', id: `${idPrefix}-all` }, icon('swatches'), t('colours.all'));
  all.addEventListener('click', async () => {
    const key = await chooseColour(value);
    if (key) pick(key);
  });
  return h('div', { class: 'colour-picker' },
    h('p', { class: 'colour-name' }, `${title} · `, h('span', {}, c?.name ?? value)),
    c && c.bricklink !== c.name ? h('p', { class: 'colour-bl' }, t('colours.bricklink', { name: c.bricklink })) : null,
    h('div', { class: 'swatch-row' },
      keys.map((k) => swatch(k, k === value, pick, `${idPrefix}-${k}`)),
      all,
    ),
  );
}

// All 42 colours grouped by family (ui/02). Resolves with the chosen key, or
// null when closed without choosing.
export function chooseColour(current) {
  const titleId = dialogId('colours-title');
  const closeBtn = h('button', { type: 'button', class: 'btn btn-secondary' }, t('common.close'));
  const families = FAMILIES.map((family) => h('section', { class: 'colour-family' },
    h('h3', {}, t(`colours.family.${family}`)),
    h('div', { class: 'colour-grid' },
      COLOURS.filter((c) => c.family === family).map((c) => {
        const chip = h('span', { class: 'chip', 'aria-hidden': 'true' });
        chip.style.background = c.hex;
        const b = h('button', { type: 'button', class: 'colour-option', 'aria-pressed': c.key === current ? 'true' : 'false', 'data-key': c.key },
          chip,
          h('span', { class: 'name' }, c.name),
          c.bricklink !== c.name ? h('span', { class: 'bl' }, t('colours.bricklink', { name: c.bricklink })) : null,
        );
        return b;
      }),
    ),
  ));
  const d = openDialog(
    h('div', { class: 'sheet-body' },
      h('div', { class: 'sheet-grip', 'aria-hidden': 'true' }),
      h('div', { class: 'sheet-head' }, h('h2', { id: titleId }, t('colours.all')), closeBtn),
      families,
    ),
    { className: 'sheet', labelledBy: titleId },
  );
  closeBtn.addEventListener('click', () => d.close('cancel'));
  d.el.addEventListener('click', (e) => {
    const b = e.target.closest('.colour-option');
    if (b) d.close(b.dataset.key);
  });
  (d.el.querySelector('.colour-option[aria-pressed="true"]') ?? closeBtn).focus();
  return d.closed.then((reason) => (reason === 'cancel' ? null : reason));
}
