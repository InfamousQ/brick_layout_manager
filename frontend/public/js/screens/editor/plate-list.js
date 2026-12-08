// The plate list (ui/02): list order = drawing order, the top of the list
// drawn on top. Unselected plates are compact rows; the selected one
// shows its colour, note, X / Y / Width / Height, order buttons, Duplicate
// and Delete.

import { h } from '../../core/dom.js';
import { t } from '../../core/i18n.js';
import { colourHex } from '../../model/colours.js';
import { valueRange } from '../../model/module.js';
import { colourPicker } from '../../ui/colour-picker.js';
import { icon } from '../../ui/icons.js';
import { stepper } from '../../ui/stepper.js';

const FIELDS = ['x', 'y', 'width', 'height'];
const fieldLabel = (key) => ({ x: 'X', y: 'Y', width: t('common.width'), height: t('common.height') })[key];

// "8×6 at 5,3" – width×height at X,Y (ui/02), and whether it has no studs.
const plateSummary = (r) =>
  t(r.studs === false ? 'plates.summaryNoStuds' : 'plates.summary', { width: r.width, height: r.height, x: r.x, y: r.y });

// actions: select(id | null), setValue(id, key, n), setColour(id, key),
// setNote(id, text), setStuds(id, on), reorder(id, how), duplicate(id), remove(id)
export function renderPlateList(list, state, actions) {
  const m = state.module;
  const n = m.plates.length;
  const rows = [];
  for (let i = n - 1; i >= 0; i--) {
    const r = m.plates[i];
    const selected = r.id === state.selectedId;
    const swatch = h('span', { class: 'plate-swatch', 'aria-hidden': 'true' });
    swatch.style.background = colourHex(r.colour);
    const head = h('button', {
      type: 'button', class: 'plate-head', id: `row-${r.id}`, 'aria-expanded': selected ? 'true' : 'false',
    },
      swatch,
      h('span', { class: `plate-title${r.note ? '' : ' untitled'}` }, r.note || t('plates.untitled')),
      h('span', { class: 'plate-summary' }, plateSummary(r)),
      icon('chevron-down'),
    );
    head.addEventListener('click', () => actions.select(selected ? null : r.id));
    rows.push(h('li', { class: `plate-row${selected ? ' selected' : ''}`, 'data-id': r.id },
      head,
      selected ? details(r, i, n, state, actions) : null,
    ));
  }
  list.replaceChildren(...rows);
}

function details(r, index, count, state, actions) {
  const m = state.module;
  const noteId = `note-${r.id}`;
  const note = h('input', {
    id: noteId, class: 'input', type: 'text', value: r.note ?? '', maxlength: 200, autocomplete: 'off',
    placeholder: t('plates.notePlaceholder'),
  });
  note.addEventListener('change', () => actions.setNote(r.id, note.value));
  note.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') note.blur();
  });

  // Studs on top, or a smooth top (rule 82).
  const studsLabel = `studs-label-${r.id}`;
  const hasStuds = r.studs !== false;
  const studs = h('button', {
    type: 'button', role: 'switch', class: 'switch', id: `studs-${r.id}`,
    'aria-checked': hasStuds ? 'true' : 'false', 'aria-labelledby': studsLabel,
  });
  studs.addEventListener('click', () => actions.setStuds(r.id, !hasStuds));

  const steppers = FIELDS.map((key) => {
    const [min, max] = valueRange(m, r, key);
    return stepper({ id: `${key}-${r.id}`, label: fieldLabel(key), value: r[key], min, max, onChange: (v) => actions.setValue(r.id, key, v) }).el;
  });

  const atTop = index === count - 1;
  const atBottom = index === 0;
  const orderBtn = (how, label, disabled) => {
    const b = h('button', { type: 'button', class: 'order-btn', id: `${how}-${r.id}`, disabled }, icon(how, 16), label);
    b.addEventListener('click', () => actions.reorder(r.id, how));
    return b;
  };

  const dup = h('button', { type: 'button', class: 'btn btn-secondary', id: `dup-${r.id}` }, icon('copy'), t('common.duplicate'));
  dup.addEventListener('click', () => actions.duplicate(r.id));
  const del = h('button', { type: 'button', class: 'btn btn-danger-soft', id: `del-${r.id}` }, icon('trash'), t('common.delete'));
  del.addEventListener('click', () => actions.remove(r.id));

  return h('div', { class: 'plate-details' },
    colourPicker({ title: t('plates.colour'), value: r.colour, onPick: (key) => actions.setColour(r.id, key), idPrefix: `col-${r.id}` }),
    h('div', { class: 'field switch-row' },
      h('span', { class: 'switch-text' },
        h('span', { class: 'field-label', id: studsLabel }, t('plates.studs')),
        h('span', { class: 'field-hint' }, hasStuds ? t('plates.studsOn') : t('plates.studsOff')),
      ),
      studs,
    ),
    h('div', { class: 'field' },
      h('label', { for: noteId }, `${t('plates.note')} `, h('span', { class: 'quiet' }, t('plates.noteOnlyEditor'))),
      note,
    ),
    h('div', { class: 'field' },
      h('span', { class: 'field-label' }, t('plates.position')),
      h('div', { class: 'stepper-grid' }, steppers),
    ),
    h('div', { class: 'field' },
      h('span', { class: 'field-label' }, t('plates.order')),
      h('div', { class: 'order-grid' },
        orderBtn('top', t('plates.top'), atTop), orderBtn('up', t('plates.up'), atTop),
        orderBtn('down', t('plates.down'), atBottom), orderBtn('bottom', t('plates.bottom'), atBottom),
      ),
    ),
    h('div', { class: 'plate-actions' }, dup, del),
  );
}
