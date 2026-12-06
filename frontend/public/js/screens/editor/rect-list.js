// The rectangle list (ui/02): list order = drawing order, the top of the list
// drawn on top. Unselected rectangles are compact rows; the selected one
// shows its colour, note, X / Y / Width / Height, order buttons, Duplicate,
// Move on grid and Delete.

import { h } from '../../core/dom.js';
import { colourHex } from '../../model/colours.js';
import { rectSummary, valueRange } from '../../model/module.js';
import { colourPicker } from '../../ui/colour-picker.js';
import { icon } from '../../ui/icons.js';
import { stepper } from '../../ui/stepper.js';

const FIELDS = [['x', 'X'], ['y', 'Y'], ['width', 'Width'], ['height', 'Height']];

// actions: select(id | null), setValue(id, key, n), setColour(id, key),
// setNote(id, text), reorder(id, how), duplicate(id), toggleMove(id), remove(id)
export function renderRectList(list, state, actions) {
  const m = state.module;
  const n = m.rectangles.length;
  const rows = [];
  for (let i = n - 1; i >= 0; i--) {
    const r = m.rectangles[i];
    const selected = r.id === state.selectedId;
    const swatch = h('span', { class: 'rect-swatch', 'aria-hidden': 'true' });
    swatch.style.background = colourHex(r.colour);
    const head = h('button', {
      type: 'button', class: 'rect-head', id: `row-${r.id}`, 'aria-expanded': selected ? 'true' : 'false',
    },
      swatch,
      h('span', { class: `rect-title${r.note ? '' : ' untitled'}` }, r.note || 'Untitled'),
      h('span', { class: 'rect-summary' }, rectSummary(r)),
      icon('chevron-down'),
    );
    head.addEventListener('click', () => actions.select(selected ? null : r.id));
    rows.push(h('li', { class: `rect-row${selected ? ' selected' : ''}`, 'data-id': r.id },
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
    placeholder: 'e.g. shed, house, flower bed',
  });
  note.addEventListener('change', () => actions.setNote(r.id, note.value));
  note.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') note.blur();
  });

  const steppers = FIELDS.map(([key, label]) => {
    const [min, max] = valueRange(m, r, key);
    return stepper({ id: `${key}-${r.id}`, label, value: r[key], min, max, onChange: (v) => actions.setValue(r.id, key, v) }).el;
  });

  const atTop = index === count - 1;
  const atBottom = index === 0;
  const orderBtn = (how, label, disabled) => {
    const b = h('button', { type: 'button', class: 'order-btn', id: `${how}-${r.id}`, disabled }, icon(how, 16), label);
    b.addEventListener('click', () => actions.reorder(r.id, how));
    return b;
  };

  const moving = state.activeCorner === 'move';
  const dup = h('button', { type: 'button', class: 'btn btn-secondary', id: `dup-${r.id}` }, icon('copy'), 'Duplicate');
  dup.addEventListener('click', () => actions.duplicate(r.id));
  const move = h('button', {
    type: 'button', class: `btn btn-secondary move-btn${moving ? ' active' : ''}`, id: `move-${r.id}`, 'aria-pressed': moving ? 'true' : 'false',
  }, icon('move'), moving ? 'Now tap the grid' : 'Move on grid');
  move.addEventListener('click', () => actions.toggleMove(r.id));
  const del = h('button', { type: 'button', class: 'btn btn-danger-soft', id: `del-${r.id}` }, icon('trash'), 'Delete');
  del.addEventListener('click', () => actions.remove(r.id));

  return h('div', { class: 'rect-details' },
    colourPicker({ title: 'Colour', value: r.colour, onPick: (key) => actions.setColour(r.id, key), idPrefix: `col-${r.id}` }),
    h('div', { class: 'field' },
      h('label', { for: noteId }, 'Note ', h('span', { class: 'quiet' }, '(only shown in the editor)')),
      note,
    ),
    h('div', { class: 'field' },
      h('span', { class: 'field-label' }, 'Top-left stud and size (studs)'),
      h('div', { class: 'stepper-grid' }, steppers),
    ),
    h('div', { class: 'field' },
      h('span', { class: 'field-label' }, 'Drawing order'),
      h('div', { class: 'order-grid' },
        orderBtn('top', 'Top', atTop), orderBtn('up', 'Up', atTop),
        orderBtn('down', 'Down', atBottom), orderBtn('bottom', 'Bottom', atBottom),
      ),
    ),
    h('div', { class: 'rect-actions' }, dup, move, del),
  );
}
