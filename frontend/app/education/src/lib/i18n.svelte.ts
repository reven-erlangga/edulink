/** Localization app belajar (id default + en), pola sama dengan app guru. */
import id from '../i18n/id.json';
import en from '../i18n/en.json';

export type Lang = 'id' | 'en';
const STORAGE_KEY = 'edulink_education_lang';
const LANG_EVENT = 'edulink:lang-changed';
const DICTS: Record<Lang, Record<string, string>> = { id, en };

function initialLang(): Lang {
  if (typeof window === 'undefined') return 'id';
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved === 'en' || saved === 'id') return saved;
  } catch { /* storage diblokir */ }
  return 'id';
}

let lang = $state<Lang>(initialLang());

export function getLang(): Lang { return lang; }
export function initI18n(): Lang {
  lang = initialLang();
  if (typeof document !== 'undefined') document.documentElement.lang = lang === 'en' ? 'en' : 'id-ID';
  return lang;
}
export function setLang(next: Lang): void {
  lang = next;
  try { localStorage.setItem(STORAGE_KEY, next); } catch { /* abaikan */ }
  if (typeof document !== 'undefined') document.documentElement.lang = next === 'en' ? 'en' : 'id-ID';
  if (typeof window !== 'undefined') window.dispatchEvent(new CustomEvent<Lang>(LANG_EVENT, { detail: next }));
}
export function toggleLang(): Lang {
  const next: Lang = lang === 'id' ? 'en' : 'id';
  setLang(next);
  return next;
}
export function onLangChange(callback: (l: Lang) => void): () => void {
  if (typeof window === 'undefined') return () => {};
  const handler = (event: Event) => callback((event as CustomEvent<Lang>).detail);
  window.addEventListener(LANG_EVENT, handler);
  return () => window.removeEventListener(LANG_EVENT, handler);
}
export function t(key: string, vars?: Record<string, string | number>): string {
  let text = DICTS[lang][key] ?? DICTS.id[key] ?? key;
  if (vars) for (const [k, v] of Object.entries(vars)) text = text.replaceAll(`{${k}}`, String(v));
  return text;
}
