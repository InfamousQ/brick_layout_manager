// LEGO studs drawn over a module (ui/01), the same in the editor and in every
// other module drawing. Studs belong to the module only: never to the area
// around it, a page background or a layout's background.

// Below this many CSS pixels per stud the studs are too small to read, so
// none are drawn.
export const MIN_STUD_PX = 4;

// One stud per grid cell gx ∈ [x0, x1), gy ∈ [y0, y1), where cell (0, 0) is the
// module's top-left stud at canvas point (ox, oy) and a stud is `scale` canvas
// units wide. `px` is CSS pixels per canvas unit (1 when the context is
// already scaled to CSS pixels).
export function drawStuds(ctx, { ox, oy, scale, x0, x1, y0, y1, px = 1 }) {
  if (scale * px < MIN_STUD_PX) return;
  const r = scale * 0.3;
  ctx.save();
  ctx.fillStyle = 'rgba(255, 255, 255, 0.10)';
  ctx.strokeStyle = 'rgba(0, 0, 0, 0.18)';
  ctx.lineWidth = Math.min(1, (scale * px) / 18) / px; // a 1 px edge on large studs, thinner on small ones
  ctx.beginPath();
  for (let gy = y0; gy < y1; gy++) {
    for (let gx = x0; gx < x1; gx++) {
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
