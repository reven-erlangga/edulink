# S2 · Academic

## Purpose

Own academic master data, teaching and assessment flows, and learning content metadata.

## Boundaries

**In scope**

- Academic years, semesters, curricula, grade levels, majors
- Classes, subjects, class subjects, enrollments
- Timetable slots
- Assessments, grades, report cards, analytics
- Assignments, submissions, materials, learning video metadata

**Out of scope**

- User accounts, roles, credentials
- Student and teacher master data
- Attendance sessions and records
- Exams, attempts, proctoring
- Binary media storage and transcoding
- Billing and payments

## Owned Data

`academic_years`, `semesters`, `curricula`, `grade_levels`, `majors`,
`classes`, `subjects`, `class_subjects`, `enrollments`, `timetable_slots`,
`assessments`, `grades`, `report_cards`, `assignments`,
`assignment_submissions`, `class_materials`, `material_attachments`,
`learning_videos` metadata.

## Current Source Modules

- `backend/app/features/academics`
- `backend/app/features/assessments`
- `backend/app/features/assignments`
- `backend/app/domains/tenant/services/academics.py`

## Cross-Service Contracts

- Reads student and teacher references from S4.
- Uses S1 for permission checks and config.
- Uses S5 for notifications, object storage, PDF generation, media processing.
- Exposes class and enrollment lookups to S3 and S4.

## Extraction Order

After S1 and the S4 People slice. Before Attendance & CBT.
