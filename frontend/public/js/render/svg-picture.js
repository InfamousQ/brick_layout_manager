// The server's SVG picture of a module or layout (rule 104), placed in the
// page so the layout view can highlight parts of it (rule 105).
//
// The file is parsed as XML (which runs nothing) and copied element by
// element into the page with createElementNS, keeping only the elements and
// attributes the server writes (internal/picture). Text stays text, so names
// in it are never parsed as markup, and nothing else gets through
// (tech/02, "User text").

const NS = 'http://www.w3.org/2000/svg';

const ELEMENTS = new Set(['svg', 'title', 'desc', 'defs', 'g', 'use', 'rect', 'circle', 'pattern', 'text']);
const ATTRIBUTES = new Set([
  'viewBox', 'width', 'height', 'role', 'aria-labelledby', 'aria-describedby', 'id',
  'x', 'y', 'cx', 'cy', 'r', 'transform', 'patternUnits', 'patternTransform',
  'fill', 'fill-opacity', 'stroke', 'stroke-opacity', 'stroke-width', 'vector-effect',
  'text-anchor', 'dominant-baseline', 'font-family', 'font-weight', 'font-size',
  'data-module', 'data-layout', 'data-owner', 'data-unavailable',
]);
// Paint may only point inside the picture: url(#id) or a plain colour.
const PAINT = /^(url\(#[\w-]+\)|#[0-9A-Fa-f]{6}|none)$/;

// The picture's address, next to the page's (/m/<id>.svg, /l/<id>.svg).
export function pictureUrl(kind, id) {
  return `/${kind === 'layout' ? 'l' : 'm'}/${encodeURIComponent(id)}.svg`;
}

// Fetches and copies the picture. Rejects with { status } when it can't be had.
export async function loadPicture(kind, id) {
  const res = await fetch(pictureUrl(kind, id), { credentials: 'same-origin' });
  if (!res.ok) throw Object.assign(new Error(`picture ${res.status}`), { status: res.status });
  const doc = new DOMParser().parseFromString(await res.text(), 'image/svg+xml');
  const root = doc.documentElement;
  if (root.namespaceURI !== NS || root.localName !== 'svg' || doc.getElementsByTagName('parsererror').length) {
    throw new Error('not an SVG picture');
  }
  return copy(root);
}

function copy(node) {
  const el = document.createElementNS(NS, node.localName);
  for (const a of node.attributes) {
    const name = a.localName;
    if (a.namespaceURI !== null && name !== 'href') continue;
    if (name === 'href') {
      if (a.value.startsWith('#')) el.setAttribute('href', a.value);
    } else if (ATTRIBUTES.has(name) && (!['fill', 'stroke'].includes(name) || PAINT.test(a.value))) {
      el.setAttribute(name, a.value);
    }
  }
  for (const child of node.childNodes) {
    if (child.nodeType === Node.TEXT_NODE) {
      el.append(document.createTextNode(child.data));
    } else if (child.nodeType === Node.ELEMENT_NODE && child.namespaceURI === NS && ELEMENTS.has(child.localName)) {
      el.append(copy(child));
    }
  }
  return el;
}
