// Draws layouts (ui/01, tech/02): the layout's light surface without studs,
// then each item in drawing order – a module like every other module picture
// (black base, plates with edges, studs; no notes), turned as placed; a
// nested layout with everything in it, on a darker surface with an outline;
// a grey, hatched "Not available" placeholder for what the viewer may not
// see (rule 91). Everything is vector drawing at the current zoom.
//
// layoutCanvas() is the picture used in My layouts and the layout view.

import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { EMPTY_HEX } from '../model/colours.js';
import { footprint, placed } from '../model/layout.js';
import { drawPlates } from './plates.js';
import { drawStuds, studMask } from './studs.js';

export const SURFACE = '#FFFFFF';
const NESTED_SURFACE = 'rgba(27, 42, 52, 0.07)';
const NESTED_LINE = 'rgba(27, 42, 52, 0.45)';
const PLACEHOLDER = '#C9CBCF';
const MAX_DEPTH = 16; // layouts can't loop (rule 87); this only guards the drawing

// Moves the context to an item's top-left corner (px, py in CSS px) and turns
// it, so that what it places can be drawn from (0, 0) unturned. w and h are
// its unturned size in studs.
function placeAt(ctx, px, py, w, h, rotation, sc) {
  switch (rotation) {
    case 90:
      ctx.translate(px + h * sc, py);
      ctx.rotate(Math.PI / 2);
      break;
    case 180:
      ctx.translate(px + w * sc, py + h * sc);
      ctx.rotate(Math.PI);
      break;
    case 270:
      ctx.translate(px, py + w * sc);
      ctx.rotate(-Math.PI / 2);
      break;
    default:
      ctx.translate(px, py);
  }
}

// A module at (0, 0): the black base, its plates, its studs (ui/01).
function drawModule(ctx, m, sc, dpr) {
  ctx.fillStyle = EMPTY_HEX;
  ctx.fillRect(0, 0, m.width * sc, m.height * sc);
  drawPlates(ctx, m.plates, { ox: 0, oy: 0, scale: sc, dpr });
  drawStuds(ctx, { ox: 0, oy: 0, scale: sc, x0: 0, x1: m.width, y0: 0, y1: m.height, mask: studMask(m), cols: m.width });
}

function drawPlaceholder(ctx, w, h, sc, name) {
  const W = w * sc;
  const H = h * sc;
  ctx.fillStyle = PLACEHOLDER;
  ctx.fillRect(0, 0, W, H);
  ctx.save();
  ctx.beginPath();
  ctx.rect(0, 0, W, H);
  ctx.clip();
  ctx.strokeStyle = 'rgba(0, 0, 0, 0.14)';
  ctx.lineWidth = 1;
  ctx.beginPath();
  const gap = Math.max(6, sc * 2);
  for (let d = -H; d < W; d += gap) {
    ctx.moveTo(d, H);
    ctx.lineTo(d + H, 0);
  }
  ctx.stroke();
  if (W > 60 && H > 18) {
    ctx.fillStyle = '#3D4146';
    ctx.font = '600 12px system-ui, sans-serif';
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    const lines = [t('layouts.notAvailable'), ...(name && H > 36 ? [name] : [])];
    lines.forEach((line, i) => ctx.fillText(line, W / 2, H / 2 + (i - (lines.length - 1) / 2) * 16, W - 8));
  }
  ctx.restore();
}

// Draws the items of `layout` with its top-left stud corner at (ox, oy).
// clip (CSS px, untransformed) skips items off screen; only used at the top
// level, where nothing is turned.
export function drawItems(ctx, layout, library, { ox, oy, scale: sc, dpr = 1, clip = null, depth = 0 }) {
  const snap = (v) => Math.round(v * dpr) / dpr;
  for (const it of layout.items) {
    const fp = footprint(it, library);
    const px = snap(ox + (fp.x - 1) * sc);
    const py = snap(oy + (fp.y - 1) * sc);
    if (clip && (px > clip.x + clip.w || py > clip.y + clip.h || px + fp.width * sc < clip.x || py + fp.height * sc < clip.y)) continue;
    const p = placed(it, library);
    ctx.save();
    placeAt(ctx, px, py, p.width, p.height, it.rotation, sc);
    if (!p.available) {
      drawPlaceholder(ctx, p.width, p.height, sc, p.name);
    } else if (it.kind === 'module') {
      drawModule(ctx, p.thing, sc, dpr);
    } else {
      ctx.fillStyle = NESTED_SURFACE;
      ctx.fillRect(0, 0, p.width * sc, p.height * sc);
      if (depth < MAX_DEPTH) drawItems(ctx, p.thing, library, { ox: 0, oy: 0, scale: sc, dpr, depth: depth + 1 });
      ctx.strokeStyle = NESTED_LINE;
      ctx.lineWidth = 1;
      ctx.setLineDash([]);
      ctx.strokeRect(0.5, 0.5, p.width * sc - 1, p.height * sc - 1);
    }
    ctx.restore();
  }
}

// The picture of a layout (My layouts, the layout view): the whole layout as
// large as fits, centred; transparent around it. Redrawn when its box
// changes size.
export function layoutCanvas(layout, library) {
  const canvas = h('canvas', {
    class: 'module',
    role: 'img',
    'aria-label': `${layout.name}, ${t('size.studs', { width: layout.width, height: layout.height })}`,
  });
  let drawn = '';
  const observer = new ResizeObserver(() => {
    const w = canvas.clientWidth;
    const hgt = canvas.clientHeight;
    const dpr = window.devicePixelRatio || 1;
    const key = `${w}×${hgt}@${dpr}`;
    if (!w || !hgt || key === drawn) return;
    drawn = key;
    canvas.width = Math.round(w * dpr);
    canvas.height = Math.round(hgt * dpr);
    const ctx = canvas.getContext('2d');
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    const scale = Math.min(w / layout.width, hgt / layout.height);
    const ox = (w - layout.width * scale) / 2;
    const oy = (hgt - layout.height * scale) / 2;
    ctx.fillStyle = SURFACE;
    ctx.fillRect(ox, oy, layout.width * scale, layout.height * scale);
    ctx.strokeStyle = 'rgba(27, 42, 52, 0.18)';
    ctx.lineWidth = 1;
    ctx.strokeRect(ox + 0.5, oy + 0.5, layout.width * scale - 1, layout.height * scale - 1);
    drawItems(ctx, layout, library, { ox, oy, scale, dpr });
  });
  observer.observe(canvas);
  return canvas;
}
