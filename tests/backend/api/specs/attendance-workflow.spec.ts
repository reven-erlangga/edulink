import { test, expect } from '@playwright/test';
import { api, uniqueMark } from '../../../support/api-client';
import { DEMO_ACCOUNTS } from '../../../support/env';

test.describe('backend API · attendance workflow', () => {
  test('schedule-based session, edit reason, history and attachment', async () => {
    const token = await api.login(DEMO_ACCOUNTS.owner);

    const ctx = await api.gql<{
      academicContext: { today: string };
      timetableSlots: Array<{ id: string; classId: string }>;
    }>(
      'query { academicContext { today } timetableSlots { id classId subjectId teacherId dayOfWeek startTime endTime } }',
      undefined,
      token,
    );
    const today = ctx.academicContext.today;
    const slot = ctx.timetableSlots[0];
    expect(Boolean(slot)).toBe(true);

    const sess = await api.request<{ createAttendanceSession: { id: string; periodStartAt: string; periodEndAt: string } }>(
      'mutation($c:ID!,$d:String!,$slot:ID!){ createAttendanceSession(classId:$c, sessionDate:$d, timetableSlotId:$slot){ id periodStartAt periodEndAt phase editRequiresReason } }',
      { c: slot.classId, d: today, slot: slot.id },
      token,
    );
    expect(sess.errors).toBeUndefined();
    const created = sess.data!.createAttendanceSession;
    expect(created.periodStartAt).toBeTruthy();
    expect(created.periodEndAt).toBeTruthy();

    const enr = await api.gql<{ enrollments: Array<{ studentId: string }> }>(
      'query($c:ID!){ enrollments(classId:$c){ studentId } }',
      { c: slot.classId },
      token,
    );
    const studentId = enr.enrollments[0]?.studentId;
    expect(Boolean(studentId)).toBe(true);

    const items = [{ studentId, status: 'hadir', note: '' }];
    let submit = await api.request<{ submitAttendance: boolean }>(
      'mutation($s:ID!,$items:[AttendanceItemInput!]!){ submitAttendance(sessionId:$s, items:$items) }',
      { s: created.id, items },
      token,
    );
    if (submit.errors) {
      expect(submit.errors[0]?.extensions?.code).toBe('REASON_REQUIRED');
      submit = await api.request<{ submitAttendance: boolean }>(
        'mutation($s:ID!,$items:[AttendanceItemInput!]!,$r:String!){ submitAttendance(sessionId:$s, items:$items, reason:$r) }',
        { s: created.id, items, r: 'E2E attendance correction' },
        token,
      );
    }
    expect(submit.errors).toBeUndefined();
    expect(submit.data?.submitAttendance).toBe(true);

    const recs = await api.gql<{
      attendanceRecords: Array<{ id: string; studentId: string; status: string; arrivedAt: string; history: Array<{ action: string; reason: string | null }> }>;
    }>(
      'query($s:ID!){ attendanceRecords(sessionId:$s){ id studentId status arrivedAt history { id action reason } } }',
      { s: created.id },
      token,
    );
    const rec = recs.attendanceRecords.find((r) => r.studentId === studentId);
    expect(Boolean(rec)).toBe(true);
    expect(rec!.arrivedAt).toBeTruthy();
    expect(rec!.history.length).toBeGreaterThan(0);

    const reason = uniqueMark('E2E reason');
    const edit = await api.request(
      'mutation($s:ID!,$items:[AttendanceItemInput!]!,$r:String!){ submitAttendance(sessionId:$s, items:$items, reason:$r) }',
      { s: created.id, items: [{ studentId, status: 'terlambat', note: 'corrected' }], r: reason },
      token,
    );
    expect(edit.errors).toBeUndefined();

    const hist = await api.gql<{ attendanceRecordHistory: Array<{ reason: string | null }> }>(
      'query($r:ID!){ attendanceRecordHistory(recordId:$r){ id action reason metaJson } }',
      { r: rec!.id },
      token,
    );
    expect(hist.attendanceRecordHistory.map((h) => h.reason)).toContain(reason);

    const att = await api.gql<{ addAttendanceAttachment: { url: string; fileName: string } }>(
      'mutation($r:ID!,$reason:String){ addAttendanceAttachment(recordId:$r, storageKey:"attendance/e2e.jpg", fileName:"late-letter.jpg", mimeType:"image/jpeg", sizeBytes:100, reason:$reason){ id url fileName } }',
      { r: rec!.id, reason },
      token,
    );
    expect(att.addAttendanceAttachment.url).toContain('/media/object/attendance/e2e.jpg');
  });
});
