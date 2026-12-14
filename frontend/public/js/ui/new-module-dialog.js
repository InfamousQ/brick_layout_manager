// The New module dialog (ui/02): name, width and height (32 × 32, 1–128).
// The module is created Hidden and opens in the editor (US-2.2).
// newModuleButton is the New module button that opens it, wherever a member
// sees modules listed (ui/02).

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { navigate } from '../core/router.js';
import { dialogId, openDialog } from './dialog.js';
import { icon } from './icons.js';
import { editorHref } from './module-card.js';
import { stepper } from './stepper.js';

// large: the page's main button (btn-lg), otherwise a section's.
export function newModuleButton({ large = false } = {}) {
  const btn = h('button', { type: 'button', class: large ? 'btn btn-lg' : 'btn' }, icon('plus', large ? 20 : 18), t('common.newModule'));
  btn.addEventListener('click', openNewModuleDialog);
  return btn;
}

export function openNewModuleDialog() {
  const titleId = dialogId('new-title');
  const nameId = dialogId('new-name');
  const size = { width: 32, height: 32 };

  const name = h('input', { id: nameId, class: 'input', type: 'text', maxlength: 100, placeholder: t('newModule.placeholder'), autocomplete: 'off' });
  const errors = {
    name: h('p', { class: 'field-error', hidden: true }),
    width: h('p', { class: 'field-error', hidden: true }),
    height: h('p', { class: 'field-error', hidden: true }),
  };
  const formError = h('p', { class: 'form-error', role: 'alert', hidden: true });
  const steppers = ['width', 'height'].map((key) => {
    const s = stepper({
      id: dialogId(`new-${key}`), label: key === 'width' ? t('common.width') : t('common.height'), value: 32, min: 1, max: 128,
      onChange: (v) => {
        size[key] = v;
        s.set({ value: v });
      },
    });
    return s;
  });
  const cancel = h('button', { type: 'button', class: 'btn btn-secondary btn-lg' }, t('common.cancel'));
  const create = h('button', { type: 'submit', class: 'btn btn-lg' }, t('common.create'));

  const form = h('form', { class: 'modal-body', novalidate: true },
    h('h2', { id: titleId }, t('common.newModule')),
    h('div', { class: 'field' }, h('label', { for: nameId }, t('common.name')), name, errors.name),
    h('div', { class: 'field' },
      h('span', { class: 'field-label' }, `${t('newModule.size')} `, h('span', { class: 'quiet' }, t('newModule.sizeLater'))),
      h('div', { class: 'stepper-grid' }, steppers.map((s) => s.el)),
      errors.width, errors.height,
    ),
    formError,
    h('div', { class: 'actions-split' }, cancel, create),
  );
  const d = openDialog(form, { labelledBy: titleId });
  cancel.addEventListener('click', () => d.close('cancel'));
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    for (const el of [...Object.values(errors), formError]) el.hidden = true;
    create.disabled = true;
    try {
      const { module } = await api('POST', '/api/modules', { name: name.value, ...size });
      d.close('created');
      navigate(editorHref(module));
    } catch (err) {
      let placed = false;
      for (const [field, message] of Object.entries(err.fields ?? {})) {
        if (errors[field]) {
          errors[field].textContent = message;
          errors[field].hidden = false;
          placed = true;
        }
      }
      if (!placed) {
        formError.textContent = err.message;
        formError.hidden = false;
      }
    } finally {
      create.disabled = false;
    }
  });
  name.focus();
}
