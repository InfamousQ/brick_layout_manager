// Line icons from the Claude Design canvases, built as SVG elements (no
// markup strings, so nothing is parsed as HTML).

const NS = 'http://www.w3.org/2000/svg';

const p = (d) => ['path', { d }];
const SHAPES = {
  plus: [p('M12 5v14M5 12h14')],
  'chevron-down': [p('M6 9l6 6 6-6')],
  'chevron-left': [p('M15 18l-6-6 6-6')],
  'chevron-right': [p('M9 6l6 6-6 6')],
  menu: [p('M4 7h16M4 12h16M4 17h16')],
  close: [p('M6 6l12 12M18 6L6 18')],
  clock: [['circle', { cx: 12, cy: 12, r: 9 }], p('M12 7v5l3 2')],
  pencil: [p('M4 20h4L19 9l-4-4L4 16z'), p('M13.5 6.5l4 4')],
  draw: [['rect', { x: 4, y: 6, width: 16, height: 12, rx: 1 }], p('M12 9v6M9 12h6')],
  undo: [p('M9 14L4 9l5-5'), p('M4 9h10a6 6 0 0 1 0 12h-3')],
  redo: [p('M15 14l5-5-5-5'), p('M20 9H10a6 6 0 0 0 0 12h3')],
  top: [p('M5 4h14M12 20V9M7 13l5-5 5 5')],
  up: [p('M12 19V5M6 11l6-6 6 6')],
  down: [p('M12 5v14M6 13l6 6 6-6')],
  bottom: [p('M5 20h14M12 4v11M7 11l5 5 5-5')],
  trash: [p('M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3')],
  copy: [['rect', { x: 8, y: 8, width: 12, height: 12, rx: 2 }], p('M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3')],
  lock: [['rect', { x: 5, y: 11, width: 14, height: 10, rx: 2 }], p('M8 11V7a4 4 0 0 1 8 0v4')],
  link: [p('M10 14a4 4 0 0 0 5.66 0l3-3a4 4 0 0 0-5.66-5.66l-1 1'), p('M14 10a4 4 0 0 0-5.66 0l-3 3a4 4 0 0 0 5.66 5.66l1-1')],
  eye: [p('M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z'), ['circle', { cx: 12, cy: 12, r: 3 }]],
  'eye-off': [p('M3 3l18 18'), p('M10.6 5.1A10.4 10.4 0 0 1 12 5c6.5 0 10 7 10 7a17 17 0 0 1-3.2 4.2M6.6 6.6A17 17 0 0 0 2 12s3.5 7 10 7a9.7 9.7 0 0 0 5.4-1.6'), p('M9.9 9.9a3 3 0 0 0 4.2 4.2')],
  warning: [p('M12 3l10 18H2z'), p('M12 10v5M12 18v.5')],
  'zoom-in': [['circle', { cx: 11, cy: 11, r: 7 }], p('M21 21l-4.5-4.5M11 8v6M8 11h6')],
  'zoom-out': [['circle', { cx: 11, cy: 11, r: 7 }], p('M21 21l-4.5-4.5M8 11h6')],
  fit: [p('M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5')],
  swatches: [p('M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z')],
  check: [p('M5 12l5 5 9-10')],
  search: [['circle', { cx: 11, cy: 11, r: 7 }], p('M21 21l-4.5-4.5')],
  globe: [['circle', { cx: 12, cy: 12, r: 9 }], p('M3 12h18'), p('M12 3a14 14 0 0 1 0 18a14 14 0 0 1 0-18')],
  module: [['rect', { x: 4, y: 4, width: 16, height: 16, rx: 2 }], ['circle', { cx: 9, cy: 9, r: 1.5 }], ['circle', { cx: 15, cy: 9, r: 1.5 }], ['circle', { cx: 9, cy: 15, r: 1.5 }], ['circle', { cx: 15, cy: 15, r: 1.5 }]],
  layout: [['rect', { x: 3, y: 5, width: 18, height: 14, rx: 2 }], p('M3 12h9M12 5v14')],
  rotate: [p('M20 12a8 8 0 1 1-2.34-5.66'), p('M20 4v5h-5')],
  share: [['circle', { cx: 18, cy: 5, r: 3 }], ['circle', { cx: 6, cy: 12, r: 3 }], ['circle', { cx: 18, cy: 19, r: 3 }], p('M8.6 13.5l6.8 4M15.4 6.5l-6.8 4')],
  comment: [p('M4 5h16v11H10l-5 4v-4H4z')],
  external: [p('M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5')],
};

function svgEl(tag, attrs) {
  const el = document.createElementNS(NS, tag);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, String(v));
  return el;
}

export function icon(name, size = 18) {
  const svg = svgEl('svg', {
    width: size, height: size, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor',
    'stroke-width': 2, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true', focusable: 'false',
  });
  for (const [tag, attrs] of SHAPES[name] ?? []) svg.append(svgEl(tag, attrs));
  return svg;
}

// The ⋯ icon is filled dots rather than lines.
export function dotsIcon(size = 20) {
  const svg = svgEl('svg', { width: size, height: size, viewBox: '0 0 24 24', fill: 'currentColor', 'aria-hidden': 'true', focusable: 'false' });
  for (const cx of [5, 12, 19]) svg.append(svgEl('circle', { cx, cy: 12, r: 2 }));
  return svg;
}

// The logo: a 2 × 2 plate, one stud in yellow.
export function logo() {
  const svg = svgEl('svg', { viewBox: '0 0 32 32', 'aria-hidden': 'true', focusable: 'false' });
  svg.append(svgEl('rect', { width: 32, height: 32, rx: 7, fill: '#1D5FD1' }));
  for (const [cx, cy, fill] of [[11, 11, '#FFFFFF'], [21, 11, '#FFFFFF'], [11, 21, '#FFFFFF'], [21, 21, '#FAC80A']]) {
    svg.append(svgEl('circle', { cx, cy, r: 4, fill }));
  }
  return svg;
}
