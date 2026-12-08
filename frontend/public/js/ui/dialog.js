// Dialogs on the native <dialog> element (tech/02): focus trapping and Esc
// come with it. Used for confirm dialogs, sheets and the changed-elsewhere
// message.

import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';

let nextId = 0;
export const dialogId = (name) => `${name}-${++nextId}`;

// Opens a modal dialog around `content`. Esc and a tap on the backdrop cancel
// it unless dismissable is false. Returns { el, close(reason), closed }, where
// closed resolves with the reason ('cancel' for Esc or the backdrop).
export function openDialog(content, { className = 'modal', labelledBy, describedBy, role, dismissable = true, onCancel } = {}) {
  const el = h('dialog', { class: className, 'aria-labelledby': labelledBy, 'aria-describedby': describedBy, role }, content);
  let resolve;
  const closed = new Promise((r) => (resolve = r));

  function close(reason) {
    if (!el.isConnected) return;
    el.close();
    el.remove();
    resolve(reason);
  }
  function cancel() {
    if (!dismissable) return;
    if (onCancel && onCancel() === false) return;
    close('cancel');
  }

  el.addEventListener('cancel', (e) => {
    e.preventDefault(); // close through cancel() so the reason is known
    cancel();
  });
  // The dialog's content fills it, so a click on the element itself is a
  // click on the backdrop.
  el.addEventListener('click', (e) => {
    if (e.target === el) cancel();
  });
  document.body.append(el);
  el.showModal();
  return { el, close, closed };
}

// A confirm dialog (ui/01: destructive actions are red). Resolves true when confirmed.
export function confirmDialog({ title, text, confirmLabel = t('common.delete'), danger = true }) {
  const titleId = dialogId('confirm-title');
  const textId = dialogId('confirm-text');
  const cancelBtn = h('button', { type: 'button', class: 'btn btn-secondary btn-lg' }, t('common.cancel'));
  const okBtn = h('button', { type: 'button', class: `btn btn-lg ${danger ? 'btn-danger' : ''}` }, confirmLabel);
  const d = openDialog(
    h('div', { class: 'modal-body' },
      h('h2', { id: titleId }, title),
      h('p', { id: textId }, text),
      h('div', { class: 'actions-split' }, cancelBtn, okBtn),
    ),
    { labelledBy: titleId, describedBy: textId, role: 'alertdialog' },
  );
  cancelBtn.addEventListener('click', () => d.close('cancel'));
  okBtn.addEventListener('click', () => d.close('ok'));
  cancelBtn.focus();
  return d.closed.then((reason) => reason === 'ok');
}
