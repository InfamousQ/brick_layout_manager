// The Add module or layout sheet (ui/02, US-7.3): tabs Modules / Layouts, a
// Mine / Public switch and a search field. Picking a row hands it to
// onPick, which adds it to the layout; a layout that would contain the edited
// one is refused with a message (rule 87) and the sheet stays open.

import { api } from '../../core/api.js';
import { h } from '../../core/dom.js';
import { t } from '../../core/i18n.js';
import { copiesText } from '../../ui/copies-field.js';
import { dialogId, openDialog } from '../../ui/dialog.js';
import { icon } from '../../ui/icons.js';
import { layoutThumbnail } from '../../ui/layout-card.js';
import { thumbnail } from '../../ui/module-card.js';

// ctx: layoutId, userId, onPick({ kind, thing }) → Promise<string | null>
// (an error text when it couldn't be added), use() → the layout's copy use
// (model/layout.js copyUse), to show "× 4 · 2 placed here" on own rows.
export function openAddPicker(ctx) {
  const titleId = dialogId('add-title');
  const state = { kind: 'module', whose: 'mine', q: '', offset: 0 };
  let loadId = 0;
  let searchTimer = null;

  const segment = (key, options) => {
    const group = h('div', { class: 'segmented', role: 'group' });
    const draw = () => group.replaceChildren(...options.map(([value, label]) => {
      const b = h('button', { type: 'button', 'aria-pressed': state[key] === value ? 'true' : 'false' }, label);
      b.addEventListener('click', () => {
        if (state[key] === value) return;
        state[key] = value;
        draw();
        load(false);
      });
      return b;
    }));
    draw();
    return group;
  };

  const search = h('input', { type: 'search', placeholder: t('layouts.pickerSearch'), 'aria-label': t('common.search') });
  search.addEventListener('input', () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      state.q = search.value.trim();
      load(false);
    }, 250);
  });
  const message = h('p', { class: 'form-error', role: 'alert', hidden: true });
  const list = h('ul', { class: 'pick-list' });
  const status = h('p', { class: 'muted', role: 'status' });
  const more = h('button', { type: 'button', class: 'btn btn-secondary', hidden: true }, t('common.loadMore'));
  more.addEventListener('click', () => load(true));
  const close = h('button', { type: 'button', class: 'btn' }, t('common.close'));

  async function fetchPage() {
    const qs = new URLSearchParams();
    if (state.q) qs.set('q', state.q);
    if (state.whose === 'public' && state.offset) qs.set('offset', String(state.offset));
    if (state.kind === 'module') {
      if (state.whose === 'mine') {
        const { modules } = await api('GET', `/api/modules?${qs}`);
        return { rows: modules.filter((m) => m.visibility !== 'admin-hidden'), next: null };
      }
      const { modules, nextOffset } = await api('GET', `/api/gallery?${qs}`);
      return { rows: modules, next: nextOffset };
    }
    if (state.whose === 'mine') {
      const { layouts, library } = await api('GET', `/api/layouts?${qs}`);
      return { rows: layouts.filter((l) => l.visibility !== 'admin-hidden' && l.id !== ctx.layoutId), library, next: null };
    }
    const { layouts, library, nextOffset } = await api('GET', `/api/gallery/layouts?${qs}`);
    return { rows: layouts.filter((l) => l.id !== ctx.layoutId), library, next: nextOffset };
  }

  async function load(append) {
    const id = ++loadId;
    if (!append) {
      state.offset = 0;
      list.replaceChildren();
    }
    message.hidden = true;
    status.hidden = false;
    status.textContent = t('common.loading');
    try {
      const { rows, library, next } = await fetchPage();
      if (id !== loadId) return;
      list.append(...rows.map((r) => row(r, library)));
      state.offset = next ?? 0;
      more.hidden = next == null;
      status.hidden = list.children.length > 0;
      status.textContent = t('layouts.pickerEmpty');
    } catch (err) {
      if (id === loadId) status.textContent = err.message;
    }
  }

  function row(thing, library) {
    const kind = state.kind;
    const mine = thing.owner?.id === ctx.userId;
    const b = h('button', { type: 'button', class: 'pick-row' },
      kind === 'module' ? thumbnail(thing) : layoutThumbnail(thing, library),
      h('span', { class: 'row-text' },
        h('span', { class: 'row-title' }, thing.name),
        h('span', { class: 'row-meta' }, [
          t('size.studs', { width: thing.width, height: thing.height }),
          mine ? null : t('common.by', { name: thing.owner.displayName }),
          copiesText(thing),
          ctx.use?.().get(thing.id)?.placed ? t('copies.placedHere', { count: ctx.use().get(thing.id).placed }) : null,
        ].filter(Boolean).join(' · ')),
      ),
      icon('plus', 20),
    );
    b.addEventListener('click', async () => {
      b.disabled = true;
      const error = await ctx.onPick({ kind, thing });
      b.disabled = false;
      if (error) {
        message.textContent = error;
        message.hidden = false;
        message.scrollIntoView({ block: 'nearest' });
      } else {
        d.close('added');
      }
    });
    return h('li', {}, b);
  }

  const d = openDialog(
    h('div', { class: 'sheet-body add-picker' },
      h('div', { class: 'sheet-grip', 'aria-hidden': 'true' }),
      h('div', { class: 'sheet-head' }, h('h2', { id: titleId }, t('layouts.add')), close),
      segment('kind', [['module', t('layouts.modules')], ['layout', t('layouts.layouts')]]),
      segment('whose', [['mine', t('layouts.mine')], ['public', t('layouts.public')]]),
      h('div', { class: 'search-field' }, icon('search'), search),
      message,
      list,
      status,
      more,
    ),
    { className: 'sheet', labelledBy: titleId },
  );
  close.addEventListener('click', () => d.close('cancel'));
  d.closed.then(() => clearTimeout(searchTimer));
  load(false);
  return d;
}
