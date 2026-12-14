// The layout editor's grid (ui/02, tech/02): a canvas with stud rulers, zoom
// buttons, pinch zoom and two-finger pan, wheel zoom, and middle-button or
// Space-drag pan on desktop. Dragging an item moves it, with a mouse or one
// finger; dragging the empty grid pans it.
//
// The grid turns pointer input into editor events:
//   onTap(info)              a tap or click without dragging
//   onDragStart(info) → bool a drag began on an item (the editor may refuse it)
//   onDragMove(info), onDragEnd(info)
// info is { stud, at, start }: the stud under the pointer (null outside the
// layout), the pointer's position in studs (0 = the layout's left / top edge)
// and, while dragging, where the drag started (also in studs).

import { h } from '../../core/dom.js';
import { t } from '../../core/i18n.js';
import { clampPan, fitView, studAt, zoomAt } from '../../model/geometry.js';
import { findItem, footprint } from '../../model/layout.js';
import { drawItems, SURFACE } from '../../render/layout-canvas.js';
import { drawRuler } from '../../render/rulers.js';
import { icon } from '../../ui/icons.js';

const RULER_TOP = 20;
const RULER_LEFT = 26;
const TAP_SLOP_TOUCH = 10;
const TAP_SLOP_MOUSE = 4;
const SELECT = '#E8740C';
const WARN = '#C62828';
const NOTE = '#1D5FD1'; // the accent colour: an item with layout notes
const BACKDROP = '#ECEDEF';
const MIN_SCALE = 0.02;
const BASEPLATE = 32; // studs: a clear grid line at every 32 × 32 baseplate edge
const BASEPLATE_LINE = 'rgba(27, 42, 52, 0.30)';
const MINOR_LINE = 'rgba(27, 42, 52, 0.07)';

