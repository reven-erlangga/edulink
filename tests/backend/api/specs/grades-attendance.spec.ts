import { test, expect } from '@playwright/test';
import { api, uniqueMark } from '../../../support/api-client';
import { DEMO_ACCOUNTS } from '../../../support/env';

test.describe('backend API · grades & attendance', () => {
  test('attendance session/record and assessment/grade round-trip', async () => {
    const token = await api.login(DEMO_ACCOUNTS.owner);

    const students = await api.gql<{ students: Array<{ id: string; fullName: string }> }>(
      'query { students(limit: 1) { id fullName } }',
      undefined,
      token,
    );
    const studentId = students.students[0].id;
    expect(Boolean(studentId)).toBe(true);

    const ay = await api.gql<{ createAcademicYear: { id: string } }>(
      'mutation($n:String!){ createAcademicYear(name:$n, isActive:false){ id } }',
      { n: uniqueMark('AY-PN') },
      token,
    );
    const cls = await api.gql<{ createClass: { id: string } }>(
      'mutation($n:String!, $ay:ID!){ createClass(name:$n, academicYearId:$ay, capacity:32){ id } }',
      { n: `Kelas PN E2E ${Date.now()}`, ay: ay.createAcademicYear.id },
      token,
    );
    const classId = cls.createClass.id;

    const session = await api.gql<{ createAttendanceSession: { id: string } }>(
      'mutation($c:ID!, $d:String!){ createAttendanceSession(classId:$c, sessionDate:$d){ id } }',
      { c: classId, d: '2026-11-07' },
      token,
    );
    const rec = await api.gql<{ recordAttendance: boolean }>(
      'mutation($s:ID!, $stu:ID!, $st:String!){ recordAttendance(sessionId:$s, studentId:$stu, status:$st) }',
      { s: session.createAttendanceSession.id, stu: studentId, st: 'hadir' },
      token,
    );
    expect(rec.recordAttendance).toBe(true);

    const assessment = await api.gql<{ createAssessment: { id: string } }>(
      'mutation($c:ID!, $t:String!){ createAssessment(classId:$c, title:$t, assessmentType:"uh"){ id } }',
      { c: classId, t: 'UH PN E2E' },
      token,
    );
    const grade = await api.gql<{ recordGrade: boolean }>(
      'mutation($a:ID!, $s:ID!, $sc:Float!){ recordGrade(assessmentId:$a, studentId:$s, score:$sc) }',
      { a: assessment.createAssessment.id, s: studentId, sc: 85.5 },
      token,
    );
    expect(grade.recordGrade).toBe(true);

    const grades = await api.gql<{ grades: Array<{ studentId: string; score: number }> }>(
      'query($a:ID!){ grades(assessmentId:$a){ studentId score } }',
      { a: assessment.createAssessment.id },
      token,
    );
    expect(grades.grades[0]?.score).toBe(85.5);
  });
});
