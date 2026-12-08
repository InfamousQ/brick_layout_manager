// My modules (ui/02, US-2.1–2.6): the member's modules with search, sort and
// a visibility filter, New module, and a ⋯ menu per module: Rename,
// Duplicate, Make public / Hide, Copy link, Delete. A module hidden by an
// admin is a locked card that can only be deleted (rule 46).

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { navigate } from '../core/router.js';
import { session } from '../core/session.js';
import { copiesText } from '../ui/copies-field.js';
import { confirmDialog, dialogId, openDialog } from '../ui/dialog.js';
import { dotsIcon, icon } from '../ui/icons.js';
import { menuButton } from '../ui/menu.js';
import { editorHref, sizeText, thumbnail, visibilityBadge } from '../ui/module-card.js';
import { openNewModuleDialog } from '../ui/new-module-dialog.js';
import { showToast } from '../ui/toast.js';

// Copies the module's public link (US-2.5); a Hidden module gets a note.
export async function copyModuleLink(module) {
  const url = `${location.origin}/m/${encodeURIComponent(module.id)}`;
  const isPublic = module.visibility === 'public';
  try {
    await navigator.clipboard.writeText(url);
    showToast(isPublic ? t('myModules.linkCopied') : t('myModules.linkCopiedHidden'));
  } catch {
    window.prompt(isPublic ? t('myModules.copyPrompt') : t('myModules.copyPromptHidden'), url);
  }
}

export function deleteModuleText(module) {
  const n = module.plates?.length;
  return n == null ? t('myModules.deleteText') : t('myModules.deleteTextPlates', { count: n });
}

