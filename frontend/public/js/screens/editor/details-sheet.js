// Module details sheet (ui/02), opened by tapping the module name: name,
// visibility, description, Project URL, size with the resize warning,
// base studs, plate count, history, Copy link and Delete module.
//
// Name, description and Project URL are saved like any other edit. The size
// is a draft until Done; tapping outside (or Esc) cancels the size change.

import { api } from '../../core/api.js';
import { h } from '../../core/dom.js';
import { describeResize, resizeEffect } from '../../model/module.js';
import { dialogId, openDialog } from '../../ui/dialog.js';
import { icon } from '../../ui/icons.js';
import { countText, timeAgo } from '../../ui/module-card.js';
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

const ACTIONS = {
  created: 'Created',
  edited: 'Edited',
  renamed: 'Renamed',
  published: 'Made public',
  hidden: 'Hidden',
  duplicated: 'Created as a copy',
  deleted: 'Deleted',
};

// ctx: getState(), setDetails(changes), resize(w, h), setVisibility(v) → Promise,
// copyLink(), deleteModule()
export function openDetailsSheet(ctx) {
  const s = ctx.getState();
  const m = s.module;
  const titleId = dialogId('details-title');
  const draft = { width: m.width, height: m.height };

  // Name
  const nameId = dialogId('module-name');
  const name = h('input', { id: nameId, class: 'input', type: 'text', value: m.name, maxlength: 100, placeholder: 'Untitled module' });
  name.addEventListener('change', () => ctx.setDetails({ name: name.value.trim().replace(/\s+/g, ' ') || 'Untitled module' }));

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
    visText.textContent = isPublic
      ? 'Public: anyone can open it, and it is listed in the gallery.'
      : empty
        ? 'Hidden. Draw something first: an empty module can’t be public.'
        : 'Hidden: only you (and admins) can open it.';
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
    baseText.textContent = on ? 'The black area no plate covers has studs.' : 'The black area no plate covers is smooth.';
  }
  baseSwitch.addEventListener('click', () => {
    ctx.setDetails({ baseStuds: ctx.getState().module.baseStuds === false });
    showBase();
  });
  showBase();

  // Description and Project URL (rules 52–54)
  const descId = dialogId('module-desc');
  const desc = h('textarea', { id: descId, rows: 4, value: m.description ?? '', placeholder: 'What is this module? Plain text; line breaks are kept.' });
  const counter = h('p', { class: 'counter', 'aria-live': 'polite' });
  const updateCounter = () => {
    const n = desc.value.length;
    counter.hidden = n < DESCRIPTION_MAX - 200;
    counter.textContent = `${n} / ${DESCRIPTION_MAX}`;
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
    urlError.textContent = ok ? '' : 'Enter a full address starting with http:// or https://.';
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
      id: dialogId(`module-${key}`), label: key === 'width' ? 'Width' : 'Height', value: draft[key], min: 1, max: 128,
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
    warning.lastChild.textContent = text ? `${text[0].toUpperCase()}${text.slice(1)}. Done applies the new size; you can undo it.` : '';
  }

  // History (US-2.7)
  const historyList = h('ul', { class: 'history' }, h('li', { class: 'muted' }, 'Loading…'));
  api('GET', `/api/modules/${encodeURIComponent(m.id)}/history`)
    .then(({ entries }) => {
      historyList.replaceChildren(...entries.map((e) => h('li', {},
        h('span', { class: 'history-what' }, ACTIONS[e.action] ?? e.action, e.details ? ` – ${e.details}` : ''),
        h('span', { class: 'history-when' }, `${timeAgo(e.at)} · ${e.who?.displayName ?? 'Deleted member'}`),
      )));
      if (!entries.length) historyList.replaceChildren(h('li', { class: 'muted' }, 'Nothing yet.'));
    })
    .catch(() => historyList.replaceChildren(h('li', { class: 'muted' }, 'The history couldn’t be loaded.')));

  const done = h('button', { type: 'button', class: 'btn' }, 'Done');
  const copy = h('button', { type: 'button', class: 'btn btn-secondary' }, icon('link'), 'Copy link');
  const del = h('button', { type: 'button', class: 'btn btn-danger-soft btn-lg btn-block' }, icon('trash'), 'Delete module');

  const d = openDialog(
    h('div', { class: 'sheet-body' },
      h('div', { class: 'sheet-grip', 'aria-hidden': 'true' }),
      h('div', { class: 'sheet-head' }, h('h2', { id: titleId }, 'Module details'), done),
      h('div', { class: 'field' }, h('label', { for: nameId }, 'Name'), name),
      h('div', { class: 'field' },
        h('div', { class: 'switch-row' },
          h('span', { class: 'switch-text' }, h('span', { class: 'field-label', id: `${titleId}-vis` }, 'Public'), visText),
          switchBtn,
        ),
        visError,
      ),
      h('div', { class: 'field' },
        h('label', { for: descId }, 'Description ', h('span', { class: 'quiet' }, '(shown with the module)')),
        desc, counter,
      ),
      h('div', { class: 'field' },
        h('label', { for: urlId }, 'Project URL ', h('span', { class: 'quiet' }, '(e.g. photos elsewhere)')),
        url, urlError,
      ),
      h('div', { class: 'field' },
        h('span', { class: 'field-label' }, 'Module size (studs)'),
        h('div', { class: 'stepper-grid' }, sizeSteppers.map((st) => st.el)),
        warning,
      ),
      h('div', { class: 'field switch-row' },
        h('span', { class: 'switch-text' }, h('span', { class: 'field-label', id: baseLabel }, 'Base has studs'), baseText),
        baseSwitch,
      ),
      h('p', { class: 'muted' }, `${countText(m.plates.length, 'plate', 'plates')} · uncovered area is black`),
      h('div', { class: 'sheet-section' }, h('h3', { class: 'field-label' }, 'History'), historyList),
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
