/**
 * Preferensi urutan kartu beranda guru. Tersimpan per perangkat; daftar kartu
 * tetap berasal dari registry di sini (bukan hardcode di halaman) sehingga
 * kartu baru/terhapus aman saat preferensi lama dibaca.
 */
export type HomeSectionId = 'todo' | 'today_classes' | 'attention' | 'chart';

export interface HomeSectionDef {
  id: HomeSectionId;
  labelKey: string;
}

export const HOME_SECTIONS: HomeSectionDef[] = [
  { id: 'todo', labelKey: 'home.section.todo' },
  { id: 'today_classes', labelKey: 'home.section.today_classes' },
  { id: 'attention', labelKey: 'home.section.attention' },
  { id: 'chart', labelKey: 'home.section.chart' },
];

/** Urutan default: kerja hari ini dulu, grafik administrasi paling bawah. */
export const DEFAULT_HOME_SECTION_ORDER: HomeSectionId[] = HOME_SECTIONS.map((s) => s.id);
export const HOME_SECTION_KEY = 'edulink_teacher_home_sections';

function isSectionId(value: unknown): value is HomeSectionId {
  return typeof value === 'string' && HOME_SECTIONS.some((s) => s.id === value);
}

function normalizeOrder(raw: unknown): HomeSectionId[] {
  const input = Array.isArray(raw) ? raw.filter(isSectionId) : [];
  const seen = new Set<HomeSectionId>();
  const ordered: HomeSectionId[] = [];
  for (const id of input) {
    if (seen.has(id)) continue;
    seen.add(id);
    ordered.push(id);
  }
  for (const def of HOME_SECTIONS) {
    if (!seen.has(def.id)) ordered.push(def.id);
  }
  return ordered;
}

export function loadHomeSectionOrder(): HomeSectionId[] {
  if (typeof localStorage === 'undefined') return [...DEFAULT_HOME_SECTION_ORDER];
  try {
    const raw = localStorage.getItem(HOME_SECTION_KEY);
    if (raw) return normalizeOrder(JSON.parse(raw));
  } catch {
    /* storage diblokir atau data rusak */
  }
  return [...DEFAULT_HOME_SECTION_ORDER];
}

export function saveHomeSectionOrder(order: HomeSectionId[]): HomeSectionId[] {
  const normalized = normalizeOrder(order);
  try {
    localStorage.setItem(HOME_SECTION_KEY, JSON.stringify(normalized));
  } catch {
    /* abaikan */
  }
  return normalized;
}

/** Geser satu kartu naik/turun dalam urutan; di luar batas mengembalikan salinan tetap. */
export function moveHomeSection(
  order: HomeSectionId[],
  id: HomeSectionId,
  direction: -1 | 1,
): HomeSectionId[] {
  const index = order.indexOf(id);
  if (index < 0) return [...order];
  const target = index + direction;
  if (target < 0 || target >= order.length) return [...order];
  const next = [...order];
  [next[index], next[target]] = [next[target], next[index]];
  return next;
}
