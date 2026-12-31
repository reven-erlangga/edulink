/**
 * Registry menu guru — sumber tunggal untuk beranda (7 menu pilihan + tile
 * "Lihat Semua") dan halaman Semua Layanan (dikelompokkan per kategori).
 */
export type MenuCategoryId = 'pembelajaran' | 'penilaian' | 'komunikasi' | 'administrasi';

export interface TeacherMenuItem {
  id: string;
  labelKey: string;
  href: string;
  category: MenuCategoryId;
  /** Markup SVG statis (trusted, bukan input pengguna). */
  icon: string;
}

export interface MenuCategory {
  id: MenuCategoryId;
  labelKey: string;
}

export const MENU_CATEGORIES: MenuCategory[] = [
  { id: 'pembelajaran', labelKey: 'services.cat_pembelajaran' },
  { id: 'penilaian', labelKey: 'services.cat_penilaian' },
  { id: 'komunikasi', labelKey: 'services.cat_komunikasi' },
  { id: 'administrasi', labelKey: 'services.cat_administrasi' },
];

const svg = (inner: string): string =>
  `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">${inner}</svg>`;

export const VIEW_ALL_ICON = svg(
  '<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>',
);

export const MENUS: TeacherMenuItem[] = [
  {
    id: 'groups',
    labelKey: 'home.menu.groups',
    href: '/groups',
    category: 'komunikasi',
    icon: svg('<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>'),
  },
  {
    id: 'assignments',
    labelKey: 'home.menu.assignments',
    href: '/assignments',
    category: 'pembelajaran',
    icon: svg('<path d="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9"/>'),
  },
  {
    id: 'exams',
    labelKey: 'home.menu.exams',
    href: '/exams',
    category: 'penilaian',
    icon: svg(
      '<path d="M9 11l3 3 8-8"/><path d="M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9"/><path d="M12 7v6M9 10h6"/>',
    ),
  },
  {
    id: 'recap',
    labelKey: 'home.menu.recap',
    href: '/attendance/recap',
    category: 'penilaian',
    icon: svg('<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/>'),
  },
  {
    id: 'reports',
    labelKey: 'home.menu.reports',
    href: '/reports',
    category: 'penilaian',
    icon: svg('<path d="M4 5a2 2 0 0 1 2-2h13v18H6a2 2 0 0 1-2-2V5z"/><path d="M4 17h15M8 7h7M8 11h5"/>'),
  },
  {
    id: 'analytics',
    labelKey: 'home.menu.analytics',
    href: '/analytics',
    category: 'penilaian',
    icon: svg('<path d="M4 20V11M10 20V5M16 20v-7M21 20H3"/>'),
  },
  {
    id: 'announcements',
    labelKey: 'home.menu.announcements',
    href: '/announcements',
    category: 'komunikasi',
    icon: svg('<path d="M18 8a6 6 0 1 0-12 0c0 7-3 8-3 8h18s-3-1-3-8M13.7 21a2 2 0 0 1-3.4 0"/>'),
  },
  {
    id: 'leave',
    labelKey: 'home.menu.leave',
    href: '/leave',
    category: 'administrasi',
    icon: svg('<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18M9 15h6"/>'),
  },
  {
    id: 'extracurriculars',
    labelKey: 'home.menu.extracurriculars',
    href: '/extracurriculars',
    category: 'administrasi',
    icon: svg('<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>'),
  },
  {
    id: 'classes',
    labelKey: 'home.menu.classes',
    href: '/classes',
    category: 'pembelajaran',
    icon: svg('<path d="M3 21h18M5 21V7l7-4 7 4v14"/><path d="M9 21v-5h6v5"/>'),
  },
  {
    id: 'videos',
    labelKey: 'home.menu.videos',
    href: '/videos',
    category: 'pembelajaran',
    icon: svg('<path d="M10 8.5v7l6-3.5-6-3.5ZM21 8H3v8h18V8Z"/>'),
  },
  {
    id: 'materials',
    labelKey: 'home.menu.materials',
    href: '/materials',
    category: 'pembelajaran',
    icon: svg(
      '<path d="M11 5H6a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-5m-1.4-9.4a2 2 0 1 1 2.8 2.8L12 15l-4 1 1-4 8.6-8.4Z"/>',
    ),
  },
  {
    id: 'master',
    labelKey: 'home.menu.master',
    href: '/master-data',
    category: 'administrasi',
    icon: svg(
      '<path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6"/>',
    ),
  },
];

export const MAX_HOME_MENUS = 7;
export const HOME_MENU_KEY = 'edulink_teacher_home_menu';
export const DEFAULT_HOME_MENU_IDS: string[] = MENUS.slice(0, MAX_HOME_MENUS).map((m) => m.id);

function orderByMenu(ids: string[]): string[] {
  const set = new Set(ids);
  return MENUS.filter((m) => set.has(m.id)).map((m) => m.id);
}

/** Baca pilihan menu beranda dari localStorage; fallback ke 7 menu default. */
export function loadHomeMenuIds(): string[] {
  if (typeof localStorage === 'undefined') return [...DEFAULT_HOME_MENU_IDS];
  try {
    const raw = localStorage.getItem(HOME_MENU_KEY);
    if (raw) {
      const parsed: unknown = JSON.parse(raw);
      if (Array.isArray(parsed)) {
        const valid = parsed.filter(
          (id): id is string => typeof id === 'string' && MENUS.some((m) => m.id === id),
        );
        const unique = orderByMenu([...new Set(valid)]).slice(0, MAX_HOME_MENUS);
        if (unique.length > 0) return unique;
      }
    }
  } catch {
    /* storage diblokir atau data rusak */
  }
  return [...DEFAULT_HOME_MENU_IDS];
}

export function saveHomeMenuIds(ids: string[]): void {
  try {
    localStorage.setItem(HOME_MENU_KEY, JSON.stringify(ids));
  } catch {
    /* abaikan */
  }
}
