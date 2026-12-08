// Sign up (ui/02): email, display name, password. When an admin has closed
// sign-up, the screen says so instead (rule 81).
// Email confirmation (rule 55) isn't in this proof of concept.

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { language, t, tn } from '../core/i18n.js';
import { navigate, safeNext } from '../core/router.js';
import { session } from '../core/session.js';
import { siteSettings, updateSettings } from '../core/settings.js';
import { field, showErrors } from '../ui/form.js';

function closed(root) {
  root.replaceChildren(
    h('div', { class: 'narrow panel auth' },
      h('h1', {}, t('signUp.closedTitle')),
      h('p', {}, t('signUp.closedText')),
      h('div', { class: 'actions' },
        h('a', { href: '/gallery', class: 'btn btn-lg' }, t('common.browseModules')),
        h('a', { href: '/sign-in', class: 'btn btn-lg btn-secondary' }, t('common.signIn')),
      ),
    ),
  );
}

export function mount(root, params, query) {
  const next = query.get('next');
  if (session.user) {
    navigate(safeNext(next), { replace: true });
    return;
  }
  if (!siteSettings.signUpOpen) {
    closed(root);
    return;
  }

  const fields = {
    email: field(t('common.email'), { name: 'email', type: 'email', autocomplete: 'email', required: true }),
    displayName: field(t('common.displayName'), { name: 'displayName', autocomplete: 'nickname', required: true, maxlength: 40 },
      { hint: t('signUp.displayNameHint', { min: 2, max: 40 }) }),
    password: field(t('common.password'), { name: 'password', type: 'password', autocomplete: 'new-password', required: true },
      { hint: t('signUp.passwordHint', { min: 10 }) }),
  };
  const formError = h('p', { class: 'form-error', role: 'alert', hidden: true });
  const submit = h('button', { type: 'submit', class: 'btn btn-lg' }, t('signUp.submit'));

  async function onSubmit(e) {
    e.preventDefault();
    submit.disabled = true;
    try {
      const data = await api('POST', '/api/auth/sign-up', {
        email: fields.email.input.value,
        displayName: fields.displayName.input.value,
        password: fields.password.input.value,
        language: language(), // the new account keeps the language the page is in (rule 84)
      });
      session.set(data.user);
      navigate(next ? safeNext(next) : '/', { replace: true });
    } catch (err) {
      if (err.kind === 'sign_up_closed') {
        updateSettings({ signUpOpen: false }); // closed since the page was loaded; the top bar follows
        closed(root);
        return;
      }
      showErrors(err, fields, formError);
    } finally {
      submit.disabled = false;
    }
  }

  root.append(
    h('div', { class: 'narrow panel auth' },
      h('h1', {}, t('signUp.title')),
      h('form', { class: 'stack', onsubmit: onSubmit, novalidate: true },
        fields.email.el, fields.displayName.el, fields.password.el, formError,
        h('div', { class: 'actions' }, submit),
      ),
      h('p', {}, tn('signUp.haveAccount', { link: h('a', { href: '/sign-in' }, t('common.signIn')) })),
    ),
  );
  fields.email.input.focus();
}
