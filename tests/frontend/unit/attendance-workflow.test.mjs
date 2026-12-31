// Frontend attendance unit guard: required reason after the lesson, attachments,
// and parent view (arrival time, attachments, reason history).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..');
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

test('student/parent: attendance list navigates to a detail page', () => {
  const page = read('frontend/app/education/src/pages/AttendancePage.svelte');
  assert.match(page, /studentAttendance\(studentId:\s*\$studentId\)/);
  assert.match(page, /arrivedAt/);
  assert.match(page, /attendance\.arrived_at/);
  assert.match(page, /edu-status-badge/);
  assert.match(page, /\/attendance\/detail\//);
  assert.match(page, /href=\{detailHref\(s\)\}/);
  assert.match(page, /tabLink\(e, detailHref\(s\)\)/);
  assert.doesNotMatch(page, /expanded = /, 'no inline expand; click navigates to detail page');
});

test('student/parent detail page: subject, date, teacher, status, arrival, attachments, history', () => {
  const detail = read('frontend/app/education/src/pages/AttendanceDetailPage.svelte');
  assert.match(detail, /studentAttendanceDetail\(sessionId:\s*\$sid, studentId:\s*\$studentId\)/);
  assert.match(detail, /teacherName/);
  assert.match(detail, /subjectName/);
  assert.match(detail, /sessionDate/);
  assert.match(detail, /arrivedAt/);
  assert.match(detail, /attachments/);
  assert.match(detail, /\.filter\(\(h\) => Boolean\(h\.reason\)\)/);
  assert.match(detail, /attendance\.teacher/);
  assert.match(detail, /attendance\.lesson_time/);
  const routes = read('frontend/app/education/src/routes.ts');
  assert.match(routes, /path: '\/attendance\/detail\/:sessionId', component: AttendanceDetailPage/);
});

test('reusable Timeline molecule renders history outside a card', () => {
  const timeline = read('frontend/packages/mobile-core/src/ui/molecules/timeline/Timeline.svelte');
  const types = read('frontend/packages/mobile-core/src/ui/molecules/timeline/timeline.types.ts');
  const exportsFile = read('frontend/packages/mobile-core/src/ui/molecules/timeline/index.ts');
  const detail = read('frontend/app/education/src/pages/AttendanceDetailPage.svelte');
  assert.match(types, /export interface TimelineItem/);
  assert.match(timeline, /\{ items, ariaLabel = 'Timeline'/);
  assert.match(timeline, /: TimelineProps = \$props\(\)/);
  assert.match(timeline, /\{#each items as item \(item\.id\)\}/);
  assert.match(timeline, /class="edu-timeline/);
  assert.match(exportsFile, /export \{ default as Timeline \}/);
  assert.match(detail, /import Timeline from '@edulink\/mobile-core\/ui\/molecules\/timeline\/Timeline\.svelte'/);
  assert.match(detail, /<Timeline items=\{historyItems\} ariaLabel=\{t\('attendance\.history'\)\} \/>/);
  assert.doesNotMatch(detail, /att-history-list|att-history-item/, 'history uses reusable Timeline, not old list/card');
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
