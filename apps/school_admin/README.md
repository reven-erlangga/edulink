# S4 · School Admin

## Purpose

Own school administration data and finance operations.

## Boundaries

**In scope**

- Students, guardians, teachers, guardian links
- Activation codes and student imports
- PPDB admissions
- Staff attendance, teacher leaves, extracurriculars, staff tasks
- Bill types, student bills, bulk billing
- Payments, payment gateway credentials, transactions, webhooks

**Out of scope**

- User authentication and sessions
- Academic classes, assessments, grades
- Attendance sessions and exams
- Chat and media storage
- Platform billing and subscriptions

## Owned Data

`students`, `guardians`, `student_guardians`, `teachers`, `activation_codes`,
`student_import_jobs`, `ppdb_applications`, `staff_attendance`,
`teacher_leaves`, `extracurriculars`, `staff_tasks`, `bill_types`,
`student_bills`, `bulk_bill_runs`, `payments`, `payment_gateway_credentials`,
`payment_gateway_transactions`.

## Current Source Modules

- `backend/app/features/people`
- `backend/app/features/operations`
- `backend/app/features/finance`
- `backend/app/domains/tenant/services/{finance,import_engine}.py`
- Payment webhook in `backend/app/main.py`

## Cross-Service Contracts

- Exposes student, guardian, teacher lookup to S2, S3, S5.
- Uses S1 for auth, permission checks, config, invitation/account creation.
- Reads class/enrollment reference from S2 when needed.
- Uses S5 for notifications and file storage.

## Extraction Order

After S1, before S2 and S3. Extract the People slice first because Academic and
Attendance depend on student/teacher references, then move Finance and Operations.
