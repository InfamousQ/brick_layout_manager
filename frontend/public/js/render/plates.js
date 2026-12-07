// The module's plates in drawing order, each with a thin edge
// just inside its border (ui/01). A later plate covers the edges of the
// ones below it, so the drawing shows which plate lies on top. Used by the
// editor and by every other module drawing, like the studs.

import { colourHex } from '../model/colours.js';
import { MIN_STUD_PX } from './studs.js';

// Below this many CSS pixels per stud the edges would only be noise – the same
// limit as for studs.
export const MIN_EDGE_PX = MIN_STUD_PX;

// Fills the plates and draws their edges. The context draws in CSS pixels;
// stud (1, 1)'s top-left corner is at (ox, oy) and a stud is `scale` CSS px
// wide. Edges of neighbouring plates are snapped to device pixels (`dpr`)
// so they meet without seams. Plates outside `clip` (x, y, w, h in CSS px)
// are skipped.
export function drawPlates(ctx, plates, { ox, oy, scale, dpr = 1, clip = null }) {
  const snapX = (gx) => Math.round((ox + gx * scale) * dpr) / dpr;
  const snapY = (gy) => Math.round((oy + gy * scale) * dpr) / dpr;
  const edges = scale >= MIN_EDGE_PX;
  // About 1 CSS px on large studs, thinner on small ones, never under 1 device px.
  const lw = Math.max(1 / dpr, Math.round(Math.min(1, scale / 12) * dpr) / dpr);

  ctx.save();
  ctx.lineWidth = lw;
  for (const r of plates) {
    const l = snapX(r.x - 1); // studs are counted from 1 (rule 10)
    const t = snapY(r.y - 1);
    const w = snapX(r.x - 1 + r.width) - l;
    const h = snapY(r.y - 1 + r.height) - t;
    if (clip && (l > clip.x + clip.w || t > clip.y + clip.h || l + w < clip.x || t + h < clip.y)) continue;
    ctx.fillStyle = colourHex(r.colour);
    ctx.fillRect(l, t, w, h);
    if (edges) {
      ctx.strokeStyle = edgeColour(r.colour);
      ctx.strokeRect(l + lw / 2, t + lw / 2, w - lw, h - lw);
    }
  }
  ctx.restore();
}

// A dark edge on light and mid colours, a light one on very dark colours
// (Black plates lie on the black module and would otherwise vanish).
const edgeCache = new Map();
export function edgeColour(key) {
  let c = edgeCache.get(key);
  if (!c) {
    c = luminance(colourHex(key)) < 0.07 ? 'rgba(255, 255, 255, 0.30)' : 'rgba(0, 0, 0, 0.45)';
    edgeCache.set(key, c);
  }
  return c;
}

// Relative luminance of a #RRGGBB colour (WCAG).
function luminance(hex) {
  const lin = (i) => {
    const v = parseInt(hex.slice(i, i + 2), 16) / 255;
    return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * lin(1) + 0.7152 * lin(3) + 0.0722 * lin(5);
}
