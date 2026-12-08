// ⋯ menus and the account menu (ui/01). The button toggles a list of
// menu items; Esc, a tap elsewhere or choosing an item closes it. Arrow keys
// move between items.

import { h } from '../core/dom.js';
import { icon } from './icons.js';

// items: [{ label, icon, onSelect, danger, disabled, hint, href, checked, lang }]
// or 'separator'. An item with checked (true or false) is one of a set of
// choices, such as the languages: it shows a tick when chosen.
export function menuButton({ label, content, buttonClass = 'icon-btn', items, up = false }) {
  const button = h('button', {
    type: 'button', class: buttonClass, 'aria-label': label, 'aria-haspopup': 'menu', 'aria-expanded': 'false',
  }, content);
  const anchor = h('div', { class: 'menu-anchor' }, button);
  let menu = null;

  function close({ focus = false } = {}) {
    if (!menu) return;
    menu.remove();
    menu = null;
    button.setAttribute('aria-expanded', 'false');
    document.removeEventListener('pointerdown', onOutside, true);
    if (focus) button.focus();
  }

  function onOutside(e) {
    if (!anchor.contains(e.target)) close();
  }

  function open() {
    const list = typeof items === 'function' ? items() : items;
    menu = h('div', { class: `menu${up ? ' up' : ''}`, role: 'menu', 'aria-label': label });
    for (const item of list) {
      if (item === 'separator') {
        menu.append(h('hr', { 'aria-hidden': 'true' }));
        continue;
      }
      const choice = typeof item.checked === 'boolean';
      const props = {
        role: choice ? 'menuitemradio' : 'menuitem',
        class: item.danger ? 'danger' : null,
        'aria-disabled': item.disabled ? 'true' : null,
        'aria-checked': choice ? String(item.checked) : null,
        lang: item.lang,
        tabindex: '-1',
      };
      const mark = choice ? h('span', { class: 'menu-check' }, item.checked ? icon('check') : null) : null;
      const children = [mark, item.icon ? icon(item.icon) : null, item.label];
      const el = item.href ? h('a', { ...props, href: item.href }, children) : h('button', { ...props, type: 'button' }, children);
      el.addEventListener('click', (e) => {
        if (item.disabled) {
          e.preventDefault();
          return;
        }
        close();
        item.onSelect?.(e);
      });
      menu.append(el);
      if (item.hint) menu.append(h('p', { class: 'menu-hint' }, item.hint));
    }
    menu.addEventListener('keydown', onKey);
    anchor.append(menu);
    button.setAttribute('aria-expanded', 'true');
    document.addEventListener('pointerdown', onOutside, true);
    (menu.querySelector('[aria-checked="true"]') ?? menu.querySelector('[role^="menuitem"]'))?.focus();
  }

  function onKey(e) {
    const entries = [...menu.querySelectorAll('[role^="menuitem"]')];
    const i = entries.indexOf(document.activeElement);
    if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      close({ focus: true });
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      const step = e.key === 'ArrowDown' ? 1 : -1;
      entries[(i + step + entries.length) % entries.length]?.focus();
    } else if (e.key === 'Tab') {
      close();
    }
  }

  button.addEventListener('click', () => (menu ? close() : open()));
  return { el: anchor, close };
}
