// My modules (ui/02, US-2.1–2.6): the member's modules with search, sort and
// a visibility filter, New module, and a ⋯ menu per module: Rename,
// Duplicate, Make public / Hide, Copy link, Delete. A module hidden by an
// admin is a locked card that can only be deleted (rule 46).

import { api } from '../core/api.js';
import { h } from '../core/dom.js';
import { navigate } from '../core/router.js';
import { session } from '../core/session.js';
import { confirmDialog, dialogId, openDialog } from '../ui/dialog.js';
import { dotsIcon, icon } from '../ui/icons.js';
import { menuButton } from '../ui/menu.js';
import { countText, editorHref, sizeText, thumbnail, visibilityBadge } from '../ui/module-card.js';
import { openNewModuleDialog } from '../ui/new-module-dialog.js';
import { showToast } from '../ui/toast.js';

// Copies the module's public link (US-2.5); a Hidden module gets a note.
export async function copyModuleLink(module) {
  const url = `${location.origin}/m/${encodeURIComponent(module.id)}`;
  const note = module.visibility === 'public' ? '' : ' Only you can open this link until the module is public.';
  try {
    await navigator.clipboard.writeText(url);
    showToast(`Link copied.${note}`);
  } catch {
    window.prompt(`Copy this link.${note}`, url);
  }
}

export function deleteModuleText(module) {
  const n = module.rectangles?.length;
  return n == null
    ? 'The module is deleted permanently.'
    : `The module and its ${countText(n, 'rectangle', 'rectangles')} are deleted permanently.`;
}

function renameDialog(module) {
  const titleId = dialogId('rename-title');
  const inputId = dialogId('rename-input');
  const input = h('input', { id: inputId, class: 'input', type: 'text', value: module.name, maxlength: 100 });
  const error = h('p', { class: 'field-error', role: 'alert', hidden: true });
  const cancel = h('button', { type: 'button', class: 'btn btn-secondary btn-lg' }, 'Cancel');
  const save = h('button', { type: 'submit', class: 'btn btn-lg' }, 'Save');
  const form = h('form', { class: 'modal-body', novalidate: true },
    h('h2', { id: titleId }, 'Rename module'),
    h('div', { class: 'field' }, h('label', { for: inputId }, 'Name'), input, error),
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
  const newBtn = h('button', { type: 'button', class: 'btn btn-lg' }, icon('plus', 20), 'New module');
  newBtn.addEventListener('click', openNewModuleDialog);

  const search = h('input', { type: 'search', placeholder: 'Search by name', 'aria-label': 'Search my modules' });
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
  const status = h('p', { class: 'muted', role: 'status' }, 'Loading…');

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
    const empty = m.rectangles.length === 0;
    const id = encodeURIComponent(m.id);
    const menu = menuButton({
      label: `More actions for ${m.name}`,
      content: dotsIcon(),
      items: () => [
        { label: 'Rename', icon: 'pencil', onSelect: () => renameDialog(m).then((ok) => ok && load()) },
        {
          label: 'Duplicate', icon: 'copy',
          onSelect: () => act(async () => {
            const { module } = await api('POST', `/api/modules/${id}/duplicate`);
            showToast(`Duplicated as “${module.name}”. It is hidden.`);
          }),
        },
        m.visibility === 'public'
          ? { label: 'Hide', icon: 'eye-off', onSelect: () => act(() => api('PUT', `/api/modules/${id}/visibility`, { visibility: 'hidden' })) }
          : {
              label: 'Make public', icon: 'eye', disabled: empty, hint: empty ? 'Draw something first' : null,
              onSelect: () => act(() => api('PUT', `/api/modules/${id}/visibility`, { visibility: 'public' })),
            },
        { label: 'Copy link', icon: 'link', onSelect: () => copyModuleLink(m) },
        'separator',
        { label: 'Delete', icon: 'trash', danger: true, onSelect: () => remove(m) },
      ],
    });
    return h('li', { class: 'row-card' },
      h('a', { href: editorHref(m) },
        thumbnail(m),
        h('span', { class: 'row-text' },
          h('span', { class: 'row-title' }, m.name),
          h('span', { class: 'row-meta' }, `${sizeText(m)} · ${countText(m.rectangles.length, 'rectangle', 'rectangles')}`),
          h('span', { class: 'row-meta' }, visibilityBadge(m.visibility)),
        ),
      ),
      menu.el,
    );
  }

  function lockedRow(m) {
    const menu = menuButton({
      label: `More actions for ${m.name}`,
      content: dotsIcon(),
      items: [{ label: 'Delete', icon: 'trash', danger: true, onSelect: () => remove(m) }],
    });
    return h('li', { class: 'row-card locked' },
      h('div', { class: 'row-main' },
        h('span', { class: 'thumb', 'aria-hidden': 'true' }, icon('lock', 28)),
        h('span', { class: 'row-text' },
          h('span', { class: 'row-title' }, m.name),
          h('span', { class: 'row-meta' }, visibilityBadge('admin-hidden')),
          m.reason ? h('span', { class: 'row-meta' }, `Reason: ${m.reason}`) : null,
        ),
      ),
      menu.el,
    );
  }

  async function remove(m) {
    const ok = await confirmDialog({ title: `Delete “${m.name}”?`, text: deleteModuleText(m) });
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
      count.textContent = filtered ? `${countText(modules.length, 'module', 'modules')} found` : countText(modules.length, 'module', 'modules');
      status.textContent = modules.length ? '' : filtered ? 'No modules match.' : 'No modules yet. Start with New module.';
      status.hidden = modules.length > 0;
    } catch (err) {
      if (alive) status.textContent = err.message;
    }
  }

  root.append(
    h('div', { class: 'page-head' }, h('div', {}, h('h1', {}, 'My modules'), count), newBtn),
    h('div', { class: 'toolbar' },
      h('div', { class: 'search-field' }, icon('search'), search),
      select('Sort', 'sort', [['changed', 'Last changed'], ['name', 'Name'], ['created', 'Created']]),
      select('Show', 'visibility', [['', 'All'], ['public', 'Public'], ['hidden', 'Hidden'], ['admin-hidden', 'Hidden by an admin']]),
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
