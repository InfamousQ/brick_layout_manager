// The interface language (rule 84, tech/02): English (the main language),
// Finnish or Swedish. The language isn't part of the address: it comes from
// the member's account, or a choice made earlier on this device, or the
// browser's languages, and otherwise English.
//
// t(key, params) looks a text up in the current language, falls back to
// English, and fills in {placeholders}. A text with plural forms is an
// object ({ one, other }) chosen by params.count. Numbers are formatted for
// the language (2 000 in Finnish). tn() is t() for texts with elements in
// them, such as a link: it returns a list of strings and elements for h().

import en from '../i18n/en.js';
import fi from '../i18n/fi.js';
import sv from '../i18n/sv.js';

// Each language is named in itself, so anyone can find their own.
export const LANGUAGES = [
  { code: 'en', name: 'English', locale: 'en-GB' },
  { code: 'fi', name: 'Suomi', locale: 'fi-FI' },
  { code: 'sv', name: 'Svenska', locale: 'sv-FI' },
];

const TEXTS = { en, fi, sv };
const STORAGE_KEY = 'blm.language';
const listeners = new Set();
let current = 'en';

export const language = () => current;
export const locale = () => LANGUAGES.find((l) => l.code === current).locale;
export const isLanguage = (code) => LANGUAGES.some((l) => l.code === code);

// The language to start in, before the session is known.
export function initialLanguage() {
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (isLanguage(saved)) return saved;
  } catch {
    // Storage blocked: fall through to the browser's languages.
  }
  for (const tag of navigator.languages ?? [navigator.language]) {
    const code = String(tag).toLowerCase().split('-')[0];
    if (isLanguage(code)) return code;
  }
  return 'en';
}

// Switches the language. remember keeps it on this device for the next visit.
// Listeners (the top bar, the router) draw the page again.
export function setLanguage(code, { remember = false } = {}) {
  if (!isLanguage(code)) code = 'en';
  if (remember) {
    try {
      localStorage.setItem(STORAGE_KEY, code);
    } catch {
      // Private mode or full storage: the choice lasts until the page closes.
    }
  }
  document.documentElement.lang = code;
  if (code === current) return;
  current = code;
  for (const fn of listeners) fn(code);
}

export function subscribeLanguage(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

export const formatNumber = (n) => new Intl.NumberFormat(locale()).format(n);

export const formatDate = (iso) =>
  new Date(iso).toLocaleDateString(locale(), { day: 'numeric', month: 'short', year: 'numeric' });

// "just now", "5 minutes ago", "yesterday", "3 days ago", or a date.
export function timeAgo(iso, now = Date.now()) {
  const s = Math.max(0, (now - new Date(iso).getTime()) / 1000);
  if (s < 60) return t('time.justNow');
  const rtf = new Intl.RelativeTimeFormat(locale(), { numeric: 'auto' });
  const m = Math.floor(s / 60);
  if (m < 60) return rtf.format(-m, 'minute');
  const hrs = Math.floor(m / 60);
  if (hrs < 24) return rtf.format(-hrs, 'hour');
  const d = Math.floor(hrs / 24);
  if (d < 30) return rtf.format(-d, 'day');
  return formatDate(iso);
}

export const has = (key) => key in en;

function lookup(key, params) {
  let text = TEXTS[current][key] ?? en[key];
  if (text == null) {
    console.warn(`No text for "${key}"`);
    return key;
  }
  if (typeof text === 'object') {
    const form = new Intl.PluralRules(locale()).select(params.count ?? 0);
    text = text[form] ?? text.other;
  }
  return text;
}

const show = (v) => (typeof v === 'number' ? formatNumber(v) : v);

export function t(key, params = {}) {
  return lookup(key, params).replace(/\{(\w+)\}/g, (m, name) => (params[name] == null ? m : String(show(params[name]))));
}

export function tn(key, params = {}) {
  const out = [];
  for (const [i, part] of lookup(key, params).split(/\{(\w+)\}/).entries()) {
    if (i % 2 === 0) {
      if (part) out.push(part);
    } else {
      out.push(params[part] == null ? `{${part}}` : show(params[part]));
    }
  }
  return out;
}
