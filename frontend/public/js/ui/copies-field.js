// "Copies you have" in the module and layout details sheets (rule 94): a
// stepper from 0 to 99, saved on its own a moment after the last change –
// not with the autosave, because it isn't an edit ("last changed" stays).

import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { dialogId } from './dialog.js';
import { stepper } from './stepper.js';

export const COPIES_MAX = 99;
const SAVE_DELAY = 400;

// kind: 'module' | 'layout'; save(n) → Promise (rejects with the API error).
export function copiesField({ kind, value, save }) {
  let timer = null;
  let current = value;
  const error = h('p', { class: 'field-error', role: 'alert', hidden: true });
  const st = stepper({
    id: dialogId('copies'), label: t('copies.label'), value, min: 0, max: COPIES_MAX,
    onChange: (n) => {
      current = n;
      st.set({ value: n });
      clearTimeout(timer);
      timer = setTimeout(async () => {
        error.hidden = true;
        try {
          await save(current);
        } catch (err) {
          error.textContent = err.fields?.copies ?? err.message;
          error.hidden = false;
        }
      }, SAVE_DELAY);
    },
  });
  return h('div', { class: 'field' },
    h('div', { class: 'stepper-grid' }, st.el),
    h('span', { class: 'field-hint' }, t(kind === 'module' ? 'copies.hintModule' : 'copies.hintLayout')),
    error,
  );
}

// "× 4" or "Not built" for the owner's lists; '' when the count isn't known.
export function copiesText(thing) {
  if (thing?.copies == null) return '';
  return thing.copies === 0 ? t('copies.notBuilt') : t('copies.count', { count: thing.copies });
}
