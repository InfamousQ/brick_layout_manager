// The editor's grid (tech/02, ui/02): a canvas with stud rulers along the top
// and left, zoom buttons (– / + / fit), pinch zoom and two-finger pan on
// phones, wheel zoom and middle-button or Space-drag pan on desktop.
//
// The grid only turns pointer input into editor events:
//   onTap(info)              a tap or click without dragging
//   onDragStart(info) → bool a mouse drag began (the editor may refuse it)
//   onDragMove(info), onDragEnd(info)
// info is { stud, nearest, handle }: the stud under the pointer (null outside
// the module), the nearest stud inside it, and the corner handle of the
// selected rectangle under the pointer, if any.

import { h } from '../../core/dom.js';
import { colourHex, EMPTY_HEX } from '../../model/colours.js';
import { clampPan, cornerPoints, fitView, nearestStud, rulerStep, studAt, zoomAt } from '../../model/geometry.js';
import { findRect, rectFromCorners } from '../../model/module.js';
import { drawStuds } from '../../render/studs.js';
import { icon } from '../../ui/icons.js';

const RULER_TOP = 20;
const RULER_LEFT = 26;
const HANDLE_HIT = 22;     // 44 px touch targets at every zoom level (ui/01)
const TAP_SLOP_TOUCH = 10; // px a finger may move and still tap
const TAP_SLOP_MOUSE = 4;
const SELECT = '#E8740C';
const BACKDROP = '#ECEDEF';

