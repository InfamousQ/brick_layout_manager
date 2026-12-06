// Sign in (ui/02): email and password.

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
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
    email: field('Email', { name: 'email', type: 'email', autocomplete: 'email', required: true }),
    password: field('Password', { name: 'password', type: 'password', autocomplete: 'current-password', required: true }),
  };
  const formError = h('p', { class: 'form-error', role: 'alert', hidden: true });
  const submit = h('button', { type: 'submit', class: 'btn btn-lg' }, 'Sign in');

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
      h('h1', {}, 'Sign in'),
      h('form', { class: 'stack', onsubmit: onSubmit, novalidate: true },
        fields.email.el, fields.password.el, formError,
        h('div', { class: 'actions' }, submit),
      ),
      siteSettings.signUpOpen ? h('p', {}, 'New here? ', h('a', { href: signUpHref }, 'Create an account')) : null,
      h('p', { class: 'muted' }, 'Forgot password? Not in this proof of concept yet.'),
    ),
  );
  fields.email.input.focus();
}
