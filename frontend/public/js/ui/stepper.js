// A number field with – / + buttons for one-step changes and a field for
// typing (ui/01). onChange(n) runs after a button tap, or when a typed value
// is confirmed (Enter or leaving the field).

import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';

export function stepper({ id, label, value, min, max, onChange }) {
  const dec = h('button', { type: 'button', id: `${id}-dec`, 'aria-label': t('stepper.decrease', { label }) }, '−');
  const inc = h('button', { type: 'button', id: `${id}-inc`, 'aria-label': t('stepper.increase', { label }) }, '+');
  const input = h('input', {
    id, type: 'text', inputmode: 'numeric', pattern: '[0-9]*', autocomplete: 'off', value: String(value),
  });
  let current = { value, min, max };

  function set(next) {
    current = { ...current, ...next };
    if (document.activeElement !== input) input.value = String(current.value);
    dec.disabled = current.value <= current.min;
    inc.disabled = current.value >= current.max;
  }

  function commit() {
    const n = parseInt(input.value, 10);
    if (Number.isNaN(n)) {
      input.value = String(current.value);
      return;
    }
    const v = Math.max(current.min, Math.min(current.max, n));
    input.value = String(v);
    if (v !== current.value) onChange(v);
  }

  dec.addEventListener('click', () => onChange(Math.max(current.min, current.value - 1)));
  inc.addEventListener('click', () => onChange(Math.min(current.max, current.value + 1)));
  input.addEventListener('change', commit);
  input.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') {
      e.preventDefault();
      commit();
    }
  });
  set({});

  const el = h('div', { class: 'stepper-cell' },
    h('label', { for: id, class: 'stepper-label' }, label),
    h('div', { class: 'stepper' }, dec, input, inc),
  );
  return { el, input, set };
}
