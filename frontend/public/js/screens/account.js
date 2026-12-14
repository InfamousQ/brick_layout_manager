// Account (ui/02), reduced to the profile fields for this proof of concept:
// display name, bio and website URL; the settings (comment order, rule 103);
// sign out.

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { navigate } from '../core/router.js';
import { session, signOut } from '../core/session.js';
import { clearErrors, field, showErrors } from '../ui/form.js';

export function mount(root) {
  const user = session.user;
  if (!user) {
    navigate(`/sign-in?next=${encodeURIComponent('/account')}`, { replace: true });
    return;
  }

  const fields = {
    displayName: field(t('common.displayName'), { name: 'displayName', value: user.displayName, required: true, maxlength: 40 }),
    bio: field(t('account.bio'), { name: 'bio', value: user.bio, maxlength: 2000 }, { multiline: true, hint: t('account.bioHint') }),
    websiteUrl: field(t('common.website'), { name: 'websiteUrl', type: 'url', value: user.websiteUrl, placeholder: 'https://…' }),
  };
  const formError = h('p', { class: 'form-error', role: 'alert', hidden: true });
  const saved = h('p', { class: 'form-ok', role: 'status', hidden: true }, t('common.saved'));
  const submit = h('button', { type: 'submit', class: 'btn' }, t('common.save'));

  async function onSubmit(e) {
    e.preventDefault();
    submit.disabled = true;
    saved.hidden = true;
    try {
      const data = await api('PATCH', '/api/me', {
        displayName: fields.displayName.input.value,
        bio: fields.bio.input.value,
        websiteUrl: fields.websiteUrl.input.value,
      });
      session.set(data.user);
      clearErrors(fields, formError);
      fields.displayName.input.value = data.user.displayName;
      fields.bio.input.value = data.user.bio;
      fields.websiteUrl.input.value = data.user.websiteUrl;
      saved.hidden = false;
    } catch (err) {
      showErrors(err, fields, formError);
    } finally {
      submit.disabled = false;
    }
  }

  // Settings: how comments are listed (rule 103), saved as soon as it changes.
  const orderSaved = h('span', { class: 'form-ok', role: 'status', hidden: true }, t('common.saved'));
  const orderError = h('p', { class: 'field-error', role: 'alert', hidden: true });
  const choice = (value) => h('label', { class: 'radio-row' },
    h('input', { type: 'radio', name: 'commentOrder', value, checked: (user.commentOrder ?? 'oldest') === value }),
    t(value === 'oldest' ? 'account.oldestFirst' : 'account.latestFirst'),
  );
  const order = h('fieldset', { class: 'field radio-group' },
    h('legend', { class: 'field-label' }, t('comments.title')),
    choice('oldest'), choice('latest'),
    h('span', { class: 'field-hint' }, t('account.commentOrderHint'), ' ', orderSaved),
    orderError,
  );
  order.addEventListener('change', async (e) => {
    orderSaved.hidden = true;
    orderError.hidden = true;
    try {
      const data = await api('PATCH', '/api/me', { commentOrder: e.target.value });
      session.set(data.user);
      orderSaved.hidden = false;
    } catch (err) {
      orderError.textContent = err.fields?.commentOrder ?? err.message;
      orderError.hidden = false;
    }
  });

  async function onSignOut() {
    await signOut();
    navigate('/', { replace: true });
  }

  root.append(
    h('div', { class: 'narrow panel auth' },
      h('h1', {}, t('account.title')),
      h('p', { class: 'muted' }, t('account.signedInAs', { email: user.email })),
      h('form', { class: 'stack', onsubmit: onSubmit, novalidate: true },
        fields.displayName.el, fields.bio.el, fields.websiteUrl.el, formError, saved,
        h('div', { class: 'actions' },
          submit,
          h('a', { href: `/u/${encodeURIComponent(user.id)}` }, t('account.viewProfile')),
        ),
      ),
      h('div', { class: 'sheet-section' }, h('h2', {}, t('account.settings')), order),
      h('div', { class: 'sheet-section' }, h('div', { class: 'actions' }, h('button', { type: 'button', class: 'btn btn-secondary', onclick: onSignOut }, t('common.signOut')))),
    ),
  );
}
