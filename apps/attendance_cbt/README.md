# S3 · Attendance & CBT

## Purpose

Own attendance operational flows and computer-based exam execution.

## Boundaries

**In scope**

- Attendance sessions, records, check-ins, attachments, sync logs
- QR, geofence, and voice attendance
- Exam authoring, publishing, closing
- Exam attempts, answers, auto-grading, results
- Proctoring events and monitoring
- Offline attendance sync

**Out of scope**

- Student master data
- Class and enrollment master data
- Grades outside exam results
- User auth and permission definitions
- Media storage and PDF generation
- Notification delivery

## Owned Data

`attendance_sessions`, `attendance_records`, `attendance_checkins`,
`attendance_record_attachments`, `attendance_sync_logs`, `exams`,
`exam_questions`, `exam_options`, `exam_attempts`, `exam_answers`,
`exam_events`.

## Current Source Modules

- `backend/app/features/attendance`
- `backend/app/features/cbt`
- `backend/app/domains/tenant/services/{attendance_qr,attendance_voice,geo,cbt}.py`

## Cross-Service Contracts

- Reads student data from S4 and class/enrollment data from S2.
- Uses S1 for permission checks and config.
- Uses S5 for notifications, attachments, object storage.
- Exposes exam result summaries to S2 if report cards need them.

## Extraction Order

After Academic. Attendance and CBT stay together because both are
real-time school-time workloads sharing student/class context.
