import { expect } from '@playwright/test';
import { test } from '../fixtures/test';

/**
 * E2E antrean offline education app (submisi tugas + jawaban ujian):
 * siswa offline → kumpulkan tugas & jawab soal → antrean IndexedDB terisi →
 * online kembali → auto-sync terkirim (terbukti di backend via API).
 *
 * Offline disimulasikan di level halaman: `navigator.onLine` dipalsukan dan
 * `fetch` ditolak selama flag `__e2eOffline` aktif (pola sama seperti
 * kegagalan jaringan nyata bagi kode app: gql melempar TypeError).
 *
 * Prasyarat: backend :8101, education :4324, Lightpanda :9222.
 * Jalankan: pnpm exec e2e run tests/offline-education-queue.e2e.ts
 */

const BACKEND = process.env.EDULINK_BACKEND_URL ?? 'http://localhost:8100/graphql';
const EDUCATION_ORIGIN = process.env.EDUCATION_APP_URL ?? 'http://localhost:4324';
const CLIENT_ORIGIN = process.env.CLIENT_APP_URL ?? 'http://localhost:4321';
const PWD = 'demo-password';
const MARK = `E2E-OF-${Date.now()}`;

async function gql(query: string, variables?: any, token?: string) {
  const res = await fetch(BACKEND, {
    method: 'POST',
    headers: {
      'content-type': 'application/json',
      ...(token ? { authorization: `Bearer ${token}` } : {}),
    },
    body: JSON.stringify({ query, variables }),
  });
  return res.json();
}

async function login(email: string): Promise<string> {
  const r = await gql('mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }', {
    a: { subdomain: 'demo', email, password: PWD },
  });
  if (!r.data?.authLogin?.accessToken) throw new Error(`login gagal ${email}: ${JSON.stringify(r.errors)}`);
  return r.data.authLogin.accessToken;
}

/** Sesi BFF nyata (cookie httpOnly) untuk email demo — pengganti suntik localStorage. */
async function injectSession(page: any, email: string): Promise<void> {
  const res = await page.request.post(`${CLIENT_ORIGIN}/api/auth/login`, {
    form: { identifier: email, password: PWD },
    maxRedirects: 0,
  });
  if (res.status() !== 303) throw new Error(`BFF login ${email} gagal: HTTP ${res.status()}`);
}

async function bodyIncludes(page: any, text: string, timeoutMs = 30_000): Promise<boolean> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const found = await page
      .evaluate((t: string) => document.body?.innerText?.includes(t) ?? false, text)
      .catch(() => false);
    if (found) return true;
    await new Promise((r) => setTimeout(r, 1_000));
  }
  return false;
}

/** Pasang jebakan offline (sekali) lalu aktif/nonaktifkan lewat flag. */
async function setOffline(page: any, offline: boolean): Promise<void> {
  await page.evaluate((off: boolean) => {
    const w = window as any;
    if (!w.__e2eOfflineInstalled) {
      w.__e2eOfflineInstalled = true;
      w.__e2eOffline = false;
      const origFetch = window.fetch.bind(window);
      window.fetch = ((...args: any[]) =>
        w.__e2eOffline ? Promise.reject(new TypeError('Failed to fetch')) : origFetch(...(args as any))) as any;
      Object.defineProperty(navigator, 'onLine', { configurable: true, get: () => !w.__e2eOffline });
    }
    w.__e2eOffline = off;
    window.dispatchEvent(new Event(off ? 'offline' : 'online'));
    return true;
  }, offline);
}

/** Jumlah antrean IndexedDB app (`edulink-offline`). -1 = store belum ada. */
async function queueCount(page: any, store: string): Promise<number> {
  return page.evaluate(
    (s: string) =>
      new Promise<number>((resolve, reject) => {
        const req = indexedDB.open('edulink-offline');
        req.onsuccess = () => {
          const db = req.result;
          if (!db.objectStoreNames.contains(s)) return resolve(-1);
          const c = db.transaction(s, 'readonly').objectStore(s).count();
          c.onsuccess = () => resolve(c.result);
          c.onerror = () => reject(c.error);
        };
        req.onerror = () => reject(req.error);
      }),
    store,
  );
}

async function waitQueueCount(page: any, store: string, want: number, timeoutMs = 45_000): Promise<number> {
  const deadline = Date.now() + timeoutMs;
  let last = -999;
  while (Date.now() < deadline) {
    last = await queueCount(page, store).catch(() => -998);
    if (last === want) return last;
    await new Promise((r) => setTimeout(r, 1_500));
  }
  return last;
}

