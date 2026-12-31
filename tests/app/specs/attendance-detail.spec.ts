import { test, expect, seedAppSession } from '../fixtures/test';
import { DEMO_ACCOUNTS } from '../../support/env';
import { uniqueMark } from '../../support/api-client';

interface DemoContext {
  classId: string;
  slotId: string;
  studentId: string;
  studentName: string;
  teacherToken: string;
}

async function resolveDemoContext(api: import('../../support/api-client').EdulinkApi): Promise<DemoContext> {
  const teacherToken = await api.login(DEMO_ACCOUNTS.teacher);
  const parentToken = await api.login(DEMO_ACCOUNTS.parent);
  const classes = await api.gql<{ classes: Array<{ id: string; name: string }> }>(
    'query { classes { id name } }',
    undefined,
    teacherToken,
  );
  const cls = classes.classes.find((c) => c.name === '7A Demo') ?? classes.classes[0];
  if (!cls) throw new Error('Demo class 7A Demo not found');

  const slots = await api.gql<{ timetableSlots: Array<{ id: string; classId: string }> }>(
    'query { timetableSlots { id classId subjectId teacherId dayOfWeek startTime endTime } }',
    undefined,
    teacherToken,
  );
  const slot = slots.timetableSlots.find((s) => s.classId === cls.id) ?? slots.timetableSlots[0];
  if (!slot) throw new Error('Demo timetable slot not found');

  const children = await api.gql<{ myChildren: Array<{ id: string; fullName: string }> }>(
    'query { myChildren { id fullName } }',
    undefined,
    parentToken,
  );
  const child = children.myChildren[0];
  if (!child) throw new Error('Parent demo account has no linked child');

  return {
    classId: cls.id,
    slotId: slot.id,
    studentId: child.id,
    studentName: child.fullName,
    teacherToken,
  };
}

test.describe('app · parent attendance detail (POM)', () => {
  test('parent opens attendance list, clicks a lesson card and sees the detail page', async ({
    page,
    api,
    educationAttendancePage,
    educationAttendanceDetailPage,
  }) => {
    const ctx = await resolveDemoContext(api);
    const date = '2027-01-04';
    const reason = uniqueMark('Parent detail reason');

    const session = await api.gql<{ createAttendanceSession: { id: string } }>(
      'mutation($c:ID!,$d:String!,$slot:ID!){ createAttendanceSession(classId:$c, sessionDate:$d, timetableSlotId:$slot){ id } }',
      { c: ctx.classId, d: date, slot: ctx.slotId },
      ctx.teacherToken,
    );
    const sessionId = session.createAttendanceSession.id;

    await api.gql(
      'mutation($s:ID!,$items:[AttendanceItemInput!]!,$r:String!){ submitAttendance(sessionId:$s, items:$items, reason:$r) }',
      {
        s: sessionId,
        items: [{ studentId: ctx.studentId, status: 'terlambat', note: '15 minutes late' }],
        r: reason,
      },
      ctx.teacherToken,
    );
    const recs = await api.gql<{ attendanceRecords: Array<{ id: string; studentId: string }> }>(
      'query($s:ID!){ attendanceRecords(sessionId:$s){ id studentId status } }',
      { s: sessionId },
      ctx.teacherToken,
    );
    const rec = recs.attendanceRecords.find((r) => r.studentId === ctx.studentId);
    if (!rec) throw new Error('Attendance record was not created');
    await api.gql(
      'mutation($r:ID!,$reason:String){ addAttendanceAttachment(recordId:$r, storageKey:"attendance/e2e-detail.jpg", fileName:"late-letter.jpg", mimeType:"image/jpeg", sizeBytes:100, reason:$reason){ id } }',
      { r: rec.id, reason },
      ctx.teacherToken,
    );

    const parentToken = await api.login(DEMO_ACCOUNTS.parent);
    await seedAppSession(page, parentToken);

    await test.step('attendance list shows the lesson card', async () => {
      await educationAttendancePage.open();
      expect(await educationAttendancePage.cardCount()).toBeGreaterThan(0);
      expect(await educationAttendancePage.firstCardText()).toContain('Matematika');
    });

    await test.step('clicking the card navigates to the detail page', async () => {
      await educationAttendancePage.clickSessionByText('04/01/2027');
      await educationAttendanceDetailPage.waitLoaded();
      expect(page.url()).toMatch(/\/attendance\/detail\//);
    });

    await test.step('detail shows subject, date, teacher, status, arrival, attachment and reason history', async () => {
      expect(await educationAttendanceDetailPage.title()).toContain('Matematika');
      expect(await educationAttendanceDetailPage.field('Mata pelajaran')).toContain('Matematika');
      expect(await educationAttendanceDetailPage.field('Guru')).toContain('Wati');
      expect(await educationAttendanceDetailPage.field('Tanggal')).toMatch(/04 Januari 2027/);
      expect(await educationAttendanceDetailPage.field('Jam pelajaran')).toMatch(/\d{2}[.:]\d{2}/);
      expect(await educationAttendanceDetailPage.statusBadge()).toBe('Terlambat');
      expect(await educationAttendanceDetailPage.field('Jam masuk')).toMatch(/\d{2}[.:]\d{2}/);
      expect(await educationAttendanceDetailPage.attachmentCount()).toBeGreaterThan(0);
      const reasons = await educationAttendanceDetailPage.historyReasons();
      expect(reasons.some((line) => line.includes(reason))).toBe(true);
      await expect(page.locator('.edu-timeline')).toBeVisible();
      await expect(page.locator('.edu-card .edu-timeline-item')).toHaveCount(0);
    });
  });
});
