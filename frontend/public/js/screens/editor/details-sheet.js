// Module details sheet (ui/02), opened by tapping the module name: name,
// visibility, description, Project URL, size with the resize warning,
// copies, base studs, plate count, the Comments switch (rule 96), Notes from
// layouts (rule 99), history, Copy link and Delete module.
//
// Name, description and Project URL are saved like any other edit. The size
// is a draft until Done; tapping outside (or Esc) cancels the size change.

import { api } from '../../core/api.js';
import { h } from '../../core/dom.js';
import { formatNumber, t, timeAgo } from '../../core/i18n.js';
import { resizeEffect } from '../../model/module.js';
import { dialogId, openDialog } from '../../ui/dialog.js';
import { icon } from '../../ui/icons.js';
import { commentsSwitch } from '../../ui/comment-thread.js';
import { copiesField } from '../../ui/copies-field.js';
import { notesFromLayouts } from '../../ui/layout-notes.js';
import { stepper } from '../../ui/stepper.js';

const DESCRIPTION_MAX = 2000;

// The same check as the API's (rule 54): a full http(s) address.
function validUrl(v) {
  try {
    const u = new URL(v);
    return (u.protocol === 'http:' || u.protocol === 'https:') && u.hostname !== '' && v.length <= 2000;
  } catch {
    return false;
  }
}

const ACTIONS = ['created', 'edited', 'renamed', 'published', 'hidden', 'duplicated', 'deleted', 'comment-deleted'];

// The server stores an entry's details in English (activity log, rule 66);
// the known ones are shown in the member's language, others as stored.
function historyDetails(text) {
  const name = /^(Was|Copy of|By) “(.*)”$/s.exec(text);
  if (name) return t({ Was: 'history.was', 'Copy of': 'history.copyOf', By: 'history.by' }[name[1]], { name: name[2] });
  return text === 'The last plate was deleted' ? t('history.lastPlateDeleted') : text;
}

// "2 plates will be trimmed. 1 plate will be removed." (ui/02), or '' when
// nothing changes.
function describeResize({ trimmed, removed }) {
  return [
    trimmed ? t('details.resizeTrimmed', { count: trimmed }) : '',
    removed ? t('details.resizeRemoved', { count: removed }) : '',
  ].filter(Boolean).join(' ');
}

