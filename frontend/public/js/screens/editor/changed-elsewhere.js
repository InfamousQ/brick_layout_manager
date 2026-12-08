// The changed-elsewhere message (ui/02, US-3.13, rule 59): a save was
// refused because the module changed in another window or on another
// device. The only way on is Reload; the refused change is lost. The layout
// editor uses it too, with its own text (rule 92).

import { h } from '../../core/dom.js';
import { t } from '../../core/i18n.js';
import { dialogId, openDialog } from '../../ui/dialog.js';

export function showChangedElsewhere(onReload, { text = t('changed.text') } = {}) {
  const titleId = dialogId('changed-title');
  const textId = dialogId('changed-text');
  const reload = h('button', { type: 'button', class: 'btn btn-lg btn-block' }, t('changed.reload'));
  const d = openDialog(
    h('div', { class: 'modal-body' },
      h('h2', { id: titleId }, t('changed.title')),
      h('p', { id: textId }, text),
      reload,
    ),
    { labelledBy: titleId, describedBy: textId, role: 'alertdialog', dismissable: false },
  );
  reload.addEventListener('click', async () => {
    reload.disabled = true;
    try {
      await onReload();
      d.close('reloaded');
    } catch {
      reload.disabled = false;
    }
  });
  reload.focus();
}
