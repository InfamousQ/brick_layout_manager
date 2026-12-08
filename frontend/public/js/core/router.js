// History API router (tech/02). Each screen exports mount(root, params, query)
// and may return an unmount function.

const routes = [];
let root = null;
let unmount = null;
let notFound = null;
let renderId = 0;
let leaveGuard = null;
let currentUrl = '';

// A screen with unsaved work (the editor) sets a guard: it returns true when
// leaving is fine, for example after asking (rule 16). Cleared on unmount.
export function setLeaveGuard(fn) {
  leaveGuard = fn;
}

export function canLeave() {
  return !leaveGuard || leaveGuard();
}

export function addRoute(pattern, screen) {
  // "/u/:id" → /^\/u\/([^/]+)$/
  const keys = [];
  const regex = new RegExp('^' + pattern.replace(/:(\w+)/g, (_, k) => (keys.push(k), '([^/]+)')) + '$');
  routes.push({ regex, keys, screen });
}

export function setNotFound(screen) {
  notFound = screen;
}

export function navigate(to, { replace = false, force = false } = {}) {
  if (!force && !canLeave()) return;
  if (replace) history.replaceState(null, '', to);
  else history.pushState(null, '', to);
  render();
}

// A "next" address after sign-in must stay on this site.
export function safeNext(next) {
  return typeof next === 'string' && next.startsWith('/') && !next.startsWith('//') ? next : '/';
}

export function render() {
  const path = location.pathname;
  let screen = notFound;
  let params = {};
  for (const r of routes) {
    const m = path.match(r.regex);
    if (m) {
      screen = r.screen;
      params = Object.fromEntries(r.keys.map((k, i) => [k, decodeURIComponent(m[i + 1])]));
      break;
    }
  }
  if (unmount) unmount();
  unmount = null;
  leaveGuard = null;
  currentUrl = location.pathname + location.search;
  root.replaceChildren();
  root.focus({ preventScroll: true }); // screens may then focus their first field
  window.scrollTo(0, 0);
  const id = ++renderId;
  const cleanup = screen.mount(root, params, new URLSearchParams(location.search));
  // A screen that redirected while mounting has already been replaced.
  if (id === renderId) unmount = cleanup ?? null;
  document.dispatchEvent(new CustomEvent('routechange'));
}

// Draws the current screen again, e.g. in a new language (rule 84). Before
// the router has started there is nothing to draw.
export function refresh() {
  if (root) render();
}

export function startRouter(rootElement) {
  root = rootElement;
  // Same-origin links are handled here, without a page load.
  document.addEventListener('click', (e) => {
    const a = e.target.closest('a');
    if (!a || a.target || a.hasAttribute('download') || a.origin !== location.origin) return;
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    navigate(a.pathname + a.search);
  });
  window.addEventListener('popstate', () => {
    // Back/forward has already changed the address: put it back if the
    // screen doesn't want to be left.
    if (!canLeave()) {
      history.pushState(null, '', currentUrl);
      return;
    }
    render();
  });
  render();
}