export function createLayoutGrid({ getState, onTap, onDragStart, onDragMove, onDragEnd }) {
  const canvas = h('canvas', { class: 'grid-canvas layout-canvas' });
  const top = h('canvas', { class: 'ruler ruler-top', 'aria-hidden': 'true' });
  const left = h('canvas', { class: 'ruler ruler-left', 'aria-hidden': 'true' });
  const zoomOut = h('button', { type: 'button', class: 'icon-btn', 'aria-label': t('grid.zoomOut') }, icon('zoom-out', 20));
  const zoomIn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': t('grid.zoomIn') }, icon('zoom-in', 20));
  const fitBtn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': t('grid.fitLayout') }, icon('fit', 20));
  const el = h('div', { class: 'ed-grid' },
    h('div', { class: 'ruler-corner', 'aria-hidden': 'true' }),
    top,
    left,
    h('div', { class: 'grid-stage' }, canvas, h('div', { class: 'zoom-controls' }, zoomOut, zoomIn, fitBtn)),
  );
  canvas.setAttribute('role', 'img');

  let size = { w: 0, h: 0 };
  let view = { scale: 1, ox: 0, oy: 0 };
  let fitted = true;
  let lastDims = '';
  let frame = 0;
  let spaceDown = false;

  const shown = () => getState().preview ?? getState().layout;

  // --- View ------------------------------------------------------------------

  const fitScale = () => fitView(shown().width, shown().height, size.w, size.h, 12, MIN_SCALE).scale;
  const minScale = () => Math.min(fitScale() * 0.5, 2);

  function fit() {
    const l = shown();
    view = fitView(l.width, l.height, size.w, size.h, 12, MIN_SCALE);
    fitted = true;
    redraw();
  }

  function setView(next) {
    const l = shown();
    view = clampPan(next, l.width, l.height, size.w, size.h);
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

  // The middle of what's on screen, in studs (for adding items, US-7.3).
  function centre() {
    const l = shown();
    const cx = (size.w / 2 - view.ox) / view.scale;
    const cy = (size.h / 2 - view.oy) / view.scale;
    return { x: Math.max(0, Math.min(l.width, cx)), y: Math.max(0, Math.min(l.height, cy)) };
  }

  // --- Drawing -----------------------------------------------------------------

  function redraw() {
    if (!frame) frame = requestAnimationFrame(draw);
  }

  function draw() {
    frame = 0;
    if (!size.w || !size.h) return;
    const s = getState();
    const l = shown();
    const dims = `${l.width}×${l.height}`;
    if (dims !== lastDims) {
      lastDims = dims;
      canvas.setAttribute('aria-label', t('grid.layoutLabel', { width: l.width, height: l.height }));
      view = fitView(l.width, l.height, size.w, size.h, 12, MIN_SCALE);
      fitted = true;
    }
    const dpr = window.devicePixelRatio || 1;
    const ctx = canvas.getContext('2d');
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.fillStyle = BACKDROP;
    ctx.fillRect(0, 0, size.w, size.h);

    const { scale: sc, ox, oy } = view;
    const W = l.width * sc;
    const H = l.height * sc;
    // The layout's surface: no studs (ui/01). A clear line every 32 studs –
    // the 32 × 32 baseplate grid – and a faint one every 8 studs between them.
    ctx.fillStyle = SURFACE;
    ctx.fillRect(ox, oy, W, H);
    const gridLines = (every, colour) => {
      const x0 = Math.max(0, Math.ceil(-ox / sc / every) * every);
      const x1 = Math.min(l.width, (size.w - ox) / sc);
      const y0 = Math.max(0, Math.ceil(-oy / sc / every) * every);
      const y1 = Math.min(l.height, (size.h - oy) / sc);
      ctx.strokeStyle = colour;
      ctx.lineWidth = 1;
      ctx.beginPath();
      for (let gx = x0; gx <= x1; gx += every) {
        if (gx % BASEPLATE === 0 && every !== BASEPLATE) continue; // drawn as a baseplate line
        const px = Math.round(ox + gx * sc) + 0.5;
        ctx.moveTo(px, Math.max(0, oy));
        ctx.lineTo(px, Math.min(size.h, oy + H));
      }
      for (let gy = y0; gy <= y1; gy += every) {
        if (gy % BASEPLATE === 0 && every !== BASEPLATE) continue;
        const py = Math.round(oy + gy * sc) + 0.5;
        ctx.moveTo(Math.max(0, ox), py);
        ctx.lineTo(Math.min(size.w, ox + W), py);
      }
      ctx.stroke();
    };
    if (sc * 8 >= 6) gridLines(8, MINOR_LINE);
    if (sc * BASEPLATE >= 6) gridLines(BASEPLATE, BASEPLATE_LINE);
    ctx.strokeStyle = 'rgba(27, 42, 52, 0.35)';
    ctx.strokeRect(Math.round(ox) - 0.5, Math.round(oy) - 0.5, Math.round(W) + 1, Math.round(H) + 1);

    drawItems(ctx, l, s.library, { ox, oy, scale: sc, dpr, clip: { x: 0, y: 0, w: size.w, h: size.h } });

    // Warnings (US-7.5): a red dashed outline on items that overlap, stick
    // out, or are placed more often than their owner has copies (rule 94).
    const box = (fp) => [ox + (fp.x - 1) * sc, oy + (fp.y - 1) * sc, fp.width * sc, fp.height * sc];
    ctx.setLineDash([6, 4]);
    ctx.lineWidth = 2;
    ctx.strokeStyle = WARN;
    for (const it of l.items) {
      const p = s.problems.get(it.id);
      if (!p || !(p.overlaps || p.outside || p.tooMany)) continue;
      const [x, y, w, hh] = box(footprint(it, s.library));
      ctx.strokeRect(x + 1, y + 1, w - 2, hh - 2);
    }
    ctx.setLineDash([]);

    // Items with layout notes: a speech bubble in the top-right corner (ui/02).
    for (const it of l.items) {
      if (!s.noteCounts?.get(it.id)) continue;
      const [x, y, w] = box(footprint(it, s.library));
      noteMarker(ctx, x + w, y, Math.max(5, Math.min(9, w / 4)));
    }

    const sel = s.selectedId ? findItem(l, s.selectedId) : null;
    const selFp = sel ? footprint(sel, s.library) : null;
    if (selFp) ring(ctx, ...box(selFp));

    const rdpr = window.devicePixelRatio || 1;
    drawRuler(top, {
      horizontal: true, length: size.w, thick: RULER_TOP, offset: ox, scale: sc, count: l.width, dpr: rdpr,
      mark: selFp ? { start: selFp.x, size: selFp.width } : null,
    });
    drawRuler(left, {
      horizontal: false, length: size.h, thick: RULER_LEFT, offset: oy, scale: sc, count: l.height, dpr: rdpr,
      mark: selFp ? { start: selFp.y, size: selFp.height } : null,
    });
  }

  // A round speech-bubble marker of radius r centred r inside the corner (cx, cy).
  function noteMarker(ctx, cx, cy, r) {
    const x = cx - r - 2;
    const y = cy + r + 2;
    ctx.beginPath();
    ctx.arc(x, y, r, 0, Math.PI * 2);
    ctx.fillStyle = NOTE;
    ctx.fill();
    ctx.lineWidth = 1.5;
    ctx.strokeStyle = '#FFFFFF';
    ctx.stroke();
    const k = r / 12;
    ctx.beginPath();
    ctx.moveTo(x - 6.5 * k, y - 5.5 * k);
    ctx.lineTo(x + 6.5 * k, y - 5.5 * k);
    ctx.lineTo(x + 6.5 * k, y + 3 * k);
    ctx.lineTo(x + 0.5 * k, y + 3 * k);
    ctx.lineTo(x - 3.5 * k, y + 6.5 * k);
    ctx.lineTo(x - 3.5 * k, y + 3 * k);
    ctx.lineTo(x - 6.5 * k, y + 3 * k);
    ctx.closePath();
    ctx.fillStyle = '#FFFFFF';
    ctx.fill();
  }

  // The orange selection outline with a white inner line, as for plates.
  function ring(ctx, x, y, w, hh) {
    ctx.lineWidth = 2;
    ctx.strokeStyle = '#FFFFFF';
    ctx.strokeRect(x - 1, y - 1, w + 2, hh + 2);
    ctx.strokeStyle = SELECT;
    ctx.strokeRect(x - 3, y - 3, w + 6, hh + 6);
  }

  // --- Pointer input -------------------------------------------------------------

  const pointers = new Map(); // id → { x, y, startX, startY, type }
  let gesture = null;         // null | 'tap' | 'drag' | 'pan' | 'pinch'
  let pinchStart = null;
  let panStart = null;
  let dragStart = null;

  function pos(e) {
    const r = canvas.getBoundingClientRect();
    return { x: e.clientX - r.left, y: e.clientY - r.top };
  }

  function infoAt(p) {
    const l = shown();
    return {
      stud: studAt(view, p.x, p.y, l.width, l.height),
      at: { x: (p.x - view.ox) / view.scale, y: (p.y - view.oy) / view.scale },
      start: dragStart,
    };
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
    if (!pt) return;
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
    if (gesture === 'tap') {
      const slop = pt.type === 'mouse' ? TAP_SLOP_MOUSE : TAP_SLOP_TOUCH;
      if (Math.hypot(p.x - pt.startX, p.y - pt.startY) > slop) {
        // On an item: move it. On the empty grid: pan (ui/02).
        dragStart = infoAt({ x: pt.startX, y: pt.startY }).at;
        if (onDragStart(infoAt({ x: pt.startX, y: pt.startY }))) {
          gesture = 'drag';
        } else {
          dragStart = null;
          gesture = 'pan';
          panStart = { view, x: pt.startX, y: pt.startY };
        }
      }
    }
    if (gesture === 'drag') onDragMove(infoAt(p));
    else if (gesture === 'pan') setView({ ...panStart.view, ox: panStart.view.ox + p.x - panStart.x, oy: panStart.view.oy + p.y - panStart.y });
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
    dragStart = null;
  }
  canvas.addEventListener('pointerup', (e) => endPointer(e, false));
  canvas.addEventListener('pointercancel', (e) => endPointer(e, true));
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
    centre,
    destroy() {
      resizeObserver.disconnect();
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('keyup', onKey);
      cancelAnimationFrame(frame);
    },
  };
}
