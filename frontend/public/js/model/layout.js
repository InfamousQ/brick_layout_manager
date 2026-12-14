// Layouts (rules 85–94, tech/02): pure functions on a layout and its items.
// No DOM; every function returns a new layout and leaves the old one as it was.
//
// A layout is { id, name, width, height, description, items }. An item is
// { id, kind: 'module' | 'layout', ref, x, y, rotation, notes }: x / y are the
// top-left stud of the area it covers, counted from 1, and rotation turns it
// clockwise in 90° steps. `id` is the item's own: made here when the item is
// added and kept from save to save, so its layout notes stay with it while it
// is moved, turned or reordered (rule 100, tech/03). `notes` is how many
// notes are on it, as the API last said; it isn't saved.
//
// The library holds what the items place: { modules, layouts, unavailable },
// each keyed by ID, as the API sends it.

export const LAYOUT_SIZE_MAX = 4000;
export const MAX_ITEMS = 1000;
export const NEW_LAYOUT = { width: 192, height: 96 };
export const ROTATIONS = [0, 90, 180, 270];

// A new item's ID: random, so it can't meet another item's, even one
// removed earlier whose notes stay with the layout.
function newId() {
  const bytes = crypto.getRandomValues(new Uint8Array(12));
  return `i_${[...bytes].map((b) => b.toString(36).padStart(2, '0')).join('')}`;
}

// The layout as the editor keeps it: every item has its ID (the server gives
// one to items saved before IDs existed).
export function withItemIds(layout) {
  return { ...layout, items: (layout.items ?? []).map((it) => (it.id ? it : { ...it, id: newId() })) };
}

// The layout as the API saves it (tech/03).
export function toSaved(layout) {
  return {
    name: layout.name,
    width: layout.width,
    height: layout.height,
    description: layout.description ?? '',
    items: layout.items.map(({ id, kind, ref, x, y, rotation }) => ({ id, kind, ref, x, y, rotation })),
  };
}

// What an item places, as drawn: the module or layout itself, or the
// placeholder for one the viewer may not see (rule 91). Something not in
// the library at all is drawn as a 1 × 1 placeholder.
export function placed(item, library) {
  const thing = item.kind === 'module' ? library.modules?.[item.ref] : library.layouts?.[item.ref];
  if (thing) return { thing, available: true, width: thing.width, height: thing.height };
  const p = library.unavailable?.[item.ref];
  return { thing: null, available: false, name: p?.name ?? '', width: p?.width ?? 1, height: p?.height ?? 1 };
}

const turned = (rotation) => rotation === 90 || rotation === 270;

// The area an item covers: x, y, width, height in studs.
export function footprint(item, library) {
  const { width, height } = placed(item, library);
  return turned(item.rotation)
    ? { x: item.x, y: item.y, width: height, height: width }
    : { x: item.x, y: item.y, width, height };
}

export const findItem = (layout, id) => layout.items.find((it) => it.id === id) ?? null;

// The top-left stud that keeps an area of w × h inside the layout (rule 89),
// as near to (x, y) as possible.
function clampInto(layout, x, y, w, h) {
  return {
    x: Math.max(1, Math.min(layout.width - w + 1, x)),
    y: Math.max(1, Math.min(layout.height - h + 1, y)),
  };
}

const fits = (layout, w, h) => w <= layout.width && h <= layout.height;

function replaceItem(layout, id, change) {
  return { ...layout, items: layout.items.map((it) => (it.id === id ? { ...it, ...change } : it)) };
}

// Moves an item to (x, y), kept inside the layout. An item too big for the
// layout (its module grew elsewhere) can't be moved.
export function moveItem(layout, library, id, x, y) {
  const it = findItem(layout, id);
  if (!it) return layout;
  const fp = footprint(it, library);
  if (!fits(layout, fp.width, fp.height)) return layout;
  const to = clampInto(layout, x, y, fp.width, fp.height);
  if (to.x === it.x && to.y === it.y) return layout;
  return replaceItem(layout, id, to);
}

// Turns an item 90° clockwise around its middle, kept inside the layout. If
// it wouldn't fit turned, nothing changes.
export function rotateItem(layout, library, id) {
  const it = findItem(layout, id);
  if (!it) return layout;
  const fp = footprint(it, library);
  const w = fp.height;
  const h = fp.width;
  if (!fits(layout, w, h)) return layout;
  const to = clampInto(layout,
    Math.round(fp.x + (fp.width - w) / 2),
    Math.round(fp.y + (fp.height - h) / 2), w, h);
  return replaceItem(layout, id, { ...to, rotation: (it.rotation + 90) % 360 });
}

export function removeItem(layout, id) {
  return { ...layout, items: layout.items.filter((it) => it.id !== id) };
}

// Drawing order (US-7.6): the last item lies on top.
export function reorderItem(layout, id, how) {
  const i = layout.items.findIndex((it) => it.id === id);
  if (i < 0) return layout;
  const items = layout.items.slice();
  const [it] = items.splice(i, 1);
  if (how === 'top') items.push(it);
  else items.unshift(it);
  return { ...layout, items };
}

// Adds a module or layout with its middle at stud (cx, cy), inside the layout
// and on top of the others (US-7.3). Returns { layout, id }, or { layout,
// id: null, tooBig: true } when it can't fit.
export function addItem(layout, library, { kind, ref }, cx, cy) {
  if (layout.items.length >= MAX_ITEMS) return { layout, id: null, full: true };
  const item = { id: newId(), kind, ref, x: 1, y: 1, rotation: 0 };
  const fp = footprint(item, library);
  if (!fits(layout, fp.width, fp.height)) return { layout, id: null, tooBig: true };
  const to = clampInto(layout, Math.round(cx - fp.width / 2) + 1, Math.round(cy - fp.height / 2) + 1, fp.width, fp.height);
  return { layout: { ...layout, items: [...layout.items, { ...item, ...to }] }, id: item.id };
}

