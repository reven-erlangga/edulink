/**
 * Offline Attendance Queue (IndexedDB) — plans/12-offline-sync.md
 * Stores attendance batches locally when offline and syncs with idempotencyKey when online.
 */

export interface OfflineAttendanceItem {
  studentId: string;
  status: 'present' | 'sick' | 'permit' | 'absent' | 'late';
  recordedAt: string;
  notes?: string;
}

export interface PendingAttendanceBatch {
  idempotencyKey: string;
  schoolId: string;
  sessionId: string;
  items: OfflineAttendanceItem[];
  createdAt: string;
}

const DB_NAME = 'edulink_offline_v1';
const STORE_NAME = 'attendance_queue';

function openDb(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, 1);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(STORE_NAME)) {
        db.createObjectStore(STORE_NAME, { keyPath: 'idempotencyKey' });
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

export async function enqueueAttendanceBatch(batch: PendingAttendanceBatch): Promise<void> {
  const db = await openDb();
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, 'readwrite');
    tx.objectStore(STORE_NAME).put(batch);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
}

export async function listPendingBatches(): Promise<PendingAttendanceBatch[]> {
  const db = await openDb();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, 'readonly');
    const req = tx.objectStore(STORE_NAME).getAll();
    req.onsuccess = () => resolve((req.result as PendingAttendanceBatch[]) ?? []);
    req.onerror = () => reject(req.error);
  });
}

export async function removePendingBatch(idempotencyKey: string): Promise<void> {
  const db = await openDb();
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, 'readwrite');
    tx.objectStore(STORE_NAME).delete(idempotencyKey);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
}

export async function syncPendingAttendance(endpoint = '/api/attendance/sync'): Promise<{
  synced: number;
  failed: number;
}> {
  if (typeof navigator !== 'undefined' && !navigator.onLine) {
    return { synced: 0, failed: 0 };
  }
  const batches = await listPendingBatches();
  let synced = 0;
  let failed = 0;
  for (const batch of batches) {
    try {
      const res = await fetch(endpoint, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(batch),
      });
      if (res.ok) {
        await removePendingBatch(batch.idempotencyKey);
        synced += 1;
      } else {
        failed += 1;
      }
    } catch {
      failed += 1;
    }
  }
  return { synced, failed };
}