function renameDialog(module) {
  const titleId = dialogId('rename-title');
  const inputId = dialogId('rename-input');
  const input = h('input', { id: inputId, class: 'input', type: 'text', value: module.name, maxlength: 100 });
  const error = h('p', { class: 'field-error', role: 'alert', hidden: true });
  const cancel = h('button', { type: 'button', class: 'btn btn-secondary btn-lg' }, t('common.cancel'));
  const save = h('button', { type: 'submit', class: 'btn btn-lg' }, t('common.save'));
  const form = h('form', { class: 'modal-body', novalidate: true },
    h('h2', { id: titleId }, t('myModules.renameTitle')),
    h('div', { class: 'field' }, h('label', { for: inputId }, t('common.name')), input, error),
    h('div', { class: 'actions-split' }, cancel, save),
  );
  const d = openDialog(form, { labelledBy: titleId });
  cancel.addEventListener('click', () => d.close('cancel'));
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    save.disabled = true;
    try {
      await api('PATCH', `/api/modules/${encodeURIComponent(module.id)}`, { name: input.value });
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
    navigate(`/sign-in?next=${encodeURIComponent('/modules')}`, { replace: true });
    return;
  }
  let alive = true;
  let searchTimer = null;
  const filters = { q: '', sort: 'changed', visibility: '' };

  const count = h('p', {}, ' ');
  const newBtn = h('button', { type: 'button', class: 'btn btn-lg' }, icon('plus', 20), t('common.newModule'));
  newBtn.addEventListener('click', openNewModuleDialog);

  const search = h('input', { type: 'search', placeholder: t('myModules.searchPlaceholder'), 'aria-label': t('myModules.searchLabel') });
  search.addEventListener('input', () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      filters.q = search.value.trim();
      load();
    }, 250);
  });
  const select = (label, key, options) => {
    const el = h('select', { class: 'select', 'aria-label': label },
      options.map(([value, text]) => h('option', { value }, text)));
    el.addEventListener('change', () => {
      filters[key] = el.value;
      load();
    });
    return el;
  };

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

  function moduleRow(m) {
    if (m.visibility === 'admin-hidden') return lockedRow(m);
    const empty = m.plates.length === 0;
    const id = encodeURIComponent(m.id);
    const menu = menuButton({
      label: t('myModules.moreActions', { name: m.name }),
      content: dotsIcon(),
      items: () => [
        { label: t('myModules.rename'), icon: 'pencil', onSelect: () => renameDialog(m).then((ok) => ok && load()) },
        {
          label: t('common.duplicate'), icon: 'copy',
          onSelect: () => act(async () => {
            const { module } = await api('POST', `/api/modules/${id}/duplicate`);
            showToast(t('myModules.duplicated', { name: module.name }));
          }),
        },
        m.visibility === 'public'
          ? { label: t('myModules.hide'), icon: 'eye-off', onSelect: () => act(() => api('PUT', `/api/modules/${id}/visibility`, { visibility: 'hidden' })) }
          : {
              label: t('myModules.makePublic'), icon: 'eye', disabled: empty, hint: empty ? t('myModules.drawFirst') : null,
              onSelect: () => act(() => api('PUT', `/api/modules/${id}/visibility`, { visibility: 'public' })),
            },
        { label: t('common.copyLink'), icon: 'link', onSelect: () => copyModuleLink(m) },
        'separator',
        { label: t('common.delete'), icon: 'trash', danger: true, onSelect: () => remove(m) },
      ],
    });
    return h('li', { class: 'row-card' },
      h('a', { href: editorHref(m) },
        thumbnail(m),
        h('span', { class: 'row-text' },
          h('span', { class: 'row-title' }, m.name),
          h('span', { class: 'row-meta' }, [sizeText(m), t('count.plates', { count: m.plates.length }), copiesText(m)].filter(Boolean).join(' · ')),
          h('span', { class: 'row-meta' }, visibilityBadge(m.visibility)),
        ),
      ),
      menu.el,
    );
  }

  function lockedRow(m) {
    const menu = menuButton({
      label: t('myModules.moreActions', { name: m.name }),
      content: dotsIcon(),
      items: [{ label: t('common.delete'), icon: 'trash', danger: true, onSelect: () => remove(m) }],
    });
    return h('li', { class: 'row-card locked' },
      h('div', { class: 'row-main' },
        h('span', { class: 'thumb', 'aria-hidden': 'true' }, icon('lock', 28)),
        h('span', { class: 'row-text' },
          h('span', { class: 'row-title' }, m.name),
          h('span', { class: 'row-meta' }, visibilityBadge('admin-hidden')),
          m.reason ? h('span', { class: 'row-meta' }, t('myModules.reason', { reason: m.reason })) : null,
        ),
      ),
      menu.el,
    );
  }

  async function remove(m) {
    const ok = await confirmDialog({ title: t('myModules.deleteTitle', { name: m.name }), text: deleteModuleText(m) });
    if (ok) act(() => api('DELETE', `/api/modules/${encodeURIComponent(m.id)}`));
  }

  let loadId = 0;
  async function load() {
    const id = ++loadId;
    const qs = new URLSearchParams(Object.entries(filters).filter(([, v]) => v));
    try {
      const { modules } = await api('GET', `/api/modules?${qs}`);
      if (!alive || id !== loadId) return;
      list.replaceChildren(...modules.map(moduleRow));
      const filtered = filters.q || filters.visibility;
      count.textContent = t(filtered ? 'myModules.found' : 'count.modules', { count: modules.length });
      status.textContent = modules.length ? '' : filtered ? t('myModules.noMatch') : t('myModules.empty');
      status.hidden = modules.length > 0;
    } catch (err) {
      if (alive) status.textContent = err.message;
    }
  }

  root.append(
    h('div', { class: 'page-head' }, h('div', {}, h('h1', {}, t('nav.myModules')), count), newBtn),
    h('div', { class: 'toolbar' },
      h('div', { class: 'search-field' }, icon('search'), search),
      select(t('myModules.sort'), 'sort', [
        ['changed', t('myModules.sortChanged')], ['name', t('myModules.sortName')], ['created', t('myModules.sortCreated')],
      ]),
      select(t('myModules.show'), 'visibility', [
        ['', t('myModules.all')], ['public', t('visibility.public')], ['hidden', t('visibility.hidden')],
        ['admin-hidden', t('visibility.adminHidden')],
      ]),
    ),
    list,
    status,
  );
  load();
  return () => {
    alive = false;
    clearTimeout(searchTimer);
  };
}
