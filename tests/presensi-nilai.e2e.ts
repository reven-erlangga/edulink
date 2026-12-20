import { test } from '@e2e-dev/web';
import { expect } from 'e2e';

const BACKEND = process.env.EDULINK_BACKEND_URL ?? 'http://localhost:8100/graphql';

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

test('presensi & nilai API', async () => {
  const login = await gql(
    'mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }',
    { a: { subdomain: 'demo', email: 'owner@demo.sch.id', password: 'demo-password' } },
  );
  const token = login.data.authLogin.accessToken;

  const students = await gql('{ students(limit: 1) { id fullName } }', undefined, token);
  const studentId = students.data.students[0].id;

  const ay = await gql(
    'mutation { createAcademicYear(name: "AY-PN-' + Date.now() + '", isActive: true) { id } }',
    undefined,
    token,
  );
  const yearId = ay.data.createAcademicYear.id;

  const cls = await gql(
    'mutation($n: String!, $ay: ID!) { createClass(name: $n, academicYearId: $ay, capacity: 32) { id } }',
    { n: 'Kelas PN E2E', ay: yearId },
    token,
  );
  const classId = cls.data.createClass.id;

  const sess = await gql(
    'mutation($c: ID!, $d: String!) { createAttendanceSession(classId: $c, sessionDate: $d) { id } }',
    { c: classId, d: '2026-11-07' },
    token,
  );
  const sessionId = sess.data.createAttendanceSession.id;

  const rec = await gql(
    'mutation($s: ID!, $stu: ID!, $st: String!) { recordAttendance(sessionId: $s, studentId: $stu, status: $st) }',
    { s: sessionId, stu: studentId, st: 'hadir' },
    token,
  );
  expect(rec.data.recordAttendance).toBe(true);

  const asmt = await gql(
    'mutation($c: ID!, $t: String!) { createAssessment(classId: $c, title: $t, assessmentType: "uh") { id } }',
    { c: classId, t: 'UH PN E2E' },
    token,
  );
  const assessmentId = asmt.data.createAssessment.id;

  const grade = await gql(
    'mutation($a: ID!, $s: ID!, $sc: Float!) { recordGrade(assessmentId: $a, studentId: $s, score: $sc) }',
    { a: assessmentId, s: studentId, sc: 85.5 },
    token,
  );
  expect(grade.data.recordGrade).toBe(true);

  const grades = await gql(
    'query($a: ID!) { grades(assessmentId: $a) { studentId score } }',
    { a: assessmentId },
    token,
  );
  expect(grades.data.grades[0].score).toBe(85.5);
});
