// App-wide settings every page needs (GET /api/settings), such as whether
// sign-up is open, with change notifications. Admins change them in the
// admin panel.

import { api } from './api.js';

export const siteSettings = { signUpOpen: true };
const listeners = new Set();

export function updateSettings(changes) {
  Object.assign(siteSettings, changes);
  for (const fn of listeners) fn(siteSettings);
}

export function subscribeSettings(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

export async function loadSettings() {
  const data = await api('GET', '/api/settings');
  updateSettings(data.settings);
}
