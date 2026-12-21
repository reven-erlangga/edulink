/**
 * Kamus bahasa admin (client) — SUMBER KEBENARAN: `src/i18n/id.json` + `en.json`,
 * file yang sama yang diimpor ke Tolgee oleh `backend/scripts/seed_tolgee.py`
 * (project `edulink-admin`), pola yang sama dengan teacher/education.
 * Jangan menambah string baru di file .ts ini; tambah key di kedua JSON
 * (prefix: `nav.section.*`, `nav.item.*`, `page.*`).
 *
 * Toggle Topbar menyetel cookie `edulink-locale`; middleware membacanya ke
 * `locals.locale`; frontmatter halaman meneruskannya ke resolver nav & kamus ini.
 * Default: 'id' (Bahasa Indonesia first).
 */
import type { NavSection } from '@edulink/ui/organisms/nav.types';
import idJson from '../i18n/id.json';
import enJson from '../i18n/en.json';

export type AdminLocale = 'id' | 'en';

const DICTS: Record<AdminLocale, Record<string, string>> = {
  id: idJson as Record<string, string>,
  en: enJson as Record<string, string>,
};

function prefixed(locale: AdminLocale, prefix: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(DICTS[locale])) {
    if (key.startsWith(prefix)) out[key.slice(prefix.length)] = value;
  }
  return out;
}

export const SECTION_LABELS: Record<AdminLocale, Record<string, string>> = {
  id: prefixed('id', 'nav.section.'),
  en: prefixed('en', 'nav.section.'),
};

export const ITEM_LABELS: Record<AdminLocale, Record<string, string>> = {
  id: prefixed('id', 'nav.item.'),
  en: prefixed('en', 'nav.item.'),
};

/** Localize label section/item/children dari salinan nav (tidak memutasi konstanta). */
export function localizeSections(sections: NavSection[], locale: AdminLocale): NavSection[] {
  const dict = ITEM_LABELS[locale];
  const sectionDict = SECTION_LABELS[locale];
  return sections.map((section) => ({
    ...section,
    label: sectionDict[section.key] ?? section.label,
    items: section.items.map((item) => ({
      ...item,
      label: dict[item.key] ?? item.label,
      ...(item.children
        ? { children: item.children.map((c) => ({ ...c, label: dict[c.key] ?? c.label })) }
        : {}),
    })),
  }));
}

export function localizeMobileItems<T extends { key: string; label: string }>(
  items: T[],
  locale: AdminLocale,
): T[] {
  const dict = ITEM_LABELS[locale];
  return items.map((item) => ({ ...item, label: dict[item.key] ?? item.label }));
}

export type AdminStringKey = string;

export function t(locale: AdminLocale, key: AdminStringKey): string {
  return DICTS[locale][`page.${key}`] ?? DICTS.id[`page.${key}`] ?? key;
}

/**
 * Kamus per halaman: semua key `page.<prefix>.*` dari JSON, prefix dibuang.
 * Halaman memakai `const STR = pageStrings(locale, '<slug-halaman>')` —
 * pola yang sama di semua halaman admin.
 */
// Return any disengaja: key per halaman terdaftar di JSON (id/en simetris,
// diverifikasi seed Tolgee) — Record<string,string> akan membuat semua akses
// STR.<key> bertipe string|undefined di bawah noUncheckedIndexedAccess.
// Fallback ke kamus id untuk key yang belum ada di locale terpilih.
export function pageStrings(locale: AdminLocale, prefix: string): any { // eslint-disable-line @typescript-eslint/no-explicit-any
  const base = `page.${prefix}.`;
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(DICTS.id)) {
    if (key.startsWith(base)) out[key.slice(base.length)] = value;
  }
  for (const [key, value] of Object.entries(DICTS[locale])) {
    if (key.startsWith(base)) out[key.slice(base.length)] = value;
  }
  return out;
}
