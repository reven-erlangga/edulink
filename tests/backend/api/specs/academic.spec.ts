import { test, expect } from '@playwright/test';
import { api, uniqueMark } from '../../../support/api-client';
import { DEMO_ACCOUNTS } from '../../../support/env';

test.describe('backend API · academic', () => {
  test('create academic year, class and subject', async () => {
    const token = await api.login(DEMO_ACCOUNTS.owner);
    const suffix = Date.now();
    const yearName = uniqueMark('AY');

    const ay = await api.gql<{ createAcademicYear: { id: string } }>(
      'mutation($n:String!){ createAcademicYear(name:$n, isActive:false){ id } }',
      { n: yearName },
      token,
    );
    const yearId = ay.createAcademicYear.id;

    const className = `Kelas E2E API ${suffix}`;
    const cls = await api.gql<{ createClass: { id: string; name: string } }>(
      'mutation($n:String!, $ay:ID!){ createClass(name:$n, academicYearId:$ay, capacity:32){ id name } }',
      { n: className, ay: yearId },
      token,
    );
    expect(cls.createClass.name).toBe(className);

    const subj = await api.gql<{ createSubject: { id: string; code: string } }>(
      'mutation($c:String!, $n:String!){ createSubject(code:$c, name:$n){ id code } }',
      { c: `E2E${suffix}`, n: 'Mapel E2E API' },
      token,
    );
    expect(subj.createSubject.code).toContain('E2E');

    const classes = await api.gql<{ classes: Array<{ name: string }> }>(
      'query { classes { name } }',
      undefined,
      token,
    );
    expect(classes.classes.some((c) => c.name === className)).toBe(true);
  });
});
