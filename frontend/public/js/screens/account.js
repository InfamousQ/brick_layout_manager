// Account (ui/02), reduced to the profile fields for this proof of concept:
// display name, bio and website URL, plus sign out.

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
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
    displayName: field('Display name', { name: 'displayName', value: user.displayName, required: true, maxlength: 40 }),
    bio: field('Bio', { name: 'bio', value: user.bio, maxlength: 2000 }, { multiline: true, hint: 'Plain text, shown on your profile.' }),
    websiteUrl: field('Website', { name: 'websiteUrl', type: 'url', value: user.websiteUrl, placeholder: 'https://…' }),
  };
  const formError = h('p', { class: 'form-error', role: 'alert', hidden: true });
  const saved = h('p', { class: 'form-ok', role: 'status', hidden: true }, 'Saved.');
  const submit = h('button', { type: 'submit', class: 'btn' }, 'Save');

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

  async function onSignOut() {
    await signOut();
    navigate('/', { replace: true });
  }

  root.append(
    h('div', { class: 'narrow panel auth' },
      h('h1', {}, 'Account'),
      h('p', { class: 'muted' }, `Signed in as ${user.email}`),
      h('form', { class: 'stack', onsubmit: onSubmit, novalidate: true },
        fields.displayName.el, fields.bio.el, fields.websiteUrl.el, formError, saved,
        h('div', { class: 'actions' },
          submit,
          h('a', { href: `/u/${encodeURIComponent(user.id)}` }, 'View my profile'),
        ),
      ),
      h('div', { class: 'sheet-section' }, h('div', { class: 'actions' }, h('button', { type: 'button', class: 'btn btn-secondary', onclick: onSignOut }, 'Sign out'))),
    ),
  );
}
