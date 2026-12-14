// The layout editor's item list (ui/02): the topmost item first. Unselected
// items are compact rows; the selected one shows X / Y, Rotate, Bring to
// top, Send to bottom, Notes, Open and Remove. Warnings are written out in
// each row (US-7.5).

import { h } from '../../core/dom.js';
import { t } from '../../core/i18n.js';
import { footprint, placed } from '../../model/layout.js';
import { icon } from '../../ui/icons.js';
import { notesLabel } from '../../ui/layout-notes.js';
import { stepper } from '../../ui/stepper.js';

export function itemName(item, library) {
  const p = placed(item, library);
  if (p.available) return p.thing.name;
  return p.name ? t('layouts.notAvailableNamed', { name: p.name }) : t('layouts.notAvailable');
}

export function itemHref(item) {
  return item.kind === 'module' ? `/m/${encodeURIComponent(item.ref)}` : `/l/${encodeURIComponent(item.ref)}`;
}

function warnings(p) {
  if (!p) return [];
  return [
    p.overlaps ? t('layouts.overlaps') : null,
    p.outside ? t('layouts.outside') : null,
    p.tooMany ? copiesWarning(p.tooMany) : null,
  ].filter(Boolean);
}

// "3 placed · you have 2", or "Not built yet" for a count of 0 (rule 94).
export function copiesWarning({ placed: n, copies }) {
  return copies === 0 ? t('copies.notBuiltYet') : t('copies.overUse', { placed: n, copies });
}

// actions: select(id | null), move(id, x, y), rotate(id), reorder(id, how), duplicate(id), remove(id), notes(id)
export function renderItemList(list, state, userId, actions) {
  const { layout, library, problems } = state;
  const rows = [];
  for (let i = layout.items.length - 1; i >= 0; i--) {
    const it = layout.items[i];
    const selected = it.id === state.selectedId;
    const p = placed(it, library);
    const fp = footprint(it, library);
    const warn = warnings(problems.get(it.id));
    const owner = p.available && p.thing.owner && p.thing.owner.id !== userId ? t('common.by', { name: p.thing.owner.displayName }) : null;
    const notes = state.noteCounts?.get(it.id) ?? 0;
    const head = h('button', {
      type: 'button', class: 'plate-head', id: `row-${it.id}`, 'aria-expanded': selected ? 'true' : 'false',
    },
      h('span', { class: `item-kind${p.available ? '' : ' unavailable'}`, 'aria-hidden': 'true' }, icon(it.kind === 'module' ? 'module' : 'layout', 18)),
      h('span', { class: 'item-text' },
        h('span', { class: `plate-title${p.available ? '' : ' untitled'}` }, itemName(it, library)),
        h('span', { class: 'item-meta' },
          [
            t(it.kind === 'module' ? 'layouts.kindModule' : 'layouts.kindLayout'),
            t('layouts.summary', { width: fp.width, height: fp.height, x: it.x, y: it.y }),
            it.rotation ? `${it.rotation}°` : null,
            owner,
            notes ? t('notes.count', { count: notes }) : null,
          ].filter(Boolean).join(' · '),
        ),
        warn.length ? h('span', { class: 'item-warn' }, icon('warning', 14), warn.join(' · ')) : null,
      ),
      icon('chevron-down'),
    );
    head.addEventListener('click', () => actions.select(selected ? null : it.id));
    rows.push(h('li', { class: `plate-row${selected ? ' selected' : ''}`, 'data-id': it.id },
      head,
      selected ? details(it, fp, i, layout, actions, p.available, notes) : null,
    ));
  }
  list.replaceChildren(...rows);
}

function details(it, fp, index, layout, actions, available, notes) {
  const range = {
    x: [1, Math.max(1, layout.width - fp.width + 1)],
    y: [1, Math.max(1, layout.height - fp.height + 1)],
  };
  const steppers = ['x', 'y'].map((key) => stepper({
    id: `${key}-${it.id}`, label: key.toUpperCase(), value: it[key], min: range[key][0], max: Math.max(range[key][1], it[key]),
    onChange: (v) => actions.move(it.id, key === 'x' ? v : it.x, key === 'y' ? v : it.y),
  }).el);

  const button = (id, iconName, label, onClick, { disabled = false, cls = 'order-btn' } = {}) => {
    const b = h('button', { type: 'button', class: cls, id: `${id}-${it.id}`, disabled }, icon(iconName, 16), label);
    b.addEventListener('click', onClick);
    return b;
  };
  const atTop = index === layout.items.length - 1;
  const atBottom = index === 0;
  // A "Not available" placeholder can't be copied: it can't be placed anew (rule 86).
  const dup = h('button', { type: 'button', class: 'btn btn-secondary', id: `dup-${it.id}`, disabled: !available }, icon('copy'), t('common.duplicate'));
  dup.addEventListener('click', () => actions.duplicate(it.id));
  const remove = h('button', { type: 'button', class: 'btn btn-danger-soft', id: `del-${it.id}` }, icon('trash'), t('layouts.remove'));
  const notesBtn = h('button', { type: 'button', class: 'btn btn-secondary', id: `notes-${it.id}` }, icon('comment'), notesLabel(notes));
  notesBtn.addEventListener('click', () => actions.notes(it.id));
  remove.addEventListener('click', () => actions.remove(it.id));

  return h('div', { class: 'plate-details' },
    h('div', { class: 'field' },
      h('span', { class: 'field-label' }, t('layouts.position')),
      h('div', { class: 'stepper-grid' }, steppers),
    ),
    h('div', { class: 'order-grid item-buttons' },
      button('rotate', 'rotate', t('layouts.rotate'), () => actions.rotate(it.id)),
      button('top', 'top', t('plates.top'), () => actions.reorder(it.id, 'top'), { disabled: atTop }),
      button('bottom', 'bottom', t('plates.bottom'), () => actions.reorder(it.id, 'bottom'), { disabled: atBottom }),
    ),
    h('div', { class: 'plate-actions' },
      notesBtn,
      available ? h('a', { href: itemHref(it), class: 'btn btn-secondary', id: `open-${it.id}` }, icon('external'), t('layouts.open')) : null,
      dup,
      remove,
    ),
  );
}
