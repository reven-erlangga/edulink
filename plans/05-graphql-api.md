# 05 · Desain API GraphQL

## 5.1 Prinsip

- **Strawberry** (code-first, type-safe, Python native) — schema didefinisikan di kode.
- **Schema-first naming convention**: `Query`/`Mutation` dipisah modul; satu modul per domain (auth, students, attendance, grades, billing, …).
- **Relay-style pagination** (cursor, `first/after`) untuk semua list agar konsisten.
- **Tidak ada N+1**: semua relasi lewat **DataLoader**.
- Resolver tipis; logika bisnis di `services/`. Resolver: parse input → panggil service → kembalikan type.
- Semua error pakai **union/error payload pattern**, bukan generic error (kecuali auth).

## 5.2 Dua Skema

| Endpoint | Actor | Cakupan |
|---|---|---|
| `/graphql` | user organization (org user: owner/admin/treasurer · school user: admin/principal/teacher/it/student/parent/…) | scoped `accessible_school_ids` |
| `/admin/graphql` | platform staff (superadmin/support) | lintas organization, eksplisit |

Keduanya share context infra (db, loaders) tapi tipe & resolver berbeda.

## 5.3.Context & Guards

```python
@strawberry.type
class Query:
    @strawberry.field(permission=IsAuthenticated())
    async def me(self, info: Info[Context, None]) -> UserType: ...

    @strawberry.field
    async def students(self, info, first: int = 20, after: str | None = None,
                       search: str | None = None,
                       class_id: UUID | None = None) -> StudentConnection:
        # guard otomatis dari decorator: @permission("students.read")
        ...
```

Permission strings: `students.read|create|update|delete`, `grades.write`, `billing.read`, dst. Guard membaca dari role → permission map (cache Redis).

## 5.4 Konvensi Mutasi

Setiap mutasi punya **payload type** + **error union**:

```graphql
mutation CreateStudent($input: CreateStudentInput!) {
  createStudent(input: $input) {
    ... on CreateStudentSuccess { student { id fullName } }
    ... on ValidationError { errors { field message } }
    ... on QuotaExceeded { limit used }
    ... on PermissionDenied { message }
  }
}
```

## 5.5 Modul Schema (Client)

### auth
```graphql
type Mutation {
  login(email: String!, password: String!): LoginPayload        # access+refresh
  refreshToken: LoginPayload
  logout: Boolean
  requestPasswordReset(email: String!): Boolean
  resetPassword(token: String!, newPassword: String!): Boolean
}
type Query {
  me: MeType!
  mySessions: [UserSession!]!
  revokeSession(id: UUID!): Boolean
}
```

### students
```graphql
type Query {
  students(first: Int, after: String, search: String, classId: UUID, status: StudentStatus): StudentConnection!
  student(id: UUID!): Student!
}
type Mutation {
  createStudent(input: CreateStudentInput!): CreateStudentPayload!
  updateStudent(id: UUID!, input: UpdateStudentInput!): UpdateStudentPayload!
  deleteStudent(id: UUID!): DeleteStudentPayload!
  importStudents(file: Upload!, dryRun: Boolean!): ImportJobPayload!
  enrollStudent(studentId: UUID!, classId: UUID!): EnrollmentPayload!
  promoteStudents(classId: UUID!, toClassId: UUID!): PromotePayload!
}
type Student {
  id nis nisn fullName gender birthDate photoUrl status
  class: Class          # enrollment aktif TA berjalan
  guardians: [Guardian!]!
  bills(page…): BillConnection
}
```

### attendance
```graphql
type Query {
  attendanceSession(classId: UUID!, date: Date!): AttendanceSession
  attendanceSummary(classId: UUID!, from: Date!, to: Date!): [AttendanceSummaryRow!]!
  myAttendance(studentId: UUID!, semesterId: UUID!): [AttendanceRecord!]!
}
type Mutation {
  openAttendanceSession(classId: UUID!, date: Date!): AttendanceSessionPayload!
  submitAttendance(sessionId: UUID!, records: [AttendanceRecordInput!]!): AttendanceSessionPayload!
}
```

