import { expect } from '@playwright/test';
import { test } from '../fixtures/test';
import { execFileSync } from 'node:child_process';
import { existsSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

/**
 * E2E relasi nyata guru → siswa → orang tua → admin (backend):
 * guru membuat tugas + upload video → siswa mengumpulkan & menonton dari
 * education app → orang tua melihat submission anaknya (terbatas) →
 * pengumuman audience parent terfilter per role.
 *
 * Prasyarat: backend :8101, education :4324, MinIO :9500, Lightpanda :9222, ffmpeg.
 * Jalankan: pnpm exec e2e run tests/relasi-guru-siswa-ortu.e2e.ts
 */

const BACKEND = process.env.EDULINK_BACKEND_URL ?? 'http://localhost:8100/graphql';
const API_ORIGIN = new URL(BACKEND).origin;
const EDUCATION_ORIGIN = process.env.EDUCATION_APP_URL ?? 'http://localhost:4324';
const CLIENT_ORIGIN = process.env.CLIENT_APP_URL ?? 'http://localhost:4321';
const PWD = 'demo-password';
const MARK = `E2E-${Date.now()}`;

function fixtureVideo(): string {
  const out = join(tmpdir(), 'edulink-e2e-sample.mp4');
  if (!existsSync(out)) {
    execFileSync(
      'ffmpeg',
      ['-y', '-v', 'error', '-f', 'lavfi', '-i', 'testsrc=duration=8:size=640x360:rate=15',
        '-c:v', 'libx264', '-pix_fmt', 'yuv420p', out],
      { stdio: 'pipe' },
    );
  }
  return out;
}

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

/** Sesi BFF nyata (cookie httpOnly) untuk email demo — pengganti suntik localStorage. */
async function injectSession(page: any, email: string): Promise<void> {
  const res = await page.request.post(`${CLIENT_ORIGIN}/api/auth/login`, {
    form: { identifier: email, password: PWD },
    maxRedirects: 0,
  });
  if (res.status() !== 303) throw new Error(`BFF login ${email} gagal: HTTP ${res.status()}`);
}

interface Fixture {
  assignmentId: string;
  assignmentTitle: string;
  classId: string;
  videoId: string;
  videoTitle: string;
}

let fixturePromise: Promise<Fixture> | undefined;
const videoIdsToClean: string[] = [];

/** Guru: buat tugas + upload video untuk kelas 7A Demo (sekali per run). */
function ensureFixture(): Promise<Fixture> {
  fixturePromise ??= (async () => {
    const token = await login('teacher@demo.sch.id');
    const clsRes = await gql('query { classes { id name } }', undefined, token);
    const cls = (clsRes.data?.classes ?? []).find((c: any) => c.name === '7A Demo') ?? clsRes.data?.classes?.[0];
    if (!cls) throw new Error(`kelas guru tidak ditemukan: ${JSON.stringify(clsRes.errors)}`);

    const assignmentTitle = `Tugas Relasi E2E ${MARK}`;
    const created = await gql(
      'mutation($sid: ID, $cid: ID!, $t: String!) { createAssignment(schoolId: $sid, classId: $cid, title: $t, description: "Tugas relasi e2e") { id } }',
      { sid: null, cid: cls.id, t: assignmentTitle },
      token,
    );
    const assignmentId = created.data?.createAssignment?.id;
    if (!assignmentId) throw new Error(`createAssignment gagal: ${JSON.stringify(created.errors)}`);

    const form = new FormData();
    form.set('classId', cls.id);
    const videoTitle = `Video Relasi E2E ${MARK}`;
    form.set('title', videoTitle);
    const bytes = await import('node:fs/promises').then((fs) => fs.readFile(fixtureVideo()));
    form.set('file', new Blob([bytes], { type: 'video/mp4' }), 'sample.mp4');
    const up = await fetch(`${API_ORIGIN}/videos?wait=true`, {
      method: 'POST',
      headers: { authorization: `Bearer ${token}` },
      body: form,
    });
    const video = await up.json();
    if (up.status !== 200 || video.status !== 'ready') {
      throw new Error(`upload video guru gagal: ${up.status} ${JSON.stringify(video).slice(0, 200)}`);
    }
    videoIdsToClean.push(video.id);
    return { assignmentId, assignmentTitle, classId: cls.id, videoId: video.id, videoTitle };
  })();
  return fixturePromise;
}

test('siswa: melihat tugas guru dan mengumpulkan dari education app', async ({ page }) => {
  const fx = await ensureFixture();
  const token = await login('student@demo.sch.id');
  await injectSession(page, 'student@demo.sch.id');
  await page.goto(`${EDUCATION_ORIGIN}/assignments`);
  if (!(await bodyIncludes(page, fx.assignmentTitle, 30_000))) {
    throw new Error(`tugas "${fx.assignmentTitle}" tidak tampil di education app siswa`);
  }
  await page.evaluate((id: string) => {
    const a = Array.from(document.querySelectorAll('a')).find((x) => x.getAttribute('href')?.includes(id));
    (a as HTMLElement | null)?.click();
    return !!a;
  }, fx.assignmentId);
  await new Promise((r) => setTimeout(r, 2_500));
  await page.locator('textarea').fill('Jawaban e2e dari siswa demo.');
  await page.evaluate(() => {
    const b = Array.from(document.querySelectorAll('button')).find((x) => (x.textContent || '').trim() === 'Kumpulkan');
    (b as HTMLElement | null)?.click();
    return !!b;
  });
  const ok = await bodyIncludes(page, 'Sudah dikumpulkan', 30_000);
  if (!ok) throw new Error('status Sudah dikumpulkan tidak tampil setelah siswa submit');
});

test('siswa: halaman Video Pembelajaran menampilkan video guru', async ({ page }) => {
  const fx = await ensureFixture();
  const token = await login('student@demo.sch.id');
  await injectSession(page, 'student@demo.sch.id');
  await page.goto(`${EDUCATION_ORIGIN}/videos`);
  if (!(await bodyIncludes(page, fx.videoTitle, 30_000))) {
    throw new Error(`video "${fx.videoTitle}" tidak tampil di education app siswa`);
  }
});

test('orang tua: hanya melihat submission anaknya; pengumuman parent terfilter', async () => {
  const fx = await ensureFixture();
  const guruTok = await login('teacher@demo.sch.id');
  const parentTok = await login('parent@demo.sch.id');
  const siswaTok = await login('student@demo.sch.id');

  // Submission siswa (dari test sebelumnya) terlihat oleh parent — dan hanya milik anaknya.
  const subs = await gql(
    'query($id: ID!) { assignmentSubmissions(assignmentId: $id) { studentId studentName content score } }',
    { id: fx.assignmentId },
    parentTok,
  );
  const rows = subs.data?.assignmentSubmissions ?? [];
  if (rows.length !== 1) throw new Error(`parent harus melihat tepat 1 submission anak, dapat ${rows.length}: ${JSON.stringify(subs.errors ?? rows)}`);
  if (!String(rows[0].content ?? '').includes('Jawaban e2e')) throw new Error(`konten submission anak salah: ${JSON.stringify(rows[0])}`);

  // Pengumuman khusus parent: terlihat ortu, tidak terlihat siswa.
  const created = await gql(
    'mutation($t: String!, $b: String!) { createAnnouncement(title: $t, body: $b, audience: "parent") { id } }',
    { t: `Pengumuman E2E ${MARK}`, b: 'Khusus orang tua' },
    guruTok,
  );
  if (!created.data?.createAnnouncement?.id) throw new Error(`createAnnouncement gagal: ${JSON.stringify(created.errors)}`);
  const parentList = await gql('query { announcements { title audience } }', undefined, parentTok);
  const siswaList = await gql('query { announcements { title audience } }', undefined, siswaTok);
  if (!(parentList.data?.announcements ?? []).some((a: any) => a.title === `Pengumuman E2E ${MARK}`)) {
    throw new Error('ortu tidak melihat pengumuman audience parent');
  }
  if ((siswaList.data?.announcements ?? []).some((a: any) => a.title === `Pengumuman E2E ${MARK}`)) {
    throw new Error('siswa BISA melihat pengumuman audience parent — filter bocor');
  }
});

test('relasi ujian: guru buat ujian → siswa kerjakan → ortu lihat hasil anak', async ({ page }) => {
  const fx = await ensureFixture();
  const guruTok = await login('teacher@demo.sch.id');
  const siswaTok = await login('student@demo.sch.id');
  const ortuTok = await login('parent@demo.sch.id');

  const now = new Date();
  const startAt = new Date(now.getTime() - 60_000).toISOString();
  const endAt = new Date(now.getTime() + 3_600_000).toISOString();
  const createdExam = await gql(
    'mutation($c: ID!, $t: String!, $s: String!, $e: String!, $d: Int!) { createExam(classId: $c, title: $t, startAt: $s, endAt: $e, durationMinutes: $d, showResult: true) { id } }',
    { c: fx.classId, t: `Ujian Relasi E2E ${MARK}`, s: startAt, e: endAt, d: 10 },
    guruTok,
  );
  const examId = createdExam.data?.createExam?.id;
  if (!examId) throw new Error(`createExam gagal: ${JSON.stringify(createdExam.errors)}`);

  const addQ = 'mutation($e: ID!, $p: String!, $pts: Float!, $opts: [ExamOptionInput!]!) { addExamQuestion(examId: $e, prompt: $p, points: $pts, options: $opts) { id options { id isCorrect } } }';
  const q = await gql(addQ, {
    e: examId, p: '2 + 2 = ?', pts: 100.0,
    opts: [{ label: '3', isCorrect: false }, { label: '4', isCorrect: true }],
  }, guruTok);
  if (q.errors) throw new Error(`addExamQuestion gagal: ${JSON.stringify(q.errors)}`);
  const correctOpt = q.data.addExamQuestion.options.find((o: any) => o.isCorrect).id;

  const pub = await gql('mutation($e: ID!) { publishExam(examId: $e) { id status } }', { e: examId }, guruTok);
  if (pub.errors) throw new Error(`publishExam gagal: ${JSON.stringify(pub.errors)}`);

  const start = await gql(
    'mutation($e: ID!) { startExamAttempt(examId: $e) { id status } }',
    { e: examId },
    siswaTok,
  );
  const attemptId = start.data?.startExamAttempt?.id;
  if (!attemptId) throw new Error(`startExamAttempt gagal: ${JSON.stringify(start.errors)}`);

  const saved = await gql(
    'mutation($a: ID!, $q: ID!, $o: ID) { saveExamAnswer(attemptId: $a, questionId: $q, optionId: $o) { saved } }',
    { a: attemptId, q: q.data.addExamQuestion.id, o: correctOpt },
    siswaTok,
  );
  if (saved.errors) throw new Error(`saveExamAnswer gagal: ${JSON.stringify(saved.errors)}`);
  const submitted = await gql('mutation($a: ID!) { submitExamAttempt(attemptId: $a) { attemptId status score } }', { a: attemptId }, siswaTok);
  if (submitted.errors) throw new Error(`submitExamAttempt gagal: ${JSON.stringify(submitted.errors)}`);

  // Orang tua melihat ujian + skor anaknya sendiri.
  const kids = await gql('query { myChildren { id } }', undefined, ortuTok);
  const childId = kids.data?.myChildren?.[0]?.id;
  if (!childId) throw new Error('ortu tidak punya anak tertaut');
  const parentExams = await gql(
    'query($sid: ID!) { myExams(studentId: $sid) { id title score maxScore attemptStatus canStart } }',
    { sid: childId },
    ortuTok,
  );
  const mine = (parentExams.data?.myExams ?? []).find((x: any) => x.id === examId);
  if (!mine) throw new Error(`ujian tidak tampil untuk ortu: ${JSON.stringify(parentExams.errors ?? parentExams.data)}`);
  if (mine.score !== 100) throw new Error(`skor anak dari kacamata ortu salah: ${JSON.stringify(mine)}`);
  if (mine.canStart !== false) throw new Error('ortu tidak boleh bisa mulai ujian (canStart harus false)');

  // Ortu tidak bisa mengintip siswa lain.
  const other = await gql('query($sid: ID!) { myExams(studentId: $sid) { id } }', { sid: '00000000-0000-0000-0000-000000000001' }, ortuTok);
  if (!other.errors) throw new Error('ortu bisa melihat ujian siswa acak — batasan bocor');

  // Browser: halaman Ujian ortu menampilkan ujian anak + skornya (read-only).
  await injectSession(page, 'parent@demo.sch.id');
  await page.goto(`${EDUCATION_ORIGIN}/exams`);
  if (!(await bodyIncludes(page, `Ujian Relasi E2E ${MARK}`, 30_000))) {
    throw new Error('ujian anak tidak tampil di education app ortu');
  }
  if (!(await bodyIncludes(page, '100', 10_000))) {
    throw new Error('skor anak tidak tampil di halaman Ujian ortu');
  }
});

test('relasi materi: guru upload materi → siswa & ortu melihatnya di education app', async ({ page }) => {
  const fx = await ensureFixture();
  const guruTok = await login('teacher@demo.sch.id');

  // Upload file materi lewat endpoint yang sama dengan teacher app.
  const upForm = new FormData();
  upForm.set('file', new Blob(['materi e2e'], { type: 'text/plain' }), 'materi-e2e.txt');
  const up = await fetch(`${API_ORIGIN}/uploads/material`, {
    method: 'POST',
    headers: { authorization: `Bearer ${guruTok}` },
    body: upForm,
  });
  const uploaded = await up.json();
  if (up.status !== 200) throw new Error(`upload materi gagal: ${up.status} ${JSON.stringify(uploaded).slice(0, 200)}`);

  const materialTitle = `Materi Relasi E2E ${MARK}`;
  const created = await gql(
    'mutation($cid: ID!, $t: String!, $vid: ID, $atts: [MaterialAttachmentInput!]) { createMaterial(classId: $cid, title: $t, videoId: $vid, attachments: $atts) { id } }',
    {
      cid: fx.classId,
      t: materialTitle,
      vid: fx.videoId,
      atts: [{ key: uploaded.key, name: uploaded.name, mime: uploaded.mime, size: uploaded.size }],
    },
    guruTok,
  );
  const materialId = created.data?.createMaterial?.id;
  if (!materialId) throw new Error(`createMaterial gagal: ${JSON.stringify(created.errors)}`);

  try {
    const siswaTok = await login('student@demo.sch.id');
    await injectSession(page, 'student@demo.sch.id');
    await page.goto(`${EDUCATION_ORIGIN}/materials`);
    if (!(await bodyIncludes(page, materialTitle, 30_000))) {
      throw new Error('materi guru tidak tampil di education app siswa');
    }

    const ortuTok = await login('parent@demo.sch.id');
    await injectSession(page, 'parent@demo.sch.id');
    await page.goto(`${EDUCATION_ORIGIN}/materials`);
    if (!(await bodyIncludes(page, materialTitle, 30_000))) {
      throw new Error('materi guru tidak tampil di education app orang tua');
    }
  } finally {
    const del = await gql('mutation($id: ID!) { deleteMaterial(materialId: $id) }', { id: materialId }, guruTok);
    if (del.errors) throw new Error(`cleanup materi gagal: ${JSON.stringify(del.errors)}`);
  }
});

test('relasi rapor: guru terbitkan rapor → siswa & ortu melihatnya', async ({ page }) => {
  const fx = await ensureFixture();
  const guruTok = await login('teacher@demo.sch.id');
  const ortuTok = await login('parent@demo.sch.id');

  const kids = await gql('query { myChildren { id } }', undefined, ortuTok);
  const childId = kids.data?.myChildren?.[0]?.id;
  if (!childId) throw new Error('ortu tidak punya anak tertaut');
  const years = await gql('query { academicYears { id isActive } }', undefined, guruTok);
  const yearId = (years.data?.academicYears ?? []).find((y: any) => y.isActive)?.id ?? years.data?.academicYears?.[0]?.id;
  if (!yearId) throw new Error('tahun ajaran aktif tidak ditemukan');
  const classes = await gql('query { classes { id schoolId } }', undefined, guruTok);
  const schoolId = classes.data?.classes?.find((c: any) => c.id === fx.classId)?.schoolId;
  if (!schoolId) throw new Error('schoolId kelas tidak ditemukan');

  const gen = await gql(
    'mutation($s: ID!, $stu: ID!, $y: ID!) { generateReportCard(schoolId: $s, studentId: $stu, academicYearId: $y) { id status } }',
    { s: schoolId, stu: childId, y: yearId },
    guruTok,
  );
  const cardId = gen.data?.generateReportCard?.id;
  if (!cardId) throw new Error(`generateReportCard gagal: ${JSON.stringify(gen.errors)}`);
  const pub = await gql('mutation($id: ID!) { publishReportCard(reportCardId: $id) { id status } }', { id: cardId }, guruTok);
  if (pub.errors) throw new Error(`publishReportCard gagal: ${JSON.stringify(pub.errors)}`);

  const siswaTok = await login('student@demo.sch.id');
  const siswaCards = await gql('query { reportCards { id status studentId } }', undefined, siswaTok);
  if (!(siswaCards.data?.reportCards ?? []).some((c: any) => c.id === cardId && c.status === 'published')) {
    throw new Error(`rapor terbit tidak terlihat siswa: ${JSON.stringify(siswaCards.data?.reportCards ?? siswaCards.errors)}`);
  }
  const ortuCards = await gql('query($sid: ID!) { reportCards(studentId: $sid) { id status } }', { sid: childId }, ortuTok);
  if (!(ortuCards.data?.reportCards ?? []).some((c: any) => c.id === cardId)) {
    throw new Error(`rapor anak tidak terlihat ortu: ${JSON.stringify(ortuCards.errors ?? ortuCards.data)}`);
  }
  const snooped = await gql('query($sid: ID!) { reportCards(studentId: $sid) { id } }', { sid: '00000000-0000-0000-0000-000000000001' }, ortuTok);
  if (!snooped.errors) throw new Error('ortu bisa melihat rapor siswa acak — batasan bocor');

  await injectSession(page, 'student@demo.sch.id');
  await page.goto(`${EDUCATION_ORIGIN}/grades`);
  if (!(await bodyIncludes(page, 'Rapor', 30_000))) {
    throw new Error('bagian Rapor tidak tampil di halaman Nilai siswa');
  }
});

test('orang tua: halaman Video Pembelajaran menampilkan video guru', async ({ page }) => {
  const fx = await ensureFixture();
  const ortuTok = await login('parent@demo.sch.id');
  await injectSession(page, 'parent@demo.sch.id');
  await page.goto(`${EDUCATION_ORIGIN}/videos`);
  if (!(await bodyIncludes(page, fx.videoTitle, 30_000))) {
    throw new Error(`video "${fx.videoTitle}" tidak tampil di education app orang tua`);
  }
});

test('relasi admin: izin guru disetujui owner; chat kelas parent terpantau admin; ekstrakurikuler tampil di education', async ({ page }) => {
  const fx = await ensureFixture();
  const guruTok = await login('teacher@demo.sch.id');
  const ownerTok = await login('owner@demo.sch.id');

  // Izin guru → disetujui owner.
  const classes = await gql('query { classes { id schoolId } }', undefined, guruTok);
  const schoolId = classes.data?.classes?.find((c: any) => c.id === fx.classId)?.schoolId;
  if (!schoolId) throw new Error('schoolId kelas tidak ditemukan');
  const today = new Date().toISOString().slice(0, 10);
  const leave = await gql(
    'mutation($s: ID!, $a: String!, $b: String!) { createTeacherLeave(schoolId: $s, startDate: $a, endDate: $b, leaveType: "izin", reason: "E2E relasi") { id status } }',
    { s: schoolId, a: today, b: today },
    guruTok,
  );
  const leaveId = leave.data?.createTeacherLeave?.id;
  if (!leaveId) throw new Error(`createTeacherLeave gagal: ${JSON.stringify(leave.errors)}`);
  const upd = await gql('mutation($id: ID!, $st: String!) { updateTeacherLeaveStatus(id: $id, status: $st) }', { id: leaveId, st: 'approved' }, ownerTok);
  if (upd.errors || upd.data?.updateTeacherLeaveStatus !== true) throw new Error(`updateTeacherLeaveStatus gagal: ${JSON.stringify(upd)}`);
  const leaves = await gql('query { teacherLeaves { id status } }', undefined, guruTok);
  const mine = (leaves.data?.teacherLeaves ?? []).find((l: any) => l.id === leaveId);
  if (mine?.status !== 'approved') throw new Error(`status izin di sisi guru bukan approved: ${JSON.stringify(mine)}`);

  // Chat: guru kirim pesan ke ruang parent; owner(admin) bisa membaca sebagai pemantauan.
  const guruRooms = await gql('query { classChatRooms { id className audience } }', undefined, guruTok);
  const parentRoom = (guruRooms.data?.classChatRooms ?? []).find((r: any) => r.className === '7A Demo' && r.audience === 'parent');
  if (!parentRoom) throw new Error(`ruang parent 7A Demo tidak ada: ${JSON.stringify(guruRooms.data?.classChatRooms ?? guruRooms.errors)}`);
  const marker = `Pesan pemantauan E2E ${MARK}`;
  const sent = await gql('mutation($r: ID!, $b: String!) { sendClassChatMessage(roomId: $r, body: $b) { id } }', { r: parentRoom.id, b: marker }, guruTok);
  if (sent.errors) throw new Error(`sendClassChatMessage gagal: ${JSON.stringify(sent.errors)}`);
  const adminView = await gql('query($r: ID!) { classChatMessages(roomId: $r) { body senderName } }', { r: parentRoom.id }, ownerTok);
  if (!(adminView.data?.classChatMessages ?? []).some((m: any) => m.body === marker)) {
    throw new Error(`admin tidak bisa membaca pesan di ruang parent: ${JSON.stringify(adminView.errors ?? adminView.data)}`);
  }

  // Ekstrakurikuler: guru buat → tampil di education app orang tua.
  const exName = `Ekskul E2E ${MARK}`;
  const createdEx = await gql(
    'mutation($n: String!) { createExtracurricular(name: $n, schedule: "Jumat 15.00", description: "E2E relasi") { id name } }',
    { n: exName },
    guruTok,
  );
  if (!createdEx.data?.createExtracurricular?.id) throw new Error(`createExtracurricular gagal: ${JSON.stringify(createdEx.errors)}`);
  const ortuTok2 = await login('parent@demo.sch.id');
  await injectSession(page, 'parent@demo.sch.id');
  await page.goto(`${EDUCATION_ORIGIN}/extracurriculars`);
  if (!(await bodyIncludes(page, exName, 30_000))) {
    throw new Error(`ekstrakurikuler "${exName}" tidak tampil di education app`);
  }
});

test('cleanup: hapus video uji via API guru', async () => {
  await ensureFixture();
  const token = await login('teacher@demo.sch.id');
  // Runner dapat memuat ulang modul per test; hapus berdasarkan pola judul juga.
  const list = await gql('query { learningVideos { id title } }', undefined, token);
  for (const v of list.data?.learningVideos ?? []) {
    if (/E2E-\d{10,}/.test(v.title) && !videoIdsToClean.includes(v.id)) videoIdsToClean.push(v.id);
  }
  for (const id of videoIdsToClean) {
    const del = await gql('mutation($id: ID!) { deleteLearningVideo(id: $id) }', { id }, token);
    if (del.errors) throw new Error(`cleanup video ${id} gagal: ${JSON.stringify(del.errors)}`);
  }
  // Assignment uji tidak punya mutasi hapus; ditandai judul E2E agar mudah dibersihkan manual.
});
