// Draws a module: black background, then the rectangles in drawing order
// (first = bottom, tech/03), then the studs on top – the same studs as the
// editor (ui/01). Used for thumbnails, the module view and the front page.
// Notes are never drawn – and the gallery's data doesn't contain them (rule 4).
//
// The canvas fills the box CSS gives it and draws the module as large as fits,
// centred, at the screen's real resolution; it redraws when the box changes
// size. Around the module it stays transparent, so the box's own background
// shows there – studs are on the module only.

import { h } from '../core/dom.js';
import { colourHex, EMPTY_HEX } from '../model/colours.js';
import { drawStuds } from './studs.js';

export function moduleCanvas(module) {
  const canvas = h('canvas', {
    class: 'module',
    role: 'img',
    'aria-label': `${module.name}, ${module.width} × ${module.height} studs`,
  });
  let drawn = '';
  const observer = new ResizeObserver(() => {
    const w = canvas.clientWidth;
    const hgt = canvas.clientHeight;
    const dpr = window.devicePixelRatio || 1;
    const key = `${w}×${hgt}@${dpr}`;
    if (!w || !hgt || key === drawn) return;
    drawn = key;
    paint(canvas, module, w, hgt, dpr);
  });
  observer.observe(canvas);
  return canvas;
}

function paint(canvas, m, w, hgt, dpr) {
  canvas.width = Math.round(w * dpr);
  canvas.height = Math.round(hgt * dpr);
  const ctx = canvas.getContext('2d');
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);

  const scale = Math.min(w / m.width, hgt / m.height); // CSS px per stud
  const ox = (w - m.width * scale) / 2;
  const oy = (hgt - m.height * scale) / 2;
  // Edges snapped to device pixels, so neighbouring rectangles meet without seams.
  const snapX = (gx) => Math.round((ox + gx * scale) * dpr) / dpr;
  const snapY = (gy) => Math.round((oy + gy * scale) * dpr) / dpr;
  const fill = (x, y, width, height) => {
    const l = snapX(x);
    const t = snapY(y);
    ctx.fillRect(l, t, snapX(x + width) - l, snapY(y + height) - t);
  };

  ctx.fillStyle = EMPTY_HEX;
  fill(0, 0, m.width, m.height);
  for (const r of m.rectangles) {
    ctx.fillStyle = colourHex(r.colour);
    fill(r.x - 1, r.y - 1, r.width, r.height); // studs are counted from 1 (rule 10)
  }
  drawStuds(ctx, { ox, oy, scale, x0: 0, x1: m.width, y0: 0, y1: m.height });
}
