// fetch wrapper: JSON in and out, same origin, errors typed by the API's
// error kind (tech/03) plus a separate "network" kind.
//
// The API sends a code with each error (and with each field error) and an
// English message. The code is turned into text in the member's language
// here, so screens can show err.message and err.fields as they are (rule 84).

import { has, t } from './i18n.js';

export class ApiError extends Error {
  constructor(status, kind, message, fields = {}) {
    super(message);
    this.status = status;
    this.kind = kind;
    this.fields = fields;
  }
}

// The text for an error: its code, else its kind, else the API's own message.
function errorText(e) {
  if (e.kind === 'too_many_attempts') {
    const minutes = e.params?.minutes;
    if (minutes === 0) return t('error.tooManyLater');
    return minutes > 1 ? t('error.tooManyMinutes', { minutes }) : t('error.tooManySoon');
  }
  for (const key of [e.code, e.kind]) {
    if (key && has(`error.${key}`)) return t(`error.${key}`);
  }
  return e.message ?? t('error.unknown');
}

// { name: { code, params, message } } → { name: text }
function fieldTexts(fields) {
  const out = {};
  for (const [name, f] of Object.entries(fields ?? {})) {
    out[name] = f?.code && has(`field.${f.code}`) ? t(`field.${f.code}`, f.params ?? {}) : (f?.message ?? String(f));
  }
  return out;
}

export async function api(method, path, body) {
  const options = { method, credentials: 'same-origin', headers: {} };
  if (body !== undefined) {
    options.headers['Content-Type'] = 'application/json';
    options.body = JSON.stringify(body);
  }
  let res;
  try {
    res = await fetch(path, options);
  } catch {
    throw new ApiError(0, 'network', t('error.network'));
  }
  if (res.status === 204) return null;
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    const e = data?.error ?? {};
    throw new ApiError(res.status, e.kind ?? 'server_error', errorText({ kind: 'server_error', ...e }), fieldTexts(e.fields));
  }
  return data;
}
