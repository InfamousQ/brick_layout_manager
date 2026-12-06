// Pure functions on modules and their rectangles (tech/02). Nothing here
// touches the DOM, and nothing changes its input: every function returns new
// objects, so whole modules can go on the undo stack.
//
// A module is { width, height, rectangles, ... }. Rectangles are in drawing
// order: index 0 is at the bottom, the last one is drawn on top (rule 2).
// Positions are the top-left stud counted from 1 (rule 10). In the editor each
// rectangle also has an `id`, which is never sent to the server.

let lastId = 0;
export const newRectId = () => `r${++lastId}`;

export const clamp = (v, lo, hi) => Math.max(lo, Math.min(hi, v));

// Gives every rectangle an editor id.
export function withIds(module) {
  return { ...module, rectangles: module.rectangles.map((r) => ({ ...r, id: newRectId() })) };
}

// The module as the API saves it: no editor ids, notes only when set.
export function toSaved(module) {
  return {
    name: module.name,
    width: module.width,
    height: module.height,
    description: module.description ?? '',
    projectUrl: module.projectUrl ?? '',
    rectangles: module.rectangles.map(({ x, y, width, height, colour, note }) =>
      (note ? { x, y, width, height, colour, note } : { x, y, width, height, colour })),
  };
}

export const findRect = (module, id) => module.rectangles.find((r) => r.id === id) ?? null;
const indexOf = (module, id) => module.rectangles.findIndex((r) => r.id === id);

function replaceRect(module, id, fn) {
  return { ...module, rectangles: module.rectangles.map((r) => (r.id === id ? fn(r) : r)) };
}

// The rectangle between two opposite corner studs, in any order (US-3.1).
// The same stud twice gives 1 × 1 (rule 13).
export function rectFromCorners(a, b) {
  const x = Math.min(a.x, b.x);
  const y = Math.min(a.y, b.y);
  return { x, y, width: Math.abs(a.x - b.x) + 1, height: Math.abs(a.y - b.y) + 1 };
}

// Keeps a rectangle inside the module and at least 1 × 1 (rule 34).
export function clampRect(r, width, height) {
  const x = clamp(r.x, 1, width);
  const y = clamp(r.y, 1, height);
  return {
    ...r,
    x,
    y,
    width: clamp(r.width, 1, width - x + 1),
    height: clamp(r.height, 1, height - y + 1),
  };
}

// Adds a rectangle on top of the list (US-3.1). Returns { module, id }.
export function addRect(module, rect) {
  const id = newRectId();
  const r = clampRect({ note: '', ...rect, id }, module.width, module.height);
  return { module: { ...module, rectangles: [...module.rectangles, r] }, id };
}

// Sets one value from the rectangle's fields (US-3.5). Position keeps the
// size and stays inside; size keeps the position and stays inside.
export function setRectValue(module, id, key, value) {
  const n = Math.round(Number(value));
  if (!Number.isFinite(n)) return module;
  const { width: W, height: H } = module;
  return replaceRect(module, id, (r) => {
    switch (key) {
      case 'x': return { ...r, x: clamp(n, 1, W - r.width + 1) };
      case 'y': return { ...r, y: clamp(n, 1, H - r.height + 1) };
      case 'width': return { ...r, width: clamp(n, 1, W - r.x + 1) };
      case 'height': return { ...r, height: clamp(n, 1, H - r.y + 1) };
      default: return r;
    }
  });
}

// The allowed range of each value, for the steppers.
export function valueRange(module, r, key) {
  switch (key) {
    case 'x': return [1, module.width - r.width + 1];
    case 'y': return [1, module.height - r.height + 1];
    case 'width': return [1, module.width - r.x + 1];
    case 'height': return [1, module.height - r.y + 1];
  }
  return [1, 1];
}

export function setRectColour(module, id, colour) {
  return replaceRect(module, id, (r) => ({ ...r, colour }));
}

export function setRectNote(module, id, note) {
  return replaceRect(module, id, (r) => ({ ...r, note }));
}

