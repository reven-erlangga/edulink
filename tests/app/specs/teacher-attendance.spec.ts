import { test, expect, seedAppSession } from '../fixtures/test';
import { DEMO_ACCOUNTS } from '../../support/env';
import { uniqueMark } from '../../support/api-client';

test.describe('app · teacher attendance (POM)', () => {
  test('teacher edits attendance after lesson with a required reason', async ({
    page,
    api,
    teacherAttendancePage,
  }) => {
    const teacherToken = await api.login(DEMO_ACCOUNTS.teacher);
    const parentToken = await api.login(DEMO_ACCOUNTS.parent);
    const classes = await api.gql<{ classes: Array<{ id: string; name: string }> }>(
      'query { classes { id name } }',
      undefined,
      teacherToken,
    );
    const cls = classes.classes.find((c) => c.name === '7A Demo') ?? classes.classes[0];
    const slots = await api.gql<{ timetableSlots: Array<{ id: string; classId: string }> }>(
      'query { timetableSlots { id classId } }',
      undefined,
      teacherToken,
    );
    const slot = slots.timetableSlots.find((s) => s.classId === cls.id) ?? slots.timetableSlots[0];
    const children = await api.gql<{ myChildren: Array<{ id: string; fullName: string }> }>(
      'query { myChildren { id fullName } }',
      undefined,
      parentToken,
    );
    const child = children.myChildren[0];

    // Past session date -> outside lesson period -> reason is mandatory.
    const date = '2026-12-30';
    const session = await api.gql<{ createAttendanceSession: { id: string } }>(
      'mutation($c:ID!,$d:String!,$slot:ID!){ createAttendanceSession(classId:$c, sessionDate:$d, timetableSlotId:$slot){ id } }',
      { c: cls.id, d: date, slot: slot.id },
      teacherToken,
    );
    const sessionId = session.createAttendanceSession.id;

    await seedAppSession(page, { identifier: DEMO_ACCOUNTS.teacher });
    await teacherAttendancePage.open({ classId: cls.id, date, slotId: slot.id, sessionId });
    expect(await teacherAttendancePage.hasReasonField()).toBe(true);

    const reason = uniqueMark('Teacher UI reason');
    await teacherAttendancePage.setStatus(child.fullName, 'Terlambat');
    await teacherAttendancePage.fillReason(reason);
    await teacherAttendancePage.submitAndWaitSaved();

    const recs = await api.gql<{
      attendanceRecords: Array<{ id: string; studentId: string; status: string; history: Array<{ reason: string | null }> }>;
    }>(
      'query($s:ID!){ attendanceRecords(sessionId:$s){ id studentId status history { reason } } }',
      { s: sessionId },
      teacherToken,
    );
    const rec = recs.attendanceRecords.find((r) => r.studentId === child.id);
    expect(rec?.status).toBe('terlambat');
    expect(rec?.history.some((h) => h.reason === reason)).toBe(true);
  });
});
