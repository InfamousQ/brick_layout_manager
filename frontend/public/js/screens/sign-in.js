// Sign in (ui/02): email and password.

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { t, tn } from '../core/i18n.js';
import { navigate, safeNext } from '../core/router.js';
import { session } from '../core/session.js';
import { siteSettings } from '../core/settings.js';
import { field, showErrors } from '../ui/form.js';

export function mount(root, params, query) {
  const next = safeNext(query.get('next'));
  if (session.user) {
    navigate(next, { replace: true });
    return;
  }

  const fields = {
    email: field(t('common.email'), { name: 'email', type: 'email', autocomplete: 'email', required: true }),
    password: field(t('common.password'), { name: 'password', type: 'password', autocomplete: 'current-password', required: true }),
  };
  const formError = h('p', { class: 'form-error', role: 'alert', hidden: true });
  const submit = h('button', { type: 'submit', class: 'btn btn-lg' }, t('common.signIn'));

  async function onSubmit(e) {
    e.preventDefault();
    submit.disabled = true;
    try {
      const data = await api('POST', '/api/auth/sign-in', {
        email: fields.email.input.value,
        password: fields.password.input.value,
      });
      session.set(data.user);
      navigate(next, { replace: true });
    } catch (err) {
      showErrors(err, fields, formError);
      fields.password.input.value = '';
    } finally {
      submit.disabled = false;
    }
  }

  const signUpHref = next === '/' ? '/sign-up' : `/sign-up?next=${encodeURIComponent(next)}`;
  root.append(
    h('div', { class: 'narrow panel auth' },
      h('h1', {}, t('common.signIn')),
      h('form', { class: 'stack', onsubmit: onSubmit, novalidate: true },
        fields.email.el, fields.password.el, formError,
        h('div', { class: 'actions' }, submit),
      ),
      siteSettings.signUpOpen
        ? h('p', {}, tn('signIn.newHere', { link: h('a', { href: signUpHref }, t('common.createAccount')) }))
        : null,
      h('p', { class: 'muted' }, t('signIn.forgot')),
    ),
  );
  fields.email.input.focus();
}
