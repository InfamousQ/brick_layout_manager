// Pure functions on modules and their plates (tech/02). Nothing here touches
// the DOM, and nothing changes its input: every function returns new objects,
// so whole modules can go on the undo stack.
//
// A module is { width, height, plates, ... }. Plates are in drawing
// order: index 0 is at the bottom, the last one is drawn on top (rule 2).
// Positions are the top-left stud counted from 1 (rule 10). In the editor each
// plate also has an `id`, which is never sent to the server.

let lastId = 0;
export const newPlateId = () => `r${++lastId}`;

export const clamp = (v, lo, hi) => Math.max(lo, Math.min(hi, v));

// Gives every plate an editor id.
export function withIds(module) {
  return { ...module, plates: module.plates.map((r) => ({ ...r, id: newPlateId() })) };
}

// The module as the API saves it: no editor ids, notes only when set.
export function toSaved(module) {
  return {
    name: module.name,
    width: module.width,
    height: module.height,
    description: module.description ?? '',
    projectUrl: module.projectUrl ?? '',
    baseStuds: module.baseStuds !== false,
    plates: module.plates.map(({ x, y, width, height, colour, studs, note }) => {
      const p = { x, y, width, height, colour, studs: studs !== false };
      return note ? { ...p, note } : p;
    }),
  };
}

export const findPlate = (module, id) => module.plates.find((r) => r.id === id) ?? null;
const indexOf = (module, id) => module.plates.findIndex((r) => r.id === id);

function replacePlate(module, id, fn) {
  return { ...module, plates: module.plates.map((r) => (r.id === id ? fn(r) : r)) };
}

// The plate between two opposite corner studs, in any order (US-3.1).
// The same stud twice gives 1 × 1 (rule 13).
export function plateFromCorners(a, b) {
  const x = Math.min(a.x, b.x);
  const y = Math.min(a.y, b.y);
  return { x, y, width: Math.abs(a.x - b.x) + 1, height: Math.abs(a.y - b.y) + 1 };
}

// Keeps a plate inside the module and at least 1 × 1 (rule 34).
export function clampPlate(r, width, height) {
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

// Adds a plate on top of the list (US-3.1). Returns { module, id }.
export function addPlate(module, plate) {
  const id = newPlateId();
  const r = clampPlate({ note: '', studs: true, ...plate, id }, module.width, module.height);
  return { module: { ...module, plates: [...module.plates, r] }, id };
}

// Sets one value from the plate's fields (US-3.5). Position keeps the
// size and stays inside; size keeps the position and stays inside.
export function setPlateValue(module, id, key, value) {
  const n = Math.round(Number(value));
  if (!Number.isFinite(n)) return module;
  const { width: W, height: H } = module;
  return replacePlate(module, id, (r) => {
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

export function setPlateColour(module, id, colour) {
  return replacePlate(module, id, (r) => ({ ...r, colour }));
}

export function setPlateNote(module, id, note) {
  return replacePlate(module, id, (r) => ({ ...r, note }));
}

// Turns a plate's studs on or off (rule 82).
export function setPlateStuds(module, id, studs) {
  return replacePlate(module, id, (r) => ({ ...r, studs }));
}

// Moves the whole plate so its top-left stud is at (x, y), kept inside.
export function movePlateTo(module, id, x, y) {
  return replacePlate(module, id, (r) => ({
    ...r,
    x: clamp(x, 1, module.width - r.width + 1),
    y: clamp(y, 1, module.height - r.height + 1),
  }));
}

// Moves one corner ('tl', 'tr', 'bl', 'br') to a stud; the opposite corner
// stays. Moving past the opposite corner swaps them (US-3.5).
export function moveCorner(module, id, corner, stud) {
  return replacePlate(module, id, (r) => {
    const x2 = r.x + r.width - 1;
    const y2 = r.y + r.height - 1;
    const fixed = {
      tl: { x: x2, y: y2 },
      tr: { x: r.x, y: y2 },
      bl: { x: x2, y: r.y },
      br: { x: r.x, y: r.y },
    }[corner];
    const s = { x: clamp(stud.x, 1, module.width), y: clamp(stud.y, 1, module.height) };
    return { ...r, ...plateFromCorners(fixed, s) };
  });
}

// Changes the drawing order (US-3.6): 'top', 'up', 'down' or 'bottom'.
export function reorder(module, id, how) {
  const list = [...module.plates];
  const i = indexOf(module, id);
  if (i < 0) return module;
  const [r] = list.splice(i, 1);
  const j = { top: list.length, up: Math.min(list.length, i + 1), down: Math.max(0, i - 1), bottom: 0 }[how] ?? i;
  list.splice(j, 0, r);
  return { ...module, plates: list };
}

export function removePlate(module, id) {
  return { ...module, plates: module.plates.filter((r) => r.id !== id) };
}

// Copies a plate onto the top of the list, one stud right and down when
// there's room (US-3.7). Returns { module, id }.
export function duplicatePlate(module, id) {
  const r = findPlate(module, id);
  if (!r) return { module, id: null };
  const copy = {
    ...r,
    x: r.x + r.width <= module.width ? r.x + 1 : r.x,
    y: r.y + r.height <= module.height ? r.y + 1 : r.y,
  };
  return addPlate(module, copy);
}

// What making the module width × height would do (rule 33).
export function resizeEffect(module, width, height) {
  let trimmed = 0;
  let removed = 0;
  for (const r of module.plates) {
    if (r.x > width || r.y > height) removed++;
    else if (r.x + r.width - 1 > width || r.y + r.height - 1 > height) trimmed++;
  }
  return { trimmed, removed };
}

// Changes the module size (rule 9): plates are trimmed to the new edge
// and those left completely outside are removed.
export function resize(module, width, height) {
  const plates = module.plates
    .filter((r) => r.x <= width && r.y <= height)
    .map((r) => ({
      ...r,
      width: Math.min(r.width, width - r.x + 1),
      height: Math.min(r.height, height - r.y + 1),
    }));
  return { ...module, width, height, plates };
}

// "2 plates will be trimmed, 1 removed" (ui/02), or '' when nothing changes.
export function describeResize({ trimmed, removed }) {
  const parts = [];
  if (trimmed) parts.push(`${trimmed} ${trimmed === 1 ? 'plate' : 'plates'} will be trimmed`);
  if (removed) parts.push(trimmed ? `${removed} removed` : `${removed} ${removed === 1 ? 'plate' : 'plates'} will be removed`);
  return parts.join(', ');
}

// The topmost plate covering a stud (US-3.4), or null.
export function topPlateAt(module, x, y) {
  for (let i = module.plates.length - 1; i >= 0; i--) {
    const r = module.plates[i];
    if (x >= r.x && x < r.x + r.width && y >= r.y && y < r.y + r.height) return r.id;
  }
  return null;
}

// "8×6 at 5,3" – width×height at X,Y (ui/02).
export const plateSummary = (r) => `${r.width}×${r.height} at ${r.x},${r.y}${r.studs === false ? ' · no studs' : ''}`;
