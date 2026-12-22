/**
 * Antrean offline IndexedDB generik (plans/30 §7, mengikuti plans/12 §12.2).
 * Dipakai app teacher untuk presensi, nilai & pembuatan tugas; app education tidak memakainya.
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

/** Payload createAssignment yang bisa dikirim tertunda saat offline (teacher app). */
export interface AssignmentCreatePayload {
  schoolId: string | null;
  classId: string;
  subjectId: string | null;
  title: string;
  description: string | null;
  dueAt: string | null;
  maxScore: number;
  attachmentUrl: string | null;
}

export interface AssignmentQueueItem {
  id: string;
  kind: 'assignment_create';
  payload: AssignmentCreatePayload;
  submittedAt: number;
  attempts: number;
  lastError?: string;
  nextAttemptAt?: number;
}

/** Submisi tugas siswa yang menunggu kirim (education app, offline). */
export interface SubmissionQueueItem {
  id: string;
  kind: 'assignment_submit';
  assignmentId: string;
  content: string | null;
  /** URL lampiran yang sudah ter-upload (null bila belum / tanpa file). */
  attachmentUrl: string | null;
  /** File lampiran yang disimpan apa adanya di IndexedDB bila belum ter-upload. */
  file?: Blob;
  fileName?: string;
  submittedAt: number;
  attempts: number;
  lastError?: string;
  nextAttemptAt?: number;
}

/** Jawaban ujian yang menunggu autosave (education app, offline). Satu entri per soal. */
export interface ExamAnswerQueueItem {
  id: string;
  kind: 'exam_answer';
  attemptId: string;
  questionId: string;
  optionId: string | null;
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
const DB_VERSION = 3;

let dbPromise: Promise<IDBDatabase> | null = null;

function openDb(): Promise<IDBDatabase> {
  dbPromise ??= new Promise<IDBDatabase>((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => {
      const db = req.result;
      for (const store of ['attendance_queue', 'grade_queue', 'assignment_queue', 'submission_queue', 'exam_answer_queue']) {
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

export const assignmentQueue = {
  add: (item: AssignmentQueueItem) => withStore('assignment_queue', 'readwrite', (s) => s.put(item)),
  list: () =>
    withStore<AssignmentQueueItem[]>('assignment_queue', 'readonly', (s) => s.getAll() as IDBRequest<AssignmentQueueItem[]>),
  remove: (id: string) => withStore('assignment_queue', 'readwrite', (s) => s.delete(id)),
  count: async () => (await assignmentQueue.list()).length,
};

export const submissionQueue = {
  add: (item: SubmissionQueueItem) => withStore('submission_queue', 'readwrite', (s) => s.put(item)),
  list: () =>
    withStore<SubmissionQueueItem[]>('submission_queue', 'readonly', (s) => s.getAll() as IDBRequest<SubmissionQueueItem[]>),
  remove: (id: string) => withStore('submission_queue', 'readwrite', (s) => s.delete(id)),
  count: async () => (await submissionQueue.list()).length,
};

export const examAnswerQueue = {
  add: (item: ExamAnswerQueueItem) => withStore('exam_answer_queue', 'readwrite', (s) => s.put(item)),
  list: () =>
    withStore<ExamAnswerQueueItem[]>('exam_answer_queue', 'readonly', (s) => s.getAll() as IDBRequest<ExamAnswerQueueItem[]>),
  remove: (id: string) => withStore('exam_answer_queue', 'readwrite', (s) => s.delete(id)),
  count: async () => (await examAnswerQueue.list()).length,
  /** Satu jawaban terbaru per soal: hapus entri lama untuk attempt+soal yang sama. */
  async putForQuestion(item: ExamAnswerQueueItem): Promise<void> {
    const existing = (await examAnswerQueue.list()).filter(
      (i) => i.attemptId === item.attemptId && i.questionId === item.questionId,
    );
    for (const old of existing) await examAnswerQueue.remove(old.id);
    await examAnswerQueue.add(item);
  },
};

export async function pendingCounts(): Promise<{
  attendance: number; grades: number; assignments: number; submissions: number; examAnswers: number;
}> {
  const [attendance, grades, assignments, submissions, examAnswers] = await Promise.all([
    attendanceQueue.count(), gradeQueue.count(), assignmentQueue.count(),
    submissionQueue.count(), examAnswerQueue.count(),
  ]);
  return { attendance, grades, assignments, submissions, examAnswers };
}

export async function cacheRoster(key: string, roster: unknown): Promise<void> {
  await withStore('roster_cache', 'readwrite', (s) => s.put({ key, roster, cachedAt: Date.now() }));
}

export async function cacheTimetable(key: string, slots: unknown): Promise<void> {
  await withStore('timetable_cache', 'readwrite', (s) => s.put({ key, slots, cachedAt: Date.now() }));
}
