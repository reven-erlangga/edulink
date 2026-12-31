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

test('schedule-based attendance: session, edit reason, history, attachment', async () => {
  const login = await gql(
    'mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }',
    { a: { subdomain: 'demo', email: 'owner@demo.sch.id', password: 'demo-password' } },
  );
  const token = login.data.authLogin.accessToken;
  expect(typeof token).toBe('string');

  const ctx = await gql(
    'query { academicContext { today } timetableSlots { id classId subjectId teacherId dayOfWeek startTime endTime } }',
    undefined,
    token,
  );
  const today = ctx.data.academicContext.today;
  const slot = ctx.data.timetableSlots[0];
  expect(Boolean(slot)).toBe(true);

  const sess = await gql(
    'mutation($c:ID!,$d:String!,$slot:ID!){ createAttendanceSession(classId:$c, sessionDate:$d, timetableSlotId:$slot){ id periodStartAt periodEndAt phase editRequiresReason } }',
    { c: slot.classId, d: today, slot: slot.id },
    token,
  );
  expect(sess.errors).toBeUndefined();
  const sessionId = sess.data.createAttendanceSession.id;
  expect(sess.data.createAttendanceSession.periodStartAt).toBeTruthy();
  expect(sess.data.createAttendanceSession.periodEndAt).toBeTruthy();

  const enr = await gql(
    'query($c:ID!){ enrollments(classId:$c){ studentId } }',
    { c: slot.classId },
    token,
  );
  const studentId = enr.data.enrollments[0].studentId;
  expect(Boolean(studentId)).toBe(true);

  const items = [{ studentId, status: 'hadir', note: '' }];
  let submit = await gql(
    'mutation($s:ID!,$items:[AttendanceItemInput!]!){ submitAttendance(sessionId:$s, items:$items) }',
    { s: sessionId, items },
    token,
  );
  let reasonRequired = false;
  if (submit.errors) {
    expect(submit.errors[0].extensions.code).toBe('REASON_REQUIRED');
    reasonRequired = true;
    submit = await gql(
      'mutation($s:ID!,$items:[AttendanceItemInput!]!,$r:String!){ submitAttendance(sessionId:$s, items:$items, reason:$r) }',
      { s: sessionId, items, r: 'E2E attendance correction' },
      token,
    );
  }
  expect(submit.errors).toBeUndefined();
  expect(submit.data.submitAttendance).toBe(true);

  const recs = await gql(
    'query($s:ID!){ attendanceRecords(sessionId:$s){ id studentId status arrivedAt history { id action reason } } }',
    { s: sessionId },
    token,
  );
  const rec = recs.data.attendanceRecords.find((r: any) => r.studentId === studentId);
  expect(Boolean(rec)).toBe(true);
  expect(rec.arrivedAt).toBeTruthy();
  expect(rec.history.length).toBeGreaterThan(0);

  // Repeated edits with different reasons (when already past the lesson period).
  if (reasonRequired) {
    const edit = await gql(
      'mutation($s:ID!,$items:[AttendanceItemInput!]!,$r:String!){ submitAttendance(sessionId:$s, items:$items, reason:$r) }',
      { s: sessionId, items: [{ studentId, status: 'terlambat', note: 'corrected' }], r: 'E2E second reason' },
      token,
    );
    expect(edit.errors).toBeUndefined();
    const hist = await gql(
      'query($r:ID!){ attendanceRecordHistory(recordId:$r){ id action reason metaJson } }',
      { r: rec.id },
      token,
    );
    const reasons = hist.data.attendanceRecordHistory.map((h: any) => h.reason).filter(Boolean);
    expect(reasons).toContain('E2E second reason');
  }

  const att = await gql(
    'mutation($r:ID!,$reason:String){ addAttendanceAttachment(recordId:$r, storageKey:"attendance/e2e.jpg", fileName:"late-letter.jpg", mimeType:"image/jpeg", sizeBytes:100, reason:$reason){ id url fileName } }',
    { r: rec.id, reason: reasonRequired ? 'E2E attachment' : null },
    token,
  );
  expect(att.errors).toBeUndefined();
  expect(att.data.addAttendanceAttachment.url).toContain('/media/object/attendance/e2e.jpg');
});
