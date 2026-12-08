// My layouts (ui/02, US-7.1): the member's layouts with search, New layout,
// and a ⋯ menu per layout: Rename, Make public / Hide, Copy link, Delete. A
// layout hidden by an admin is a locked card that can only be deleted.

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { navigate } from '../core/router.js';
import { session } from '../core/session.js';
import { layoutCanvas } from '../render/layout-canvas.js';
import { copiesText } from '../ui/copies-field.js';
import { confirmDialog, dialogId, openDialog } from '../ui/dialog.js';
import { dotsIcon, icon } from '../ui/icons.js';
import { menuButton } from '../ui/menu.js';
import { sizeText, visibilityBadge } from '../ui/module-card.js';
import { layoutEditorHref, openNewLayoutDialog } from '../ui/new-layout-dialog.js';
import { showToast } from '../ui/toast.js';

// Copies the layout's link; a Hidden layout gets a note.
export async function copyLayoutLink(layout) {
  const url = `${location.origin}/l/${encodeURIComponent(layout.id)}`;
  const isPublic = layout.visibility === 'public';
  try {
    await navigator.clipboard.writeText(url);
    showToast(isPublic ? t('myModules.linkCopied') : t('layouts.linkCopiedHidden'));
  } catch {
    window.prompt(isPublic ? t('myModules.copyPrompt') : t('layouts.copyPromptHidden'), url);
  }
}

export const deleteLayoutText = () => t('layouts.deleteText');

function renameDialog(layout) {
  const titleId = dialogId('lrename-title');
  const inputId = dialogId('lrename-input');
  const input = h('input', { id: inputId, class: 'input', type: 'text', value: layout.name, maxlength: 100 });
  const error = h('p', { class: 'field-error', role: 'alert', hidden: true });
  const cancel = h('button', { type: 'button', class: 'btn btn-secondary btn-lg' }, t('common.cancel'));
  const save = h('button', { type: 'submit', class: 'btn btn-lg' }, t('common.save'));
  const form = h('form', { class: 'modal-body', novalidate: true },
    h('h2', { id: titleId }, t('layouts.renameTitle')),
    h('div', { class: 'field' }, h('label', { for: inputId }, t('common.name')), input, error),
    h('div', { class: 'actions-split' }, cancel, save),
  );
  const d = openDialog(form, { labelledBy: titleId });
  cancel.addEventListener('click', () => d.close('cancel'));
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    save.disabled = true;
    try {
      await api('PATCH', `/api/layouts/${encodeURIComponent(layout.id)}`, { name: input.value });
      d.close('saved');
    } catch (err) {
      error.textContent = err.fields?.name ?? err.message;
      error.hidden = false;
    } finally {
      save.disabled = false;
    }
  });
  input.select();
  return d.closed.then((r) => r === 'saved');
}

export function mount(root) {
  const user = session.user;
  if (!user) {
    navigate(`/sign-in?next=${encodeURIComponent('/layouts')}`, { replace: true });
    return;
  }
  let alive = true;
  let searchTimer = null;
  let q = '';

  const count = h('p', {}, ' ');
  const newBtn = h('button', { type: 'button', class: 'btn btn-lg' }, icon('plus', 20), t('layouts.new'));
  newBtn.addEventListener('click', openNewLayoutDialog);

  const search = h('input', { type: 'search', placeholder: t('layouts.searchPlaceholder'), 'aria-label': t('layouts.searchLabel') });
  search.addEventListener('input', () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      q = search.value.trim();
      load();
    }, 250);
  });

  const list = h('ul', { class: 'rows' });
  const status = h('p', { class: 'muted', role: 'status' }, t('common.loading'));

  async function act(fn) {
    try {
      await fn();
    } catch (err) {
      showToast(err.message);
    }
    load();
  }

  async function remove(l) {
    const ok = await confirmDialog({ title: t('layouts.deleteTitle', { name: l.name }), text: deleteLayoutText() });
    if (ok) act(() => api('DELETE', `/api/layouts/${encodeURIComponent(l.id)}`));
  }

  function layoutRow(l, library) {
    if (l.visibility === 'admin-hidden') {
      const menu = menuButton({
        label: t('myModules.moreActions', { name: l.name }),
        content: dotsIcon(),
        items: [{ label: t('common.delete'), icon: 'trash', danger: true, onSelect: () => remove(l) }],
      });
      return h('li', { class: 'row-card locked' },
        h('div', { class: 'row-main' },
          h('span', { class: 'thumb', 'aria-hidden': 'true' }, icon('lock', 28)),
          h('span', { class: 'row-text' },
            h('span', { class: 'row-title' }, l.name),
            h('span', { class: 'row-meta' }, visibilityBadge('admin-hidden')),
          ),
        ),
        menu.el,
      );
    }
    const lid = encodeURIComponent(l.id);
    const menu = menuButton({
      label: t('myModules.moreActions', { name: l.name }),
      content: dotsIcon(),
      items: () => [
        { label: t('myModules.rename'), icon: 'pencil', onSelect: () => renameDialog(l).then((ok) => ok && load()) },
        l.visibility === 'public'
          ? { label: t('myModules.hide'), icon: 'eye-off', onSelect: () => act(() => api('PUT', `/api/layouts/${lid}/visibility`, { visibility: 'hidden' })) }
          : { label: t('myModules.makePublic'), icon: 'eye', onSelect: () => act(() => api('PUT', `/api/layouts/${lid}/visibility`, { visibility: 'public' })) },
        { label: t('common.copyLink'), icon: 'link', onSelect: () => copyLayoutLink(l) },
        'separator',
        { label: t('common.delete'), icon: 'trash', danger: true, onSelect: () => remove(l) },
      ],
    });
    return h('li', { class: 'row-card' },
      h('a', { href: layoutEditorHref(l) },
        h('span', { class: 'thumb', 'aria-hidden': 'true' }, layoutCanvas(l, library)),
        h('span', { class: 'row-text' },
          h('span', { class: 'row-title' }, l.name),
          h('span', { class: 'row-meta' }, [sizeText(l), t('count.items', { count: l.items.length }), copiesText(l)].filter(Boolean).join(' · ')),
          h('span', { class: 'row-meta' }, visibilityBadge(l.visibility)),
        ),
      ),
      menu.el,
    );
  }

  let loadId = 0;
  async function load() {
    const id = ++loadId;
    const qs = q ? `?${new URLSearchParams({ q })}` : '';
    try {
      const { layouts, library } = await api('GET', `/api/layouts${qs}`);
      if (!alive || id !== loadId) return;
      list.replaceChildren(...layouts.map((l) => layoutRow(l, library)));
      count.textContent = t(q ? 'layouts.found' : 'count.layouts', { count: layouts.length });
      status.textContent = layouts.length ? '' : q ? t('myModules.noMatch') : t('layouts.empty');
      status.hidden = layouts.length > 0;
    } catch (err) {
      if (alive) status.textContent = err.message;
    }
  }

  root.append(
    h('div', { class: 'page-head' }, h('div', {}, h('h1', {}, t('nav.myLayouts')), count), newBtn),
    h('div', { class: 'toolbar' }, h('div', { class: 'search-field' }, icon('search'), search)),
    list,
    status,
  );
  load();
  return () => {
    alive = false;
    clearTimeout(searchTimer);
  };
}
