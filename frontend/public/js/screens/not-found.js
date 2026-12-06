import { h } from '../core/dom.js';

export function mount(root) {
  root.append(
    h('h1', {}, 'Page not found'),
    h('p', {}, h('a', { href: '/gallery' }, 'Browse modules')),
  );
}