// Copies an item onto the top of the list, with the same rotation, right
// next to it: the first free place to its right, below, left or above that
// lies inside the layout; with no free place, as near to its right as fits
// (it then overlaps and is highlighted, rule 89). Returns { layout, id }, or
// { layout, id: null, full: true } at the item limit.
export function duplicateItem(layout, library, id) {
  const it = findItem(layout, id);
  if (!it) return { layout, id: null };
  if (layout.items.length >= MAX_ITEMS) return { layout, id: null, full: true };
  const fp = footprint(it, library);
  const others = layout.items.map((o) => footprint(o, library));
  const free = (x, y) => x >= 1 && y >= 1 && x + fp.width - 1 <= layout.width && y + fp.height - 1 <= layout.height
    && !others.some((o) => x < o.x + o.width && o.x < x + fp.width && y < o.y + o.height && o.y < y + fp.height);
  const spots = [[fp.x + fp.width, fp.y], [fp.x, fp.y + fp.height], [fp.x - fp.width, fp.y], [fp.x, fp.y - fp.height]];
  const [x, y] = spots.find(([sx, sy]) => free(sx, sy)) ?? spots[0];
  const to = clampInto(layout, x, y, fp.width, fp.height);
  const copy = { ...it, id: newId(), notes: 0, ...to }; // Duplicate doesn't copy notes (US-7.6)
  return { layout: { ...layout, items: [...layout.items, copy] }, id: copy.id };
}

// The topmost item covering stud (x, y), or null.
export function topItemAt(layout, library, x, y) {
  for (let i = layout.items.length - 1; i >= 0; i--) {
    const fp = footprint(layout.items[i], library);
    if (x >= fp.x && x < fp.x + fp.width && y >= fp.y && y < fp.y + fp.height) return layout.items[i].id;
  }
  return null;
}

// What's wrong with each item (US-7.5): it overlaps another, sticks out of
// the layout, or places something not available. Map of item id →
// { overlaps, outside, unavailable }; items without problems aren't in it.
export function problems(layout, library) {
  const out = new Map();
  const mark = (id, key) => out.set(id, { ...(out.get(id) ?? {}), [key]: true });
  const fps = layout.items.map((it) => footprint(it, library));
  // Sorted by left edge, so each item is compared only with those that can reach it.
  const order = fps.map((_, i) => i).sort((a, b) => fps[a].x - fps[b].x);
  for (let k = 0; k < order.length; k++) {
    const a = fps[order[k]];
    for (let j = k + 1; j < order.length; j++) {
      const b = fps[order[j]];
      if (b.x >= a.x + a.width) break;
      if (b.y < a.y + a.height && a.y < b.y + b.height) {
        mark(layout.items[order[k]].id, 'overlaps');
        mark(layout.items[order[j]].id, 'overlaps');
      }
    }
  }
  layout.items.forEach((it, i) => {
    const fp = fps[i];
    if (fp.x < 1 || fp.y < 1 || fp.x + fp.width - 1 > layout.width || fp.y + fp.height - 1 > layout.height) mark(it.id, 'outside');
    if (!placed(it, library).available) mark(it.id, 'unavailable');
  });
  const use = copyUse(layout, library);
  for (const it of layout.items) {
    const u = use.get(it.ref);
    if (u && u.placed > u.copies) out.set(it.id, { ...(out.get(it.id) ?? {}), tooMany: u });
  }
  return out;
}

// Copies (rule 94): how often the layout places each module or layout
// directly – not what nested layouts contain – against how many copies its
// owner has: ref → { placed, copies }. Only things whose count the viewer may
// see (their own) are counted.
export function copyUse(layout, library) {
  const use = new Map();
  for (const it of layout.items) {
    const { thing } = placed(it, library);
    if (thing?.copies == null) continue;
    const u = use.get(it.ref) ?? { placed: 0, copies: thing.copies };
    u.placed++;
    use.set(it.ref, u);
  }
  return use;
}

// The smallest size the layout can have without leaving any item outside
// (rule 88): nothing is trimmed or removed when a layout is made smaller.
export function contentSize(layout, library) {
  let width = 1;
  let height = 1;
  for (const it of layout.items) {
    const fp = footprint(it, library);
    width = Math.max(width, fp.x + fp.width - 1);
    height = Math.max(height, fp.y + fp.height - 1);
  }
  return { width: Math.min(width, LAYOUT_SIZE_MAX), height: Math.min(height, LAYOUT_SIZE_MAX) };
}

// Whether the library shows that layout `ref` contains layout `id` somewhere
// inside it, or is it (rule 87). Layouts the viewer can't see aren't in the
// library, so the server has the last word.
export function contains(library, ref, id, seen = new Set()) {
  if (ref === id) return true;
  if (seen.has(ref)) return false;
  seen.add(ref);
  const l = library.layouts?.[ref];
  return !!l && l.items.some((it) => it.kind === 'layout' && contains(library, it.ref, id, seen));
}

// Adds what another answer's library holds to this one.
export function mergeLibrary(a, b) {
  return {
    modules: { ...a.modules, ...b?.modules },
    layouts: { ...a.layouts, ...b?.layouts },
    unavailable: { ...a.unavailable, ...b?.unavailable },
  };
}

export const emptyLibrary = () => ({ modules: {}, layouts: {}, unavailable: {} });
