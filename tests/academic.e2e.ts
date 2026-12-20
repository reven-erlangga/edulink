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

test('academic API: create class & subject', async () => {
  const login = await gql(
    'mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }',
    { a: { subdomain: 'demo', email: 'owner@demo.sch.id', password: 'demo-password' } },
  );
  const token = login.data.authLogin.accessToken;

  const ay = await gql(
    'mutation { createAcademicYear(name: "AY-E2E-' + Date.now() + '", isActive: true) { id } }',
    undefined,
    token,
  );
  const yearId = ay.data.createAcademicYear.id;

  const cls = await gql(
    'mutation($n: String!, $ay: ID!) { createClass(name: $n, academicYearId: $ay, capacity: 32) { id name } }',
    { n: 'Kelas E2E API', ay: yearId },
    token,
  );
  expect(cls.data.createClass.name).toBe('Kelas E2E API');

  const subj = await gql(
    'mutation($c: String!, $n: String!) { createSubject(code: $c, name: $n) { id code } }',
    { c: 'E2E' + Date.now(), n: 'Mapel E2E API' },
    token,
  );
  expect(subj.data.createSubject.code).toContain('E2E');

  const classes = await gql('{ classes { name } }', undefined, token);
  expect(classes.data.classes.some((c: any) => c.name === 'Kelas E2E API')).toBe(true);
});
