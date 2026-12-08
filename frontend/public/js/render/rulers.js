// The stud rulers along the top and left of a grid (ui/02), shared by the
// module editor and the layout editor. Studs are numbered from 1; labels
// are spaced by rulerStep so they never crowd. `mark` highlights the
// selected plate's or item's start and end.

import { rulerStep } from '../model/geometry.js';

const SELECT = '#E8740C';

// cv: the ruler canvas (already sized for dpr). length: its length in CSS px;
// thick: its thickness; offset: where stud 1 starts (CSS px); count: studs
// along it; mark: { start, size } in studs, or null.
export function drawRuler(cv, { horizontal, length, thick, offset, scale, count, dpr = 1, mark = null }) {
  const ctx = cv.getContext('2d');
  const step = rulerStep(scale);
  const label = (n) => n === 1 || n % step === 0;
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.fillStyle = '#FFFFFF';
  ctx.fillRect(0, 0, horizontal ? length : thick, horizontal ? thick : length);

  if (mark) {
    const a = offset + (mark.start - 1) * scale;
    const b = a + mark.size * scale;
    ctx.fillStyle = 'rgba(232, 116, 12, 0.18)';
    if (horizontal) ctx.fillRect(a, 0, b - a, thick);
    else ctx.fillRect(0, a, thick, b - a);
    ctx.fillStyle = SELECT;
    for (const p of [a, b]) {
      if (horizontal) ctx.fillRect(p - 1, 0, 2, thick);
      else ctx.fillRect(0, p - 1, thick, 2);
    }
  }

  ctx.fillStyle = '#5C6066';
  ctx.strokeStyle = '#C9CBCF';
  ctx.font = '10px system-ui, sans-serif';
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  const first = Math.max(1, Math.floor(-offset / scale));
  const last = Math.min(count, Math.ceil((length - offset) / scale) + 1);
  ctx.beginPath();
  for (let n = first; n <= last; n++) {
    const start = offset + (n - 1) * scale;
    if (scale >= 4 || n % step === 1) {
      const tick = n % 8 === 1 ? thick * 0.45 : thick * 0.25;
      if (horizontal) {
        ctx.moveTo(Math.round(start) + 0.5, thick);
        ctx.lineTo(Math.round(start) + 0.5, thick - tick);
      } else {
        ctx.moveTo(thick, Math.round(start) + 0.5);
        ctx.lineTo(thick - tick, Math.round(start) + 0.5);
      }
    }
    if (label(n)) {
      const mid = start + scale / 2;
      if (horizontal) ctx.fillText(String(n), mid, thick / 2 - 1);
      else ctx.fillText(String(n), thick / 2 - 2, mid);
    }
  }
  ctx.stroke();
  ctx.fillStyle = '#E3E4E6';
  if (horizontal) ctx.fillRect(0, thick - 1, length, 1);
  else ctx.fillRect(thick - 1, 0, 1, length);
}