interface Fixture { assignmentId: string; assignmentTitle: string; examId: string; classId: string }

let fixturePromise: Promise<Fixture> | undefined;
function ensureFixture(): Promise<Fixture> {
  fixturePromise ??= (async () => {
    const guruTok = await login('teacher@demo.sch.id');
    const clsRes = await gql('query { classes { id name } }', undefined, guruTok);
    const cls = (clsRes.data?.classes ?? []).find((c: any) => c.name === '7A Demo') ?? clsRes.data?.classes?.[0];
    if (!cls) throw new Error(`kelas guru tidak ditemukan: ${JSON.stringify(clsRes.errors)}`);

    const assignmentTitle = `Tugas Offline E2E ${MARK}`;
    const created = await gql(
      'mutation($sid: ID, $cid: ID!, $t: String!) { createAssignment(schoolId: $sid, classId: $cid, title: $t, description: "E2E offline queue") { id } }',
      { sid: null, cid: cls.id, t: assignmentTitle },
      guruTok,
    );
    const assignmentId = created.data?.createAssignment?.id;
    if (!assignmentId) throw new Error(`createAssignment gagal: ${JSON.stringify(created.errors)}`);

    const now = new Date();
    const exam = await gql(
      'mutation($c: ID!, $t: String!, $s: String!, $e: String!, $d: Int!) { createExam(classId: $c, title: $t, startAt: $s, endAt: $e, durationMinutes: $d, showResult: true) { id } }',
      {
        c: cls.id, t: `Ujian Offline E2E ${MARK}`,
        s: new Date(now.getTime() - 60_000).toISOString(),
        e: new Date(now.getTime() + 3_600_000).toISOString(), d: 10,
      },
      guruTok,
    );
    const examId = exam.data?.createExam?.id;
    if (!examId) throw new Error(`createExam gagal: ${JSON.stringify(exam.errors)}`);
    const q = await gql(
      'mutation($e: ID!, $p: String!, $pts: Float!, $opts: [ExamOptionInput!]!) { addExamQuestion(examId: $e, prompt: $p, points: $pts, options: $opts) { id } }',
      { e: examId, p: '2 + 2 = ?', pts: 100.0, opts: [{ label: '3', isCorrect: false }, { label: '4', isCorrect: true }] },
      guruTok,
    );
    if (q.errors) throw new Error(`addExamQuestion gagal: ${JSON.stringify(q.errors)}`);
    const pub = await gql('mutation($e: ID!) { publishExam(examId: $e) { id status } }', { e: examId }, guruTok);
    if (pub.errors) throw new Error(`publishExam gagal: ${JSON.stringify(pub.errors)}`);

    return { assignmentId, assignmentTitle, examId, classId: cls.id };
  })();
  return fixturePromise;
}

test('offline: submisi tugas masuk antrean IndexedDB lalu terkirim otomatis saat online', async ({ page }) => {
  const fx = await ensureFixture();
  const siswaTok = await login('student@demo.sch.id');
  await injectSession(page, 'student@demo.sch.id');
  await page.goto(`${EDUCATION_ORIGIN}/assignments/${fx.assignmentId}`);
  if (!(await bodyIncludes(page, fx.assignmentTitle, 30_000))) {
    throw new Error('detail tugas tidak tampil di education app siswa');
  }
  await page.locator('textarea').fill(`Jawaban offline ${MARK}`);
  await setOffline(page, true);
  await page.evaluate(() => {
    const b = Array.from(document.querySelectorAll('button')).find((x) => (x.textContent || '').trim() === 'Kumpulkan');
    (b as HTMLElement | null)?.click();
    return !!b;
  });
  if (!(await bodyIncludes(page, 'submisi tersimpan di perangkat', 20_000))) {
    throw new Error('banner offline submisi tidak tampil');
  }
  const queued = await waitQueueCount(page, 'submission_queue', 1, 20_000);
  expect(queued).toBe(1);

  await setOffline(page, false);
  const ok = await bodyIncludes(page, 'Sudah dikumpulkan', 45_000);
  if (!ok) throw new Error('submisi offline tidak terkirim otomatis setelah online lagi');

  const mine = await gql(
    'query($id: ID!) { mySubmissions(assignmentId: $id) { id content } }',
    { id: fx.assignmentId },
    siswaTok,
  );
  const content = mine.data?.mySubmissions?.[0]?.content ?? '';
  expect(content).toContain(MARK);
});

