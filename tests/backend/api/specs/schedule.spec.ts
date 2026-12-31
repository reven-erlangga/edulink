import { test, expect } from '@playwright/test';
import { api, uniqueMark } from '../../../support/api-client';
import { DEMO_ACCOUNTS } from '../../../support/env';

test.describe('backend API · schedule', () => {
  test('create timetable slots and detect conflicts', async () => {
    const token = await api.login(DEMO_ACCOUNTS.owner);

    const ay = await api.gql<{ createAcademicYear: { id: string } }>(
      'mutation($n:String!){ createAcademicYear(name:$n, isActive:false){ id } }',
      { n: uniqueMark('AY-JD') },
      token,
    );
    const yearId = ay.createAcademicYear.id;

    const cls = await api.gql<{ createClass: { id: string } }>(
      'mutation($n:String!, $ay:ID!){ createClass(name:$n, academicYearId:$ay, capacity:32){ id } }',
      { n: `Kelas Jadwal E2E ${Date.now()}`, ay: yearId },
      token,
    );
    const classId = cls.createClass.id;
    const room = `R-${Date.now()}`;

    const slot1 = await api.gql<{ createTimetableSlot: { id: string } }>(
      'mutation($c:ID!, $room:String!){ createTimetableSlot(classId:$c, dayOfWeek:1, startTime:"07:00", endTime:"08:30", room:$room){ id } }',
      { c: classId, room },
      token,
    );
    expect(slot1.createTimetableSlot.id).toBeTruthy();

    const conflict = await api.request(
      'mutation($c:ID!, $room:String!){ createTimetableSlot(classId:$c, dayOfWeek:1, startTime:"08:00", endTime:"09:00", room:$room){ id } }',
      { c: classId, room },
      token,
    );
    expect(conflict.errors?.[0]?.extensions?.code).toBe('CONFLICT');
  });
});