### grades & assignments
```graphql
type Query {
  assessments(classSubjectId: UUID!, semesterId: UUID!): [Assessment!]!
  grades(assessmentId: UUID!): [Grade!]!
  myGrades(studentId: UUID!, semesterId: UUID!): [Grade!]!   # ortu: hanya anaknya
}
type Mutation {
  createAssessment(input: CreateAssessmentInput!): AssessmentPayload!
  submitGrades(assessmentId: UUID!, items: [GradeItemInput!]!): GradeResultPayload!  # bulk
  createAssignment(input: …): AssignmentPayload!
  submitAssignment(id: UUID!, input: SubmitAssignmentInput!): SubmissionPayload!
  gradeSubmission(id: UUID!, score: Int!, feedback: String): SubmissionPayload!
}
```

### billing
```graphql
type Query {
  bills(filter: BillFilter): BillConnection!
  unpaidSummary(classId: UUID): [StudentUnpaidRow!]!
  paymentHistory(studentId: UUID!): [Payment!]!
}
type Mutation {
  generateBills(input: GenerateBillsInput!): GenerateBillsPayload!   # massal per kelas/TA
  recordPayment(input: RecordPaymentInput!): PaymentPayload!
  verifyPayment(id: UUID!, approve: Boolean!, note: String): PaymentPayload!
}
```

### announcements & timetable
```graphql
announcements(audience: Audience, first: Int, after: String)
createAnnouncement(input: …)
timetable(classId: UUID!, semesterId: UUID!): [TimetableSlot!]!
upsertTimetableSlot(input: TimetableSlotInput!): TimetableSlotPayload!   # cek bentrok → ConflictError
```

### dashboards
```graphql
type Query {
  dashboard: Dashboard!   # polimorfik berdasar role:
  # schoolDashboard: totals siswa/guru, absensi hari ini, tagihan tertunggak
  # teacherDashboard: kelas hari ini, tugas menunggu dinilai
  # studentDashboard: jadwal hari ini, tugas dekat deadline, tagihan
  # parentDashboard: ringkasan anak-anak
}
```

## 5.6 Modul Schema (Admin App)

```graphql
type Query {
  organizations(first, after, search, status): OrganizationConnection!
  organization(id: UUID!): OrganizationDetail!
  schools(first: Int, after: String, status: SchoolStatus): SchoolConnection!
  platformStats: PlatformStats!   # jumlah organization, jumlah sekolah, MRR, churn
  organizationHealth(id: UUID!): OrganizationHealth!  # monitoring per organization
  auditLogs(filter: AdminAuditFilter): AuditLogConnection!
}
type Mutation {
  createTenant(input: CreateTenantInput!): CreateTenantPayload!   # ± buat owner+send email invite
  updateTenantStatus(id: UUID!, status: TenantStatus!, reason: String): TenantPayload!
  changeTenantPlan(id: UUID!, planId: UUID!): TenantPayload!
  impersonateOrganizationOwner(id: UUID!): ImpersonationPayload!   # token dikunci org, auditlog
  resetTenantOwnerPassword(id: UUID!): Boolean
  setTenantFeatureFlag(id: UUID!, key: String!, enabled: Boolean!): TenantPayload!
  recordInvoicePayment(invoiceId: UUID!, input: …): InvoicePayload!
}
```

Impersonation wajib: audit log + notifikasi ke owner yayasan + expiry ketat.

## 5.7 Endpoint Lain (non-GraphQL, tetap di FastAPI)

| Endpoint | Fungsi |
|---|---|
| `POST /auth/login`, `/auth/refresh` | HTTP semantik, cookie httpOnly refresh |
| `GET /healthz`, `/readyz` | healthcheck |
| `GET /files/{id}` | download via signed URL |
| `POST /webhooks/midtrans` | callback payment gateway |
| `GET /.well-known/` (optional) | |

## 5.8 Download File & Upload

- Upload: GraphQL `scalar Upload` (multipart) → disimpan object storage → return `File {id, url(signed)}`
- Download hasil (PDF rapor, export Excel): mutasi men-return job → polling `importsExports(id)` → signed URL. Untuk job berat pakai queue (Arq) + notifikasi selesai.

## 5.9 Realtime (P1)

- notifikasi in-app: WebSocket over GraphQL subscriptions (`@strawberry.channels`) via Redis pub/sub — notifikasi, update status pembayaran, dsb.