// Moves the whole rectangle so its top-left stud is at (x, y), kept inside.
export function moveRectTo(module, id, x, y) {
  return replaceRect(module, id, (r) => ({
    ...r,
    x: clamp(x, 1, module.width - r.width + 1),
    y: clamp(y, 1, module.height - r.height + 1),
  }));
}

// Moves one corner ('tl', 'tr', 'bl', 'br') to a stud; the opposite corner
// stays. Moving past the opposite corner swaps them (US-3.5).
export function moveCorner(module, id, corner, stud) {
  return replaceRect(module, id, (r) => {
    const x2 = r.x + r.width - 1;
    const y2 = r.y + r.height - 1;
    const fixed = {
      tl: { x: x2, y: y2 },
      tr: { x: r.x, y: y2 },
      bl: { x: x2, y: r.y },
      br: { x: r.x, y: r.y },
    }[corner];
    const s = { x: clamp(stud.x, 1, module.width), y: clamp(stud.y, 1, module.height) };
    return { ...r, ...rectFromCorners(fixed, s) };
  });
}

// Changes the drawing order (US-3.6): 'top', 'up', 'down' or 'bottom'.
export function reorder(module, id, how) {
  const list = [...module.rectangles];
  const i = indexOf(module, id);
  if (i < 0) return module;
  const [r] = list.splice(i, 1);
  const j = { top: list.length, up: Math.min(list.length, i + 1), down: Math.max(0, i - 1), bottom: 0 }[how] ?? i;
  list.splice(j, 0, r);
  return { ...module, rectangles: list };
}

export function removeRect(module, id) {
  return { ...module, rectangles: module.rectangles.filter((r) => r.id !== id) };
}

// Copies a rectangle onto the top of the list, one stud right and down when
// there's room (US-3.7). Returns { module, id }.
export function duplicateRect(module, id) {
  const r = findRect(module, id);
  if (!r) return { module, id: null };
  const copy = {
    ...r,
    x: r.x + r.width <= module.width ? r.x + 1 : r.x,
    y: r.y + r.height <= module.height ? r.y + 1 : r.y,
  };
  return addRect(module, copy);
}

// What making the module width × height would do (rule 33).
export function resizeEffect(module, width, height) {
  let trimmed = 0;
  let removed = 0;
  for (const r of module.rectangles) {
    if (r.x > width || r.y > height) removed++;
    else if (r.x + r.width - 1 > width || r.y + r.height - 1 > height) trimmed++;
  }
  return { trimmed, removed };
}

// Changes the module size (rule 9): rectangles are trimmed to the new edge
// and those left completely outside are removed.
export function resize(module, width, height) {
  const rectangles = module.rectangles
    .filter((r) => r.x <= width && r.y <= height)
    .map((r) => ({
      ...r,
      width: Math.min(r.width, width - r.x + 1),
      height: Math.min(r.height, height - r.y + 1),
    }));
  return { ...module, width, height, rectangles };
}

// "2 rectangles will be trimmed, 1 removed" (ui/02), or '' when nothing changes.
export function describeResize({ trimmed, removed }) {
  const parts = [];
  if (trimmed) parts.push(`${trimmed} ${trimmed === 1 ? 'rectangle' : 'rectangles'} will be trimmed`);
  if (removed) parts.push(trimmed ? `${removed} removed` : `${removed} ${removed === 1 ? 'rectangle' : 'rectangles'} will be removed`);
  return parts.join(', ');
}

// The topmost rectangle covering a stud (US-3.4), or null.
export function topRectAt(module, x, y) {
  for (let i = module.rectangles.length - 1; i >= 0; i--) {
    const r = module.rectangles[i];
    if (x >= r.x && x < r.x + r.width && y >= r.y && y < r.y + r.height) return r.id;
  }
  return null;
}

// "8×6 at 5,3" – width×height at X,Y (ui/02).
export const rectSummary = (r) => `${r.width}×${r.height} at ${r.x},${r.y}`;
