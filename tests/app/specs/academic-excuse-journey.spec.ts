import { createHmac } from 'node:crypto';
import { test, expect } from '@playwright/test';

/**
 * Excuse journey per role against the Go academic + messaging services
 * (apps/academic, apps/messaging) — the stack the PWA GraphQL BFF does not
 * cover yet (no excuse UI/mutations exist in the BFF). Tokens are minted
 * HS256 with the services' shared dev secrets; IDs default to the platform
 * seed fixtures and can be overridden per environment.
 */
const ACADEMIC_URL = process.env.E2E_ACADEMIC_URL ?? 'http://localhost:8105/api/v1';
const MESSAGING_URL = process.env.E2E_MESSAGING_URL ?? 'http://localhost:8107/api/v1';
const ACADEMIC_SECRET = process.env.E2E_ACADEMIC_JWT_SECRET ?? 'dev-only-academic-jwt-secret-change-me';
const MESSAGING_SECRET = process.env.E2E_MESSAGING_JWT_SECRET ?? 'dev-only-messaging-jwt-secret-change-me';
const ORG = process.env.E2E_ORG_ID ?? '11111111-1111-4111-8111-111111111111';
const SCHOOL = process.env.E2E_SCHOOL_ID ?? '22222222-2222-4222-8222-222222222222';
const OWNER_ID = process.env.E2E_OWNER_USER_ID ?? '00000000-0000-0000-0000-000000000101';
const TEACHER_ID = process.env.E2E_TEACHER_USER_ID ?? '00000000-0000-0000-0000-000000000109';
const STUDENT_ID = process.env.E2E_STUDENT_ID ?? '00000000-0000-0000-0000-000000000303';
const STUDENT_USER_ID = process.env.E2E_STUDENT_USER_ID ?? '00000000-0000-0000-0000-000000000203';
const PARENT_USER_ID = process.env.E2E_PARENT_USER_ID ?? '00000000-0000-0000-0000-000000000204';
const OTHER_TEACHER_ID = '00000000-0000-0000-0000-000000000199';
const RUN = String(Date.now()).slice(-6);
const YY = 2060 + (Number(RUN.slice(-2)) % 30);

function mint(secret: string, sub: string, roles: string[]): string {
  const now = Math.floor(Date.now() / 1000);
  const b64 = (o: unknown) => Buffer.from(JSON.stringify(o)).toString('base64url');
  const unsigned = `${b64({ alg: 'HS256', typ: 'JWT' })}.${b64({
    sub, iss: 'edulink', typ: 'access', org: ORG, roles, schools: [SCHOOL], iat: now - 60, exp: now + 3600,
  })}`;
  const sig = createHmac('sha256', secret).update(unsigned).digest('base64url');
  return `${unsigned}.${sig}`;
}

const acad = (sub: string, roles: string[]) => mint(ACADEMIC_SECRET, sub, roles);
const msg = (sub: string, roles: string[]) => mint(MESSAGING_SECRET, sub, roles);

async function call(base: string, method: string, path: string, token: string, body?: unknown) {
  const res = await fetch(base + path, {
    method,
    headers: { 'content-type': 'application/json', authorization: `Bearer ${token}` },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  return { status: res.status, json: (await res.json().catch(() => ({}))) as any };
}

test.describe('academic · excuse journey per role', () => {
  test('owner seeds class → student files excuse → teacher approves → parent notified on alpa', async () => {
    const owner = acad(OWNER_ID, ['owner']);
    const teacher = acad(TEACHER_ID, ['teacher']);
    const otherTeacher = acad(OTHER_TEACHER_ID, ['teacher']);
    const student = acad(STUDENT_USER_ID, ['student']);
    const parentMsg = msg(PARENT_USER_ID, ['parent']);

    const period = await call(ACADEMIC_URL, 'POST', '/academic-years/period', owner, {
      school_id: SCHOOL, start_date: `${YY}-07-01`, end_date: `${YY + 1}-06-30`,
      curriculum_code: 'MERDEKA-SMA', auto_years: 1, make_active: true,
    });
    expect(period.status, JSON.stringify(period.json)).toBe(201);
    const yearId = period.json.items[0].id;

    const subj = await call(ACADEMIC_URL, 'POST', '/subjects', teacher, { code: `SM${RUN}`, name: `Smoke ${RUN}` });
    expect(subj.status, JSON.stringify(subj.json)).toBe(201);

    const cls = await call(ACADEMIC_URL, 'POST', '/classes', owner, {
      school_id: SCHOOL, academic_year_id: yearId, name: `X Excuse ${RUN}`, homeroom_teacher_id: TEACHER_ID,
    });
    expect(cls.status, JSON.stringify(cls.json)).toBe(201);
    const classId = cls.json.item.id;

    const roster = await call(ACADEMIC_URL, 'PUT', `/attendance/classes/${classId}/roster`, teacher, {
      students: [{ student_id: STUDENT_ID, nis: '20260001', full_name: 'Demo Student', user_id: STUDENT_USER_ID }],
    });
    expect(roster.status, JSON.stringify(roster.json)).toBe(200);

    const session = await call(ACADEMIC_URL, 'POST', '/attendance/sessions', teacher, {
      class_id: classId, session_date: '2027-01-05',
    });
    expect(session.status, JSON.stringify(session.json)).toBe(201);
    const sessionId = session.json.id;

    // Student files the excuse; another teacher cannot decide it.
    const excuse = await call(ACADEMIC_URL, 'POST', `/attendance/sessions/${sessionId}/excuse`, student, {
      status: 'izin', note: 'demam e2e',
    });
    expect(excuse.status, JSON.stringify(excuse.json)).toBe(201);
    expect(excuse.json.state).toBe('pending');

    const denied = await call(ACADEMIC_URL, 'POST', `/attendance/excuses/${excuse.json.id}/decide`, otherTeacher, {
      decision: 'approved',
    });
    expect(denied.status).toBe(403);

    const decided = await call(ACADEMIC_URL, 'POST', `/attendance/excuses/${excuse.json.id}/decide`, teacher, {
      decision: 'approved',
    });
    expect(decided.status, JSON.stringify(decided.json)).toBe(200);
    expect(decided.json.state).toBe('approved');

    const rows = await call(ACADEMIC_URL, 'GET', `/attendance/students/${STUDENT_ID}`, student);
    expect(rows.status).toBe(200);
    expect((rows.json.items ?? []).some((i: any) => i.session_id === sessionId && i.status === 'izin')).toBe(true);

    // Teacher records alpa → parent and student get the messaging event.
    const alpa = await call(ACADEMIC_URL, 'POST', `/attendance/sessions/${sessionId}/records`, teacher, {
      student_id: STUDENT_ID, status: 'alpa', note: 'tanpa keterangan',
    });
    expect(alpa.status, JSON.stringify(alpa.json)).toBe(200);

    const parentNotifs = await call(MESSAGING_URL, 'GET', '/notifications', parentMsg);
    const categories = (parentNotifs.json.items ?? []).map((n: any) => n.category);
    expect(categories).toContain('attendance.alpa');
  });
});
