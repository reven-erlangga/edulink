// Frontend attendance unit guard: required reason after the lesson, attachments,
// and parent view (arrival time, attachments, reason history).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (p) => readFileSync(join(root, p), 'utf8');

test('teacher: reason required after the lesson + reason sent to the server', () => {
  const page = read('frontend/app/teacher/src/pages/AttendancePage.svelte');
  assert.match(page, /editRequiresReason/);
  assert.match(page, /reason:\s*reasonArg/);
  assert.match(page, /submitAttendance\(sessionId:\s*\$s, items:\s*\$items, reason:\s*\$reason\)/);
  assert.match(page, /att\.reason_required/);
  assert.match(page, /att\.edit_reason_label/);
  assert.match(page, /createAttendanceSession\(classId:\s*\$c, sessionDate:\s*\$d, timetableSlotId:\s*\$slot\)/);
  assert.match(page, /periodStartAt/);
});

test('teacher: late-letter photo attachment (upload + mutation + delete)', () => {
  const page = read('frontend/app/teacher/src/pages/AttendancePage.svelte');
  assert.match(page, /uploadAttendancePhoto/);
  assert.match(page, /addAttendanceAttachment/);
  assert.match(page, /deleteAttendanceAttachment/);
  assert.match(page, /att-attach-btn/);
  const core = read('frontend/packages/mobile-core/src/attendance-checkin.ts');
  assert.match(core, /\/uploads\/attendance/);
  assert.match(core, /uploadAttendancePhoto/);
});

test('student/parent: arrival time, attachments, reason history from studentAttendance', () => {
  const page = read('frontend/app/education/src/pages/AttendancePage.svelte');
  assert.match(page, /studentAttendance\(studentId:\s*\$studentId\)/);
  assert.match(page, /arrivedAt/);
  assert.match(page, /attachments/);
  assert.match(page, /history\.filter\(\(h\) => h\.reason\)/);
  assert.match(page, /attendance\.arrived_at/);
  assert.match(page, /attendance\.history/);
  assert.match(page, /edu-status-badge/);
});

test('i18n id/en keys available for reason & attachment features', () => {
  for (const app of ['teacher', 'education']) {
    for (const lang of ['id', 'en']) {
      const json = JSON.parse(read(`frontend/app/${app}/src/i18n/${lang}.json`));
      if (app === 'teacher') {
        for (const key of [
          'att.edit_reason_label', 'att.reason_required', 'att.attachment_add',
          'att.attachment_failed', 'att.period_info',
        ]) {
          assert.ok(json[key], `${app}/${lang}: ${key}`);
        }
      } else {
        for (const key of [
          'attendance.arrived_at', 'attendance.attachments',
          'attendance.history', 'attendance.not_filled',
        ]) {
          assert.ok(json[key], `${app}/${lang}: ${key}`);
        }
      }
    }
  }
});
