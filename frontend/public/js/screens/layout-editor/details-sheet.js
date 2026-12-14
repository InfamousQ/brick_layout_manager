// Layout details sheet (ui/02, US-7.7), opened by tapping the layout's name:
// name, visibility, description, size, copies (rule 94), the Comments switch
// (rule 96), Notes from layouts (rule 99), number of items, Copy link and
// Delete layout. Name and description are saved like any other edit. The
// size is a draft until Done, and can't be smaller than the items need
// (rule 88), so nothing is trimmed.

import { h } from '../../core/dom.js';
import { formatNumber, t } from '../../core/i18n.js';
import { contentSize, LAYOUT_SIZE_MAX } from '../../model/layout.js';
import { dialogId, openDialog } from '../../ui/dialog.js';
import { icon } from '../../ui/icons.js';
import { commentsSwitch } from '../../ui/comment-thread.js';
import { copiesField } from '../../ui/copies-field.js';
import { notesFromLayouts } from '../../ui/layout-notes.js';
import { stepper } from '../../ui/stepper.js';

const DESCRIPTION_MAX = 2000;

// ctx: getState(), setDetails(changes), resize(w, h), setVisibility(v) → Promise,
// setCopies(n) → Promise, setCommentsOn(on) → Promise, copyLink(), deleteLayout() → Promise<bool>
export function openLayoutDetails(ctx) {
  const s = ctx.getState();
  const l = s.layout;
  const titleId = dialogId('ldetails-title');
  const draft = { width: l.width, height: l.height };
  const need = contentSize(l, s.library);

  const nameId = dialogId('layout-name');
  const name = h('input', { id: nameId, class: 'input', type: 'text', value: l.name, maxlength: 100, placeholder: t('common.untitledLayout') });
  name.addEventListener('change', () => ctx.setDetails({ name: name.value.trim().replace(/\s+/g, ' ') || t('common.untitledLayout') }));

  // Visibility (rule 90)
  const switchBtn = h('button', { type: 'button', role: 'switch', class: 'switch', 'aria-labelledby': `${titleId}-vis` });
  const visText = h('span', { class: 'field-hint' });
  const visError = h('p', { class: 'field-error', role: 'alert', hidden: true });
  function showVisibility() {
    const isPublic = ctx.getState().visibility === 'public';
    switchBtn.setAttribute('aria-checked', isPublic ? 'true' : 'false');
    switchBtn.disabled = false;
    visText.textContent = t(isPublic ? 'layouts.publicText' : 'layouts.hiddenText');
  }
  switchBtn.addEventListener('click', async () => {
    visError.hidden = true;
    switchBtn.disabled = true;
    try {
      await ctx.setVisibility(ctx.getState().visibility === 'public' ? 'hidden' : 'public');
    } catch (err) {
      visError.textContent = err.fields?.visibility ?? err.message;
      visError.hidden = false;
    }
    showVisibility();
  });
  showVisibility();

  // Description (plain text, rule 53)
  const descId = dialogId('layout-desc');
  const desc = h('textarea', { id: descId, rows: 4, value: l.description ?? '', placeholder: t('layouts.descriptionPlaceholder') });
  const counter = h('p', { class: 'counter', 'aria-live': 'polite' });
  const updateCounter = () => {
    const n = desc.value.length;
    counter.hidden = n < DESCRIPTION_MAX - 200;
    counter.textContent = `${formatNumber(n)} / ${formatNumber(DESCRIPTION_MAX)}`;
    counter.classList.toggle('over', n > DESCRIPTION_MAX);
  };
  desc.addEventListener('input', updateCounter);
  desc.addEventListener('change', () => {
    if (desc.value.length <= DESCRIPTION_MAX) ctx.setDetails({ description: desc.value });
  });
  updateCounter();

  // Size (rule 88): not smaller than the items need.
  const sizeSteppers = ['width', 'height'].map((key) => {
    const st = stepper({
      id: dialogId(`layout-${key}`), label: key === 'width' ? t('common.width') : t('common.height'),
      value: draft[key], min: l.items.length ? need[key] : 1, max: LAYOUT_SIZE_MAX,
      onChange: (v) => {
        draft[key] = v;
        st.set({ value: v });
      },
    });
    return st;
  });

  const done = h('button', { type: 'button', class: 'btn' }, t('common.done'));
  const copy = h('button', { type: 'button', class: 'btn btn-secondary' }, icon('link'), t('common.copyLink'));
  const del = h('button', { type: 'button', class: 'btn btn-danger-soft btn-lg btn-block' }, icon('trash'), t('layouts.deleteLayout'));

  const d = openDialog(
    h('div', { class: 'sheet-body' },
      h('div', { class: 'sheet-grip', 'aria-hidden': 'true' }),
      h('div', { class: 'sheet-head' }, h('h2', { id: titleId }, t('layouts.detailsTitle')), done),
      h('div', { class: 'field' }, h('label', { for: nameId }, t('common.name')), name),
      h('div', { class: 'field' },
        h('div', { class: 'switch-row' },
          h('span', { class: 'switch-text' }, h('span', { class: 'field-label', id: `${titleId}-vis` }, t('details.public')), visText),
          switchBtn,
        ),
        visError,
      ),
      h('div', { class: 'field' },
        h('label', { for: descId }, `${t('details.description')} `, h('span', { class: 'quiet' }, t('details.descriptionNote'))),
        desc, counter,
      ),
      h('div', { class: 'field' },
        h('span', { class: 'field-label' }, t('details.size')),
        h('div', { class: 'stepper-grid' }, sizeSteppers.map((st) => st.el)),
        l.items.length ? h('span', { class: 'field-hint' }, t('layouts.sizeNeed', need)) : null,
      ),
      copiesField({ kind: 'layout', value: s.copies, save: ctx.setCopies }),
      commentsSwitch({ kind: 'layout', on: s.commentsOn, save: ctx.setCommentsOn }),
      h('p', { class: 'muted' }, t('count.items', { count: l.items.length })),
      h('div', { class: 'sheet-section' },
        h('h3', { class: 'field-label' }, t('notes.fromLayouts')),
        h('p', { class: 'field-hint' }, t('notes.fromLayoutsHintLayout')),
        notesFromLayouts({ kind: 'layout', id: l.id }),
      ),
      h('div', { class: 'sheet-section' }, h('div', { class: 'actions' }, copy)),
      h('div', { class: 'sheet-section' }, del),
    ),
    {
      className: 'sheet',
      labelledBy: titleId,
      onCancel: () => {
        if (document.activeElement === name || document.activeElement === desc) document.activeElement.blur();
      },
    },
  );

  done.addEventListener('click', () => {
    document.activeElement?.blur?.();
    const cur = ctx.getState().layout;
    if (draft.width !== cur.width || draft.height !== cur.height) ctx.resize(draft.width, draft.height);
    d.close('done');
  });
  copy.addEventListener('click', () => ctx.copyLink());
  del.addEventListener('click', async () => {
    if (await ctx.deleteLayout()) d.close('deleted');
  });
  return d;
}