export function createGrid({ getState, onTap, onDragStart, onDragMove, onDragEnd }) {
  const canvas = h('canvas', { class: 'grid-canvas' });
  const top = h('canvas', { class: 'ruler ruler-top', 'aria-hidden': 'true' });
  const left = h('canvas', { class: 'ruler ruler-left', 'aria-hidden': 'true' });
  const zoomOut = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Zoom out' }, icon('zoom-out', 20));
  const zoomIn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Zoom in' }, icon('zoom-in', 20));
  const fitBtn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Fit the whole module' }, icon('fit', 20));
  const el = h('div', { class: 'ed-grid' },
    h('div', { class: 'ruler-corner', 'aria-hidden': 'true' }),
    top,
    left,
    h('div', { class: 'grid-stage' }, canvas, h('div', { class: 'zoom-controls' }, zoomOut, zoomIn, fitBtn)),
  );
  canvas.setAttribute('role', 'img');

  let size = { w: 0, h: 0 };
  let view = { scale: 1, ox: 0, oy: 0 };
  let fitted = true;          // follow the container size until the user zooms or pans
  let lastDims = '';
  let hover = null;           // mouse position as info, for the drawing preview
  let bitmap = null;
  let bitmapKey = null;
  let frame = 0;
  let spaceDown = false;

  const shown = () => getState().preview ?? getState().module;

  // --- View ------------------------------------------------------------------

  function fitScale() {
    const m = shown();
    return fitView(m.width, m.height, size.w, size.h).scale;
  }
  const minScale = () => Math.min(fitScale() * 0.5, 2);

  function fit() {
    const m = shown();
    view = fitView(m.width, m.height, size.w, size.h);
    fitted = true;
    redraw();
  }

  function setView(next) {
    const m = shown();
    view = clampPan(next, m.width, m.height, size.w, size.h);
    fitted = false;
    redraw();
  }

  function zoomBy(factor, px = size.w / 2, py = size.h / 2) {
    setView(zoomAt(view, factor, px, py, minScale()));
  }

  zoomOut.addEventListener('click', () => zoomBy(1 / 1.5));
  zoomIn.addEventListener('click', () => zoomBy(1.5));
  fitBtn.addEventListener('click', fit);

  const resizeObserver = new ResizeObserver(() => {
    const r = canvas.getBoundingClientRect();
    size = { w: r.width, h: r.height };
    const dpr = window.devicePixelRatio || 1;
    canvas.width = Math.round(r.width * dpr);
    canvas.height = Math.round(r.height * dpr);
    top.width = Math.round(r.width * dpr);
    top.height = Math.round(RULER_TOP * dpr);
    left.width = Math.round(RULER_LEFT * dpr);
    left.height = Math.round(r.height * dpr);
    if (fitted) fit();
    else setView(view);
  });
  resizeObserver.observe(canvas);

  // --- Drawing -----------------------------------------------------------------

  function redraw() {
    if (!frame) frame = requestAnimationFrame(draw);
  }

  // The module at one pixel per stud, rebuilt only when its rectangles change.
  function moduleBitmap(m) {
    const key = m.rectangles;
    if (bitmap && bitmapKey === key && bitmap.width === m.width && bitmap.height === m.height) return bitmap;
    bitmap = document.createElement('canvas');
    bitmap.width = m.width;
    bitmap.height = m.height;
    const ctx = bitmap.getContext('2d');
    ctx.fillStyle = EMPTY_HEX;
    ctx.fillRect(0, 0, m.width, m.height);
    for (const r of m.rectangles) {
      ctx.fillStyle = colourHex(r.colour);
      ctx.fillRect(r.x - 1, r.y - 1, r.width, r.height);
    }
    bitmapKey = key;
    return bitmap;
  }

  function draw() {
    frame = 0;
    if (!size.w || !size.h) return;
    const s = getState();
    const m = shown();
    const dims = `${m.width}×${m.height}`;
    if (dims !== lastDims) {
      // A new module size (or the first draw): show the whole module.
      lastDims = dims;
      canvas.setAttribute('aria-label', `Module grid, ${m.width} × ${m.height} studs`);
      view = fitView(m.width, m.height, size.w, size.h);
      fitted = true;
    }
    const dpr = window.devicePixelRatio || 1;
    const ctx = canvas.getContext('2d');
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.fillStyle = BACKDROP;
    ctx.fillRect(0, 0, size.w, size.h);

    const { scale: sc, ox, oy } = view;
    const W = m.width * sc;
    const H = m.height * sc;
    ctx.imageSmoothingEnabled = false;
    ctx.drawImage(moduleBitmap(m), ox, oy, W, H);

    const sel = s.mode === 'select' && s.selectedId ? findRect(m, s.selectedId) : null;
    if (sel) {
      // Other rectangles are slightly faded (ui/01).
      ctx.fillStyle = 'rgba(27, 42, 52, 0.5)';
      ctx.fillRect(ox, oy, W, H);
      ctx.fillStyle = colourHex(sel.colour);
      ctx.fillRect(ox + (sel.x - 1) * sc, oy + (sel.y - 1) * sc, sel.width * sc, sel.height * sc);
    }

    // Visible studs only.
    const x0 = Math.max(0, Math.floor(-ox / sc));
    const x1 = Math.min(m.width, Math.ceil((size.w - ox) / sc));
    const y0 = Math.max(0, Math.floor(-oy / sc));
    const y1 = Math.min(m.height, Math.ceil((size.h - oy) / sc));

    if (sc >= 6) {
      ctx.lineWidth = 1;
      for (const strong of [false, true]) {
        ctx.strokeStyle = strong ? 'rgba(255, 255, 255, 0.22)' : 'rgba(255, 255, 255, 0.10)';
        ctx.beginPath();
        for (let gx = x0; gx <= x1; gx++) {
          if ((gx % 8 === 0) !== strong) continue;
          const px = Math.round(ox + gx * sc) + 0.5;
          ctx.moveTo(px, oy + y0 * sc);
          ctx.lineTo(px, oy + y1 * sc);
        }
        for (let gy = y0; gy <= y1; gy++) {
          if ((gy % 8 === 0) !== strong) continue;
          const py = Math.round(oy + gy * sc) + 0.5;
          ctx.moveTo(ox + x0 * sc, py);
          ctx.lineTo(ox + x1 * sc, py);
        }
        ctx.stroke();
      }
    }

    // Studs over the module (ui/01), the same as in every module drawing.
    drawStuds(ctx, { ox, oy, scale: sc, x0, x1, y0, y1 });

    if (sel) {
      const l = ox + (sel.x - 1) * sc;
      const t = oy + (sel.y - 1) * sc;
      ring(ctx, l, t, sel.width * sc, sel.height * sc, s.activeCorner === 'move');
      const pts = cornerPoints(view, sel);
      for (const [corner, p] of Object.entries(pts)) {
        const active = s.activeCorner === corner;
        ctx.beginPath();
        ctx.arc(p.x, p.y, active ? 10 : 8, 0, Math.PI * 2);
        ctx.fillStyle = active ? SELECT : '#FFFFFF';
        ctx.fill();
        ctx.lineWidth = 2;
        ctx.strokeStyle = '#141414';
        ctx.stroke();
      }
    }

    if (s.mode === 'draw') {
      const colour = colourHex(s.drawColour);
      if (s.pendingCorner) {
        const end = hover?.nearest ?? s.pendingCorner;
        const r = rectFromCorners(s.pendingCorner, end);
        ctx.globalAlpha = 0.75;
        ctx.fillStyle = colour;
        ctx.fillRect(ox + (r.x - 1) * sc, oy + (r.y - 1) * sc, r.width * sc, r.height * sc);
        ctx.globalAlpha = 1;
        ctx.setLineDash([4, 3]);
        ring(ctx, ox + (r.x - 1) * sc, oy + (r.y - 1) * sc, r.width * sc, r.height * sc);
        ctx.setLineDash([]);
        const p = s.pendingCorner;
        ctx.fillStyle = colour;
        ctx.fillRect(ox + (p.x - 1) * sc, oy + (p.y - 1) * sc, sc, sc);
        ring(ctx, ox + (p.x - 1) * sc, oy + (p.y - 1) * sc, sc, sc);
      } else if (hover?.stud) {
        const p = hover.stud;
        ctx.globalAlpha = 0.6;
        ctx.fillStyle = colour;
        ctx.fillRect(ox + (p.x - 1) * sc, oy + (p.y - 1) * sc, sc, sc);
        ctx.globalAlpha = 1;
      }
    }

    drawRulers(m, sel);
  }

  // The orange selection outline with a white inner line (Claude Design).
  // dashed: the whole rectangle is waiting to be placed ("Move on grid").
  function ring(ctx, x, y, w, h, dashed = false) {
    ctx.lineWidth = 2;
    ctx.strokeStyle = '#FFFFFF';
    ctx.strokeRect(x - 1, y - 1, w + 2, h + 2);
    ctx.strokeStyle = SELECT;
    if (dashed) ctx.setLineDash([6, 4]);
    ctx.strokeRect(x - 3, y - 3, w + 6, h + 6);
    if (dashed) ctx.setLineDash([]);
  }

  function drawRulers(m, sel) {
    const dpr = window.devicePixelRatio || 1;
    const step = rulerStep(view.scale);
    const label = (n) => n === 1 || n % step === 0;

    for (const [cv, horizontal] of [[top, true], [left, false]]) {
      const ctx = cv.getContext('2d');
      const len = horizontal ? size.w : size.h;
      const thick = horizontal ? RULER_TOP : RULER_LEFT;
      const o = horizontal ? view.ox : view.oy;
      const count = horizontal ? m.width : m.height;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.fillStyle = '#FFFFFF';
      ctx.fillRect(0, 0, horizontal ? len : thick, horizontal ? thick : len);

      // The selected rectangle's start and end (ui/01).
      if (sel) {
        const a = o + ((horizontal ? sel.x : sel.y) - 1) * view.scale;
        const b = a + (horizontal ? sel.width : sel.height) * view.scale;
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
      const first = Math.max(1, Math.floor(-o / view.scale));
      const last = Math.min(count, Math.ceil((len - o) / view.scale) + 1);
      ctx.beginPath();
      for (let n = first; n <= last; n++) {
        const start = o + (n - 1) * view.scale;
        if (view.scale >= 4 || n % step === 1) {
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
          const mid = start + view.scale / 2;
          if (horizontal) ctx.fillText(String(n), mid, thick / 2 - 1);
          else ctx.fillText(String(n), thick / 2 - 2, mid);
        }
      }
      ctx.stroke();
      ctx.fillStyle = '#E3E4E6';
      if (horizontal) ctx.fillRect(0, thick - 1, len, 1);
      else ctx.fillRect(thick - 1, 0, 1, len);
    }
  }

  // --- Pointer input -------------------------------------------------------------

  const pointers = new Map(); // id → { x, y, startX, startY, type }
  let gesture = null;         // null | 'tap' | 'drag' | 'pan' | 'pinch'
  let pinchStart = null;
  let panStart = null;

  function pos(e) {
    const r = canvas.getBoundingClientRect();
    return { x: e.clientX - r.left, y: e.clientY - r.top };
  }

  function infoAt(p) {
    const s = getState();
    const m = shown();
    let handle = null;
    const sel = s.mode === 'select' && s.selectedId ? findRect(m, s.selectedId) : null;
    if (sel) {
      let best = HANDLE_HIT;
      for (const [corner, c] of Object.entries(cornerPoints(view, sel))) {
        const d = Math.hypot(c.x - p.x, c.y - p.y);
        if (d <= best) {
          best = d;
          handle = corner;
        }
      }
    }
    return { stud: studAt(view, p.x, p.y, m.width, m.height), nearest: nearestStud(view, p.x, p.y, m.width, m.height), handle };
  }

  function startPinch() {
    const [a, b] = [...pointers.values()];
    pinchStart = {
      view,
      dist: Math.max(1, Math.hypot(a.x - b.x, a.y - b.y)),
      mid: { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 },
    };
  }

  canvas.addEventListener('pointerdown', (e) => {
    const p = pos(e);
    canvas.setPointerCapture(e.pointerId);
    pointers.set(e.pointerId, { ...p, startX: p.x, startY: p.y, type: e.pointerType });
    if (pointers.size === 2) {
      if (gesture === 'drag') onDragEnd(infoAt(p)); // a second finger ends a drag
      gesture = 'pinch';
      startPinch();
      return;
    }
    if (pointers.size > 2) return;
    if (e.pointerType === 'mouse' && (e.button === 1 || (e.button === 0 && spaceDown))) {
      e.preventDefault();
      gesture = 'pan';
      panStart = { view, x: p.x, y: p.y };
      return;
    }
    if (e.button !== 0) return;
    gesture = 'tap';
  });

  canvas.addEventListener('pointermove', (e) => {
    const p = pos(e);
    const pt = pointers.get(e.pointerId);
    if (!pt) {
      // Hovering with a mouse: the drawing preview follows it.
      if (e.pointerType === 'mouse') {
        hover = infoAt(p);
        if (getState().mode === 'draw') redraw();
      }
      return;
    }
    pt.x = p.x;
    pt.y = p.y;
    if (gesture === 'pinch' && pointers.size === 2) {
      const [a, b] = [...pointers.values()];
      const dist = Math.max(1, Math.hypot(a.x - b.x, a.y - b.y));
      const mid = { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 };
      const { view: v0 } = pinchStart;
      const scale = Math.max(minScale(), Math.min(64, v0.scale * (dist / pinchStart.dist)));
      const k = scale / v0.scale;
      setView({ scale, ox: mid.x - (pinchStart.mid.x - v0.ox) * k, oy: mid.y - (pinchStart.mid.y - v0.oy) * k });
      return;
    }
    if (gesture === 'pan') {
      setView({ ...panStart.view, ox: panStart.view.ox + p.x - panStart.x, oy: panStart.view.oy + p.y - panStart.y });
      return;
    }
    if (e.pointerType === 'mouse') hover = infoAt(p);
    if (gesture === 'tap') {
      const slop = pt.type === 'mouse' ? TAP_SLOP_MOUSE : TAP_SLOP_TOUCH;
      if (Math.hypot(p.x - pt.startX, p.y - pt.startY) > slop) {
        // Only a mouse (or pen) drags; one finger on a phone just taps (ui/02).
        if (pt.type !== 'touch' && onDragStart(infoAt({ x: pt.startX, y: pt.startY }))) gesture = 'drag';
        else gesture = null;
      }
    }
    if (gesture === 'drag') onDragMove(infoAt(p));
    else if (e.pointerType === 'mouse' && getState().mode === 'draw') redraw();
  });

  function endPointer(e, cancelled) {
    const pt = pointers.get(e.pointerId);
    if (!pt) return;
    pointers.delete(e.pointerId);
    const p = pos(e);
    if (gesture === 'pinch') {
      if (pointers.size === 0) gesture = null;
      return; // the remaining finger doesn't tap
    }
    if (gesture === 'tap' && !cancelled) onTap(infoAt(p));
    else if (gesture === 'drag') onDragEnd(infoAt(p));
    gesture = null;
  }
  canvas.addEventListener('pointerup', (e) => endPointer(e, false));
  canvas.addEventListener('pointercancel', (e) => endPointer(e, true));
  canvas.addEventListener('pointerleave', (e) => {
    if (e.pointerType === 'mouse' && !pointers.size) {
      hover = null;
      redraw();
    }
  });
  canvas.addEventListener('contextmenu', (e) => e.preventDefault());

  canvas.addEventListener('wheel', (e) => {
    e.preventDefault();
    const p = pos(e);
    if (e.ctrlKey || !e.shiftKey) zoomBy(Math.exp(-e.deltaY * (e.ctrlKey ? 0.01 : 0.0015)), p.x, p.y);
    else setView({ ...view, ox: view.ox - e.deltaY });
  }, { passive: false });

  function onKey(e) {
    if (e.code !== 'Space' || e.target.closest?.('input, textarea, select, button, dialog')) return;
    spaceDown = e.type === 'keydown';
    canvas.classList.toggle('panning', spaceDown);
    if (spaceDown) e.preventDefault();
  }
  window.addEventListener('keydown', onKey);
  window.addEventListener('keyup', onKey);

  return {
    el,
    redraw,
    fit,
    zoomBy,
    destroy() {
      resizeObserver.disconnect();
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('keyup', onKey);
      cancelAnimationFrame(frame);
    },
  };
}
