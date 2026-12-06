// h(tag, props, ...children) – a tiny element helper (tech/02).
// Children that are strings become text nodes, so user text is never parsed as HTML.

export function h(tag, props = {}, ...children) {
  const el = document.createElement(tag);
  for (const [key, value] of Object.entries(props ?? {})) {
    if (value == null || value === false) continue;
    if (key.startsWith('on') && typeof value === 'function') {
      el.addEventListener(key.slice(2).toLowerCase(), value);
    } else if (key === 'class') {
      el.className = value;
    } else if (key === 'value') {
      el.value = value; // a property, so it works for textarea too
    } else if (key in el && typeof value !== 'string') {
      el[key] = value; // booleans and numbers as properties (hidden, disabled, …)
    } else {
      el.setAttribute(key, value === true ? '' : value);
    }
  }
  for (const child of children.flat()) {
    if (child == null || child === false) continue;
    el.append(child instanceof Node ? child : document.createTextNode(String(child)));
  }
  return el;
}

// The domain of a user-supplied URL, shown next to links so people see where
// they lead (ui/01).
export function domainOf(url) {
  try {
    return new URL(url).hostname;
  } catch {
    return '';
  }
}

// A link to a user-supplied address: only http(s), opened in a new tab and
// marked as user content (tech/01).
export function externalLink(url, label) {
  if (!/^https?:\/\//i.test(url)) return null;
  return h('a', { href: url, target: '_blank', rel: 'nofollow ugc noopener' }, `${label} – ${domainOf(url)}`);
}
