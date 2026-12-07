// LEGO studs drawn over a module (ui/01), the same in the editor and in every
// other module drawing. Plates and the base can be without studs (rules 82,
// 83). Studs belong to the module only: never to the area around it, a page
// background or a layout's background.

// Below this many CSS pixels per stud the studs are too small to read, so
// none are drawn.
export const MIN_STUD_PX = 4;

// Which studs show (rules 82, 83): a stud is drawn where the topmost plate
// has studs, or, where no plate covers the module, when the base has them.
// Returns null when every stud shows, otherwise one byte per stud (row by
// row, 1 = stud). Cached per plate list, so redrawing the same module is cheap.
const maskCache = new WeakMap();
export function studMask(m) {
  const base = m.baseStuds !== false;
  if (base && m.plates.every((p) => p.studs !== false)) return null;
  const hit = maskCache.get(m.plates);
  if (hit && hit.base === base && hit.w === m.width && hit.h === m.height) return hit.mask;
  const mask = new Uint8Array(m.width * m.height).fill(base ? 1 : 0);
  for (const p of m.plates) { // in drawing order, so the topmost plate wins
    const v = p.studs !== false ? 1 : 0;
    const xEnd = Math.min(m.width, p.x - 1 + p.width);
    const yEnd = Math.min(m.height, p.y - 1 + p.height);
    for (let gy = Math.max(0, p.y - 1); gy < yEnd; gy++) mask.fill(v, gy * m.width + Math.max(0, p.x - 1), gy * m.width + xEnd);
  }
  maskCache.set(m.plates, { base, w: m.width, h: m.height, mask });
  return mask;
}

// One stud per grid cell gx ∈ [x0, x1), gy ∈ [y0, y1), where cell (0, 0) is the
// module's top-left stud at canvas point (ox, oy) and a stud is `scale` canvas
// units wide. `px` is CSS pixels per canvas unit (1 when the context is
// already scaled to CSS pixels). With a `mask` from studMask (a row is `cols`
// studs long), only the studs it marks are drawn.
export function drawStuds(ctx, { ox, oy, scale, x0, x1, y0, y1, px = 1, mask = null, cols = 0 }) {
  if (scale * px < MIN_STUD_PX) return;
  const r = scale * 0.3;
  ctx.save();
  ctx.fillStyle = 'rgba(255, 255, 255, 0.10)';
  ctx.strokeStyle = 'rgba(0, 0, 0, 0.18)';
  ctx.lineWidth = Math.min(1, (scale * px) / 18) / px; // a 1 px edge on large studs, thinner on small ones
  ctx.beginPath();
  for (let gy = y0; gy < y1; gy++) {
    for (let gx = x0; gx < x1; gx++) {
      if (mask && !mask[gy * cols + gx]) continue;
      const cx = ox + (gx + 0.5) * scale;
      const cy = oy + (gy + 0.5) * scale;
      ctx.moveTo(cx + r, cy);
      ctx.arc(cx, cy, r, 0, Math.PI * 2);
    }
  }
  ctx.fill();
  ctx.stroke();
  ctx.restore();
}
