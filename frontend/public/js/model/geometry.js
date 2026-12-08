// Stud ↔ screen conversion for the editor's grid (tech/02).
//
// A view is { scale, ox, oy }: CSS pixels per stud, and where the module's
// top-left corner is on the canvas (CSS pixels). Stud (1, 1) covers
// [ox, ox + scale) × [oy, oy + scale).

export const MAX_SCALE = 64;

// The view that shows the whole module (or layout), centred, with some
// padding, but no smaller than minScale CSS px per stud.
export function fitView(width, height, canvasW, canvasH, pad = 12, minScale = 0.5) {
  const scale = Math.max(minScale, Math.min((canvasW - 2 * pad) / width, (canvasH - 2 * pad) / height));
  return {
    scale,
    ox: (canvasW - width * scale) / 2,
    oy: (canvasH - height * scale) / 2,
  };
}

// The stud under a canvas point, counted from 1, or null outside the module.
export function studAt(view, px, py, width, height) {
  const x = Math.floor((px - view.ox) / view.scale) + 1;
  const y = Math.floor((py - view.oy) / view.scale) + 1;
  if (x < 1 || y < 1 || x > width || y > height) return null;
  return { x, y };
}

// Like studAt, but a point outside snaps to the nearest edge stud.
export function nearestStud(view, px, py, width, height) {
  const x = Math.floor((px - view.ox) / view.scale) + 1;
  const y = Math.floor((py - view.oy) / view.scale) + 1;
  return { x: Math.max(1, Math.min(width, x)), y: Math.max(1, Math.min(height, y)) };
}

// Canvas position of a stud boundary: gx = 0 is the module's left edge.
export const toPx = (view, gx, gy) => ({ x: view.ox + gx * view.scale, y: view.oy + gy * view.scale });

// The four corner points of a plate, for its handles.
export function cornerPoints(view, r) {
  const l = view.ox + (r.x - 1) * view.scale;
  const t = view.oy + (r.y - 1) * view.scale;
  const rr = l + r.width * view.scale;
  const b = t + r.height * view.scale;
  return { tl: { x: l, y: t }, tr: { x: rr, y: t }, bl: { x: l, y: b }, br: { x: rr, y: b } };
}

// Zooms by `factor` keeping the canvas point (px, py) in place.
export function zoomAt(view, factor, px, py, minScale) {
  const scale = Math.max(minScale, Math.min(MAX_SCALE, view.scale * factor));
  const k = scale / view.scale;
  return { scale, ox: px - (px - view.ox) * k, oy: py - (py - view.oy) * k };
}

// Keeps at least part of the module on screen after panning.
export function clampPan(view, width, height, canvasW, canvasH, keep = 48) {
  const w = width * view.scale;
  const h = height * view.scale;
  return {
    ...view,
    ox: Math.max(keep - w, Math.min(canvasW - keep, view.ox)),
    oy: Math.max(keep - h, Math.min(canvasH - keep, view.oy)),
  };
}

// How many studs apart the ruler labels are: every stud when there's room,
// otherwise every 2, 4, 8… (ui/02).
export function rulerStep(scale, minGap = 22) {
  for (const step of [1, 2, 4, 8, 16, 32, 64]) {
    if (step * scale >= minGap) return step;
  }
  return 128;
}