test('offline: jawaban ujian masuk antrean lalu terkirim otomatis saat online dan bisa submit', async ({ page }) => {
  const fx = await ensureFixture();
  const siswaTok = await login('student@demo.sch.id');
  await injectSession(page, 'student@demo.sch.id');
  await page.goto(`${EDUCATION_ORIGIN}/exams/${fx.examId}`);
  if (!(await bodyIncludes(page, '2 + 2 = ?', 5_000).catch(() => false))) {
    // Halaman intro dulu: mulai ujian dari UI.
    const started = await bodyIncludes(page, 'Mulai Ujian', 30_000);
    if (!started) throw new Error('tombol Mulai Ujian tidak tampil');
    await page.evaluate(() => {
      const b = Array.from(document.querySelectorAll('button')).find((x) => (x.textContent || '').trim() === 'Mulai Ujian');
      (b as HTMLElement | null)?.click();
      return !!b;
    });
  }
  if (!(await bodyIncludes(page, '2 + 2 = ?', 30_000))) {
    throw new Error('soal ujian tidak tampil setelah start');
  }

  await setOffline(page, true);
  await page.evaluate(() => {
    const b = Array.from(document.querySelectorAll('button.exam-opt')).find((x) => (x.textContent || '').includes('4'));
    (b as HTMLElement | null)?.click();
    return !!b;
  });
  if (!(await bodyIncludes(page, 'jawaban tersimpan di perangkat', 20_000))) {
    throw new Error('banner jawaban queued tidak tampil saat offline');
  }
  const queued = await waitQueueCount(page, 'exam_answer_queue', 1, 20_000);
  expect(queued).toBe(1);

  await setOffline(page, false);
  const drained = await waitQueueCount(page, 'exam_answer_queue', 0, 60_000);
  if (drained !== 0) {
    const dump = await page.evaluate(async (clientOrigin: string) => {
      const items: any[] = await new Promise((resolve, reject) => {
        const r = indexedDB.open('edulink-offline');
        r.onsuccess = () => {
          const g = r.result.transaction('exam_answer_queue', 'readonly').objectStore('exam_answer_queue').getAll();
          g.onsuccess = () => resolve(g.result);
          g.onerror = () => reject(g.error);
        };
        r.onerror = () => reject(r.error);
      });
      const hasSession = await fetch(`${clientOrigin}/api/auth/sessions`, { credentials: 'include' })
        .then((r) => r.ok)
        .catch(() => false);
      return JSON.stringify({
        onLine: navigator.onLine,
        hasToken: hasSession,
        items: items.map((i) => ({ attemptId: i.attemptId, questionId: i.questionId, optionId: i.optionId, attempts: i.attempts, lastError: i.lastError, nextInMs: i.nextAttemptAt ? i.nextAttemptAt - Date.now() : null })),
      });
    }, CLIENT_ORIGIN).catch((e: any) => `dump gagal: ${e}`);
    throw new Error(`antrean ujian tidak terkuras. dump=${dump}`);
  }
  expect(drained).toBe(0);

  await page.evaluate(() => {
    const b = Array.from(document.querySelectorAll('button')).find((x) => (x.textContent || '').trim() === 'Kumpulkan Ujian');
    (b as HTMLElement | null)?.click();
    return !!b;
  });
  await new Promise((r) => setTimeout(r, 1_500));
  await page.evaluate(() => {
    const b = Array.from(document.querySelectorAll('button')).find((x) => (x.textContent || '').trim() === 'Ya, kumpulkan');
    (b as HTMLElement | null)?.click();
    return !!b;
  });
  const done = await bodyIncludes(page, 'Ujian selesai', 45_000);
  if (!done) throw new Error('ujian tidak selesai setelah submit pasca-sync');

  const att = await gql(
    'query($e: ID!) { myExam(examId: $e) { attemptStatus score } }',
    { e: fx.examId },
    siswaTok,
  );
  const a = att.data?.myExam;
  expect(a?.attemptStatus).toBe('submitted');
  expect(Number(a?.score ?? -1)).toBe(100);

  // Bersihkan ujian e2e (idle best-effort).
  const guruTok = await login('teacher@demo.sch.id');
  await gql('mutation($e: ID!) { deleteExam(examId: $e) }', { e: fx.examId }, guruTok).catch(() => null);
});
