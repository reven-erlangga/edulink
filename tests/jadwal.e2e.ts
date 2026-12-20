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

test('jadwal API: create slot + conflict detection', async () => {
  const login = await gql(
    'mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }',
    { a: { subdomain: 'demo', email: 'owner@demo.sch.id', password: 'demo-password' } },
  );
  const token = login.data.authLogin.accessToken;

  const ay = await gql(
    'mutation { createAcademicYear(name: "AY-JD-' + Date.now() + '", isActive: true) { id } }',
    undefined,
    token,
  );
  const yearId = ay.data.createAcademicYear.id;

  const cls = await gql(
    'mutation($n: String!, $ay: ID!) { createClass(name: $n, academicYearId: $ay, capacity: 32) { id } }',
    { n: 'Kelas JD E2E', ay: yearId },
    token,
  );
  const classId = cls.data.createClass.id;

  const slot1 = await gql(
    'mutation($c: ID!) { createTimetableSlot(classId: $c, dayOfWeek: 1, startTime: "07:00", endTime: "08:30", room: "R1") { id } }',
    { c: classId },
    token,
  );
  expect(slot1.data.createTimetableSlot.id).toBeTruthy();

  const slot2 = await gql(
    'mutation($c: ID!) { createTimetableSlot(classId: $c, dayOfWeek: 1, startTime: "08:00", endTime: "09:00", room: "R2") { id } }',
    { c: classId },
    token,
  );
  expect(slot2.errors?.[0]?.extensions?.code).toBe('CONFLICT');
});
