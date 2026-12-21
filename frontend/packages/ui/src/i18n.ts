/**
 * String chrome bersama (shell/topbar/sidebar) dua bahasa.
 *
 * SUMBER KEBENARAN: `src/i18n/id.json` + `en.json` di package ini — file yang
 * sama yang diimpor ke Tolgee oleh `backend/scripts/seed_tolgee.py`
 * (project `edulink-ui`), pola yang sama dengan teacher/education/admin.
 * Jangan menambah string baru di file .ts ini; tambah key di kedua JSON.
 */
import idDict from './i18n/id.json';
import enDict from './i18n/en.json';

export type UiLocale = 'id' | 'en';

export interface UiChromeStrings {
  skipLink: string;
  defaultDescription: string;
  searchPlaceholder: string;
  toggleNavigation: string;
  openSearch: string;
  closeSearch: string;
  mainNavLabel: string;
  expandNav: string;
  collapseNav: string;
  expandPanel: string;
  collapsePanel: string;
  notifications: string;
  unreadNotifications: string;
  messages: string;
  unreadMessages: string;
  globalSearch: string;
  clearSearch: string;
  searchGeneric: string;
  noDataFound: string;
  emptyHintGrid: string;
  resetFilters: string;
  sortAz: string;
  sortZa: string;
  reports: string;
  fullscreen: string;
  lightMode: string;
  darkMode: string;
  switchToLight: string;
  switchToDark: string;
}

const DICTS: Record<UiLocale, UiChromeStrings> = {
  id: idDict as UiChromeStrings,
  en: enDict as UiChromeStrings,
};

export function chromeStrings(locale: UiLocale): UiChromeStrings {
  return DICTS[locale];
}

export function parseUiLocale(value: string | null | undefined): UiLocale {
  return value === 'en' ? 'en' : 'id';
}
