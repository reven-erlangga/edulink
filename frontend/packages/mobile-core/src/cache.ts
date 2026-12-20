/**
 * Cache baca offline ringan (localStorage). Sumber kebenaran tetap database:
 * saat online SELALU fetch jaringan (network-first) agar UI langsung sinkron
 * dengan database; cache hanya fallback ketika offline/jaringan gagal.
 */
const PREFIX = 'edulink_cache:';

export interface CachedEntry<T> {
  value: T;
  cachedAt: number;
}

export function readCache<T>(key: string): CachedEntry<T> | null {
  try {
    const raw = localStorage.getItem(PREFIX + key);
    if (!raw) return null;
    return JSON.parse(raw) as CachedEntry<T>;
  } catch {
    return null;
  }
}

export function writeCache<T>(key: string, value: T): void {
  try {
    localStorage.setItem(PREFIX + key, JSON.stringify({ value, cachedAt: Date.now() }));
  } catch {
    /* storage penuh/diblokir — abaikan */
  }
}

export function clearCache(prefix = ''): void {
  try {
    for (const k of Object.keys(localStorage)) {
      if (k.startsWith(PREFIX + prefix)) localStorage.removeItem(k);
    }
  } catch {
    /* abaikan */
  }
}

/**
 * Ambil data langsung dari database saat online; simpan ke cache sebagai
 * cadangan offline. Bila jaringan gagal/offline, kembalikan cache terakhir.
 * Tidak ada lagi stale-while-revalidate yang membuat UI tertinggal dari DB.
 */
export async function cachedFetch<T>(key: string, fetcher: () => Promise<T>): Promise<T> {
  const online = typeof navigator === 'undefined' ? true : navigator.onLine;
  const hit = readCache<T>(key);
  if (online !== false) {
    try {
      const value = await fetcher();
      writeCache(key, value);
      return value;
    } catch (e) {
      if (hit) return hit.value;
      throw e;
    }
  }
  if (hit) return hit.value;
  throw new Error('Offline dan data belum pernah tersimpan');
}