// ctx: getState(), setDetails(changes), resize(w, h), setVisibility(v) → Promise,
// setCopies(n) → Promise, setCommentsOn(on) → Promise,
// copyLink(), deleteModule()
export function openDetailsSheet(ctx) {
  const s = ctx.getState();
  const m = s.module;
  const titleId = dialogId('details-title');
  const draft = { width: m.width, height: m.height };

  // Name
  const nameId = dialogId('module-name');
  const name = h('input', { id: nameId, class: 'input', type: 'text', value: m.name, maxlength: 100, placeholder: t('common.untitledModule') });
  name.addEventListener('change', () => ctx.setDetails({ name: name.value.trim().replace(/\s+/g, ' ') || t('common.untitledModule') }));

  // Visibility (rules 43–45, 64)
  const switchBtn = h('button', { type: 'button', role: 'switch', class: 'switch', 'aria-labelledby': `${titleId}-vis` });
  const visText = h('span', { class: 'field-hint' });
  const visError = h('p', { class: 'field-error', role: 'alert', hidden: true });
  function showVisibility() {
    const st = ctx.getState();
    const isPublic = st.visibility === 'public';
    const empty = st.module.plates.length === 0;
    switchBtn.setAttribute('aria-checked', isPublic ? 'true' : 'false');
    switchBtn.disabled = !isPublic && empty;
    visText.textContent = t(isPublic ? 'details.publicText' : empty ? 'details.hiddenEmpty' : 'details.hiddenText');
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

  // Studs on the base, the area no plate covers (rule 83)
  const baseLabel = dialogId('base-studs');
  const baseSwitch = h('button', { type: 'button', role: 'switch', class: 'switch', 'aria-labelledby': baseLabel });
  const baseText = h('span', { class: 'field-hint' });
  function showBase() {
    const on = ctx.getState().module.baseStuds !== false;
    baseSwitch.setAttribute('aria-checked', on ? 'true' : 'false');
    baseText.textContent = on ? t('details.baseStudsOn') : t('details.baseStudsOff');
  }
  baseSwitch.addEventListener('click', () => {
    ctx.setDetails({ baseStuds: ctx.getState().module.baseStuds === false });
    showBase();
  });
  showBase();

  // Description and Project URL (rules 52–54)
  const descId = dialogId('module-desc');
  const desc = h('textarea', { id: descId, rows: 4, value: m.description ?? '', placeholder: t('details.descriptionPlaceholder') });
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

  const urlId = dialogId('module-url');
  const url = h('input', { id: urlId, class: 'input', type: 'url', value: m.projectUrl ?? '', placeholder: 'https://…', autocomplete: 'off' });
  const urlError = h('p', { class: 'field-error', id: `${urlId}-error`, hidden: true });
  url.addEventListener('change', () => {
    const v = url.value.trim();
    const ok = v === '' || validUrl(v);
    urlError.hidden = ok;
    urlError.textContent = ok ? '' : t('field.url_invalid');
    if (ok) {
      url.removeAttribute('aria-invalid');
      url.removeAttribute('aria-describedby');
    } else {
      url.setAttribute('aria-invalid', 'true');
      url.setAttribute('aria-describedby', urlError.id);
    }
    if (ok) ctx.setDetails({ projectUrl: v }); // an invalid address isn't saved
  });

  // Size (rules 8, 9, 33)
  const warning = h('div', { class: 'notice', role: 'status', hidden: true }, icon('warning'), h('span'));
  const sizeSteppers = ['width', 'height'].map((key) => {
    const st = stepper({
      id: dialogId(`module-${key}`), label: key === 'width' ? t('common.width') : t('common.height'), value: draft[key], min: 1, max: 128,
      onChange: (v) => {
        draft[key] = v;
        st.set({ value: v });
        showWarning();
      },
    });
    return st;
  });
  function showWarning() {
    const text = describeResize(resizeEffect(ctx.getState().module, draft.width, draft.height));
    warning.hidden = !text;
    warning.lastChild.textContent = text ? `${text} ${t('details.resizeDone')}` : '';
  }

  // History (US-2.7)
  const historyList = h('ul', { class: 'history' }, h('li', { class: 'muted' }, t('common.loading')));
  api('GET', `/api/modules/${encodeURIComponent(m.id)}/history`)
    .then(({ entries }) => {
      historyList.replaceChildren(...entries.map((e) => h('li', {},
        h('span', { class: 'history-what' },
          ACTIONS.includes(e.action) ? t(`history.${e.action}`) : e.action, e.details ? ` – ${historyDetails(e.details)}` : ''),
        h('span', { class: 'history-when' }, `${timeAgo(e.at)} · ${e.who?.displayName ?? t('details.deletedMember')}`),
      )));
      if (!entries.length) historyList.replaceChildren(h('li', { class: 'muted' }, t('details.historyEmpty')));
    })
    .catch(() => historyList.replaceChildren(h('li', { class: 'muted' }, t('details.historyFailed'))));

  const done = h('button', { type: 'button', class: 'btn' }, t('common.done'));
  const copy = h('button', { type: 'button', class: 'btn btn-secondary' }, icon('link'), t('common.copyLink'));
  const del = h('button', { type: 'button', class: 'btn btn-danger-soft btn-lg btn-block' }, icon('trash'), t('details.deleteModule'));

  const d = openDialog(
    h('div', { class: 'sheet-body' },
      h('div', { class: 'sheet-grip', 'aria-hidden': 'true' }),
      h('div', { class: 'sheet-head' }, h('h2', { id: titleId }, t('details.title')), done),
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
        h('label', { for: urlId }, `${t('details.projectUrl')} `, h('span', { class: 'quiet' }, t('details.projectUrlNote'))),
        url, urlError,
      ),
      h('div', { class: 'field' },
        h('span', { class: 'field-label' }, t('details.size')),
        h('div', { class: 'stepper-grid' }, sizeSteppers.map((st) => st.el)),
        warning,
      ),
      copiesField({ kind: 'module', value: ctx.getState().copies, save: ctx.setCopies }),
      h('div', { class: 'field switch-row' },
        h('span', { class: 'switch-text' }, h('span', { class: 'field-label', id: baseLabel }, t('details.baseStuds')), baseText),
        baseSwitch,
      ),
      h('p', { class: 'muted' }, t('details.platesUncovered', { plates: t('count.plates', { count: m.plates.length }) })),
      commentsSwitch({ kind: 'module', on: ctx.getState().commentsOn, save: ctx.setCommentsOn }),
      h('div', { class: 'sheet-section' },
        h('h3', { class: 'field-label' }, t('notes.fromLayouts')),
        h('p', { class: 'field-hint' }, t('notes.fromLayoutsHintModule')),
        notesFromLayouts({ kind: 'module', id: m.id }),
      ),
      h('div', { class: 'sheet-section' }, h('h3', { class: 'field-label' }, t('details.history')), historyList),
      h('div', { class: 'sheet-section' }, h('div', { class: 'actions' }, copy)),
      h('div', { class: 'sheet-section' }, del),
    ),
    {
      className: 'sheet',
      labelledBy: titleId,
      // Esc or a tap outside: the size change is cancelled, text fields kept.
      onCancel: () => {
        if (document.activeElement === name || document.activeElement === desc || document.activeElement === url) {
          document.activeElement.blur(); // fires "change", so typed text is kept
        }
      },
    },
  );

  done.addEventListener('click', () => {
    document.activeElement?.blur?.();
    const cur = ctx.getState().module;
    if (draft.width !== cur.width || draft.height !== cur.height) ctx.resize(draft.width, draft.height);
    d.close('done');
  });
  copy.addEventListener('click', () => ctx.copyLink());
  del.addEventListener('click', async () => {
    if (await ctx.deleteModule()) d.close('deleted');
  });
  return d;
}
