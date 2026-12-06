// Short messages at the bottom of the screen, read out by screen readers.

import { h } from '../core/dom.js';

let region = null;

export function showToast(text, ms = 4500) {
  if (!region) {
    region = h('div', { class: 'toasts', role: 'status', 'aria-live': 'polite' });
    document.body.append(region);
  }
  const toast = h('div', { class: 'toast' }, text);
  region.append(toast);
  setTimeout(() => toast.remove(), ms);
}
