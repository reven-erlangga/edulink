/**
 * Antrean offline IndexedDB generik (plans/30 §7, mengikuti plans/12 §12.2).
 * Dipakai app teacher untuk presensi & nilai; app education tidak memakainya.
 */

export interface AttendanceQueueItem {
  id: string;
  kind: 'attendance';
  classId: string;
  date: string;
  sessionId: string | null;
  items: Array<{ studentId: string; status: string; note: string; source?: 'manual' | 'voice' }>;
  submittedAt: number;
  attempts: number;
  lastError?: string;
  /** Epoch ms kapan item boleh dicoba lagi (retry backoff). */
  nextAttemptAt?: number;
}

export interface GradeQueueItem {
  id: string;
  kind: 'grades';
  assessmentId: string;
  entries: Array<{ studentId: string; score: number }>;
  submittedAt: number;
  attempts: number;
  lastError?: string;
  nextAttemptAt?: number;
}

/** Exponential backoff: 30s, 60s, 2m, 4m ... maksimum 30 menit. */
export function retryBackoffMs(attempts: number): number {
  return Math.min(30 * 60_000, 30_000 * 2 ** Math.max(0, attempts - 1));
}

/** True bila item boleh dicoba (belum masuk jendela backoff). */
export function canRetry(item: { nextAttemptAt?: number }, now = Date.now()): boolean {
  return !item.nextAttemptAt || item.nextAttemptAt <= now;
}

const DB_NAME = 'edulink-offline';
const DB_VERSION = 1;

let dbPromise: Promise<IDBDatabase> | null = null;

function openDb(): Promise<IDBDatabase> {
  dbPromise ??= new Promise<IDBDatabase>((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => {
      const db = req.result;
      for (const store of ['attendance_queue', 'grade_queue']) {
        if (!db.objectStoreNames.contains(store)) db.createObjectStore(store, { keyPath: 'id' });
      }
      for (const store of ['roster_cache', 'timetable_cache']) {
        if (!db.objectStoreNames.contains(store)) db.createObjectStore(store, { keyPath: 'key' });
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
  return dbPromise;
}

async function withStore<T>(
  store: string,
  mode: IDBTransactionMode,
  run: (s: IDBObjectStore) => IDBRequest<T>,
): Promise<T> {
  const db = await openDb();
  return new Promise<T>((resolve, reject) => {
    const tx = db.transaction(store, mode);
    const req = run(tx.objectStore(store));
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

export const attendanceQueue = {
  add: (item: AttendanceQueueItem) => withStore('attendance_queue', 'readwrite', (s) => s.put(item)),
  list: () =>
    withStore<AttendanceQueueItem[]>('attendance_queue', 'readonly', (s) => s.getAll() as IDBRequest<AttendanceQueueItem[]>),
  remove: (id: string) => withStore('attendance_queue', 'readwrite', (s) => s.delete(id)),
  count: async () => (await attendanceQueue.list()).length,
};

export const gradeQueue = {
  add: (item: GradeQueueItem) => withStore('grade_queue', 'readwrite', (s) => s.put(item)),
  list: () =>
    withStore<GradeQueueItem[]>('grade_queue', 'readonly', (s) => s.getAll() as IDBRequest<GradeQueueItem[]>),
  remove: (id: string) => withStore('grade_queue', 'readwrite', (s) => s.delete(id)),
  count: async () => (await gradeQueue.list()).length,
};

export async function pendingCounts(): Promise<{ attendance: number; grades: number }> {
  const [attendance, grades] = await Promise.all([attendanceQueue.count(), gradeQueue.count()]);
  return { attendance, grades };
}

export async function cacheRoster(key: string, roster: unknown): Promise<void> {
  await withStore('roster_cache', 'readwrite', (s) => s.put({ key, roster, cachedAt: Date.now() }));
}

export async function cacheTimetable(key: string, slots: unknown): Promise<void> {
  await withStore('timetable_cache', 'readwrite', (s) => s.put({ key, slots, cachedAt: Date.now() }));
}
