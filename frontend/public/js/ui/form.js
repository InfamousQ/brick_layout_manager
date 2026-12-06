// Form fields with error messages next to them (ui/02).

import { h } from '../core/dom.js';

let nextId = 0;

// field('Email', { name: 'email', type: 'email', ... }) → { el, input, setError }
export function field(label, attrs, { multiline = false, hint } = {}) {
  const id = `f${++nextId}`;
  const errorId = `${id}-error`;
  const input = h(multiline ? 'textarea' : 'input', { id, ...attrs });
  const error = h('p', { class: 'field-error', id: errorId, hidden: true });
  const el = h('div', { class: 'field' },
    h('label', { for: id }, label),
    hint ? h('p', { class: 'field-hint' }, hint) : null,
    input,
    error,
  );
  function setError(message) {
    error.textContent = message ?? '';
    error.hidden = !message;
    if (message) {
      input.setAttribute('aria-invalid', 'true');
      input.setAttribute('aria-describedby', errorId);
    } else {
      input.removeAttribute('aria-invalid');
      input.removeAttribute('aria-describedby');
    }
  }
  return { el, input, setError };
}

export function clearErrors(fields, formError) {
  for (const f of Object.values(fields)) f.setError(null);
  formError.textContent = '';
  formError.hidden = true;
}

// Shows an ApiError: field messages next to the fields, the rest in formError.
export function showErrors(err, fields, formError) {
  for (const f of Object.values(fields)) f.setError(null);
  let placed = false;
  for (const [name, message] of Object.entries(err.fields ?? {})) {
    if (fields[name]) {
      fields[name].setError(message);
      placed = true;
    }
  }
  formError.textContent = placed && err.kind === 'invalid_input' ? '' : err.message;
  formError.hidden = !formError.textContent;
  const firstInvalid = Object.values(fields).find((f) => f.input.getAttribute('aria-invalid') === 'true');
  firstInvalid?.input.focus();
}
