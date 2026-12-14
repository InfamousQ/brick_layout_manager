// The New layout dialog (ui/02, US-7.2): name, width and height (192 × 96,
// 1–4,000). The layout is created Hidden and opens in the layout editor.
// newLayoutButton is the New layout button that opens it, wherever a member
// sees layouts listed (ui/02).

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { navigate } from '../core/router.js';
import { LAYOUT_SIZE_MAX, NEW_LAYOUT } from '../model/layout.js';
import { dialogId, openDialog } from './dialog.js';
import { icon } from './icons.js';
import { stepper } from './stepper.js';

export const layoutEditorHref = (l) => `/layouts/${encodeURIComponent(l.id)}/edit`;

// large: the page's main button (btn-lg), otherwise a section's.
export function newLayoutButton({ large = false } = {}) {
  const btn = h('button', { type: 'button', class: large ? 'btn btn-lg' : 'btn' }, icon('plus', large ? 20 : 18), t('layouts.new'));
  btn.addEventListener('click', openNewLayoutDialog);
  return btn;
}

export function openNewLayoutDialog() {
  const titleId = dialogId('newl-title');
  const nameId = dialogId('newl-name');
  const size = { ...NEW_LAYOUT };

  const name = h('input', { id: nameId, class: 'input', type: 'text', maxlength: 100, placeholder: t('layouts.namePlaceholder'), autocomplete: 'off' });
  const errors = {
    name: h('p', { class: 'field-error', hidden: true }),
    width: h('p', { class: 'field-error', hidden: true }),
    height: h('p', { class: 'field-error', hidden: true }),
  };
  const formError = h('p', { class: 'form-error', role: 'alert', hidden: true });
  const steppers = ['width', 'height'].map((key) => {
    const s = stepper({
      id: dialogId(`newl-${key}`), label: key === 'width' ? t('common.width') : t('common.height'),
      value: size[key], min: 1, max: LAYOUT_SIZE_MAX,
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
    h('h2', { id: titleId }, t('layouts.new')),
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
      const { layout } = await api('POST', '/api/layouts', { name: name.value, ...size });
      d.close('created');
      navigate(layoutEditorHref(layout));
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
