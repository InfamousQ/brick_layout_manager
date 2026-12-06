// The signed-in user (or null), with change notifications.

import { api } from './api.js';

let user = null;
const listeners = new Set();

export const session = {
  get user() {
    return user;
  },
  set(next) {
    user = next;
    for (const fn of listeners) fn(user);
  },
  subscribe(fn) {
    listeners.add(fn);
    return () => listeners.delete(fn);
  },
};

export async function loadSession() {
  const data = await api('GET', '/api/me');
  session.set(data.user);
}

export async function signOut() {
  await api('POST', '/api/auth/sign-out');
  session.set(null);
}
