# 04 · Data Model

Semua tabel punya kolom `id UUID PK`, `created_at`, `updated_at` (opsional `deleted_at`).

> **Revisi 2026-10 — scope ganda.** Tidak ada lagi `tenant_id` tunggal. Diganti dua:
>
> | Scope | Kolom | Contoh tabel |
> |---|---|---|
> | **Organization** (yayasan) | `organization_id UUID FK NOT NULL` | `users`, `students`, `guardians`, `teachers`, `subjects`, `grade_levels`, `majors`, `bill_types`, `organizations`, `notifications` |
> | **School** (data boundary) | `school_id UUID FK NOT NULL` | `classes`, `class_subjects`, `timetable_slots`, `enrollments`, `attendance_*`, `grades`, `student_bills`, `payments`, `assignments`, `admissions`, `books` |
> | **Ganda** | keduanya, salah satu boleh NULL | `audit_logs`, `announcements`, `imports_exports`, `config_overrides` |
| **Khusus org** | `organization_id`, tanpa `school_id` | `organizations`, `schools`, `education_levels`, `users`, `students`, `guardians`, `teachers`, `subjects`, `grade_levels`, `majors`, `bill_types`, `user_roles`, `notifications`, `files` |
>
> Detail & alasan: `01-product-overview.md` §1.4.

> **Keputusan 2026-10-30 — dua database fisik (`03` §3.3.1).** Satu cluster,
> dua database. Aturan satu kalimat: **semua tabel `platform_*` + billing
> (`plans`, `subscriptions`, `invoices`, `feature_flags`,
> `education_level_templates`) masuk `edulink_platform`; sisanya =
> `edulink_tenant`.**
>
> | Database | Isi |
> |---|---|
> | `edulink_tenant` | Scope table di atas + `organizations`, `schools`, `users`, `user_roles`, semua modul akademik/keuangan/PPDB, `audit_logs`, `config_registry`, `config_overrides` (RLS aktif) |
> | `edulink_platform` | `platform_users`, `platform_audit_logs`, `plans`, `subscriptions`, `invoices`, `feature_flags`, `product_events`, `education_level_templates` |

Tabel **platform** (lintas organization): `organizations`, `schools`, `plans`,
`subscriptions`, `invoices`, `platform_users`, `platform_audit_logs`, `feature_flags`,
`education_level_templates`.

## 4.1 ERD Ringkas

```
organizations 1──* schools                              ← yayasan punya banyak sekolah
organizations 1──* users (staf/guru/admin/ortu)
users *──* schools (via user_roles — 2 dimensi: org-level & school-level)
organizations 1──* education_levels 1──* grade_levels    ← jenjang milik yayasan
organizations 1──* subjects *──* grade_levels
organizations 1──* guardians, students (identitas lintas sekolah)
organizations 1──1 subscription *──1 plan               ← billing di level yayasan

schools 1──* academic_years 1──* classes
classes 1──* enrollments *──1 students                  ← BOUNDARY data siswa
class_subjects 1──* timetable_slots / assignments / assessments / attendance_sessions
users(guru) 1──* class_subjects                         ← boleh >1 sekolah
students 1──* student_bills *──1 bill_types
schools 1──* admissions, books
```

## 4.2 Tabel Platform & Organization (super admin scope)

> ⚠️ **Revisi 2026-10 — model 2-level.** `tenants` dipecah jadi dua: `organizations`
> (yayasan = akun pelanggan) dan `schools` (unit operasional = data boundary).
> Lihat `01-product-overview.md` §1.4.

### organizations (Yayasan)

Satu baris = satu pelanggan = satu tenant.

| Kolom | Tipe | Catatan |
|---|---|---|
| id | uuid PK | |
| name | text | "Yayasan Pendidikan Nusantara" |
| slug | text unique | subdomain: `nusantara` → `nusantara.edulink.id` |
| custom_domain | text nullable | P2 |
| status | enum | pending, onboarding, active, past_due, suspended, terminated |
| branding | jsonb | logo, warna, favicon — **default untuk semua sekolahnya** (`org.branding_scope` menentukan apakah sekolah bisa override) |
| settings | jsonb | timezone, locale, config org-level |
| plan_id | uuid FK | paket aktif |
| trial_ends_at | timestamptz | |
| created_at / updated_at | timestamptz | |

### schools

| Kolom | Tipe | Catatan |
|---|---|---|
| id | uuid PK | |
| organization_id | uuid FK NOT NULL | **wajib** — tidak ada sekolah tanpa yayasan |
| name | text | "SMP Nusantara Bandung" |
| slug | text | unik **per organization** (bukan global) |
| education_level_code | text FK | FK ke `education_levels` |
| status | enum | active, inactive, suspended, closed |
| branding_override | jsonb nullable | hanya dipakai kalau `org.branding_scope = 'school'` |
| npsn | text nullable | ada di sini (bukan di org) |
| address, phone, email | text | |
| created_at / updated_at | timestamptz | |

Unique: `(organization_id, slug)`.

### education_levels (organization scope)

> ⚠️ **Perubahan penting:** sebelumnya level ini milik tenant (sekolah). Sekarang milik
> **organization** — yayasan yang punya portofolio jenjang, sekolah mem-*referensikan*.
> Yayasan dengan SMP + SMA punya 2 kelompok tingkat sekaligus.

```
education_levels:
  id, organization_id FK NOT NULL
  code                  text          -- 'SMP', 'SMA'
  name                  text          -- 'Sekolah Menengah Pertama'
  sort_order            int
  min_grade, max_grade  int           -- 7..9 atau 10..12
  has_promotion         bool          -- false untuk SD
  has_report_card       bool
  is_active             bool
UNIQUE (organization_id, code)
```

Diturunkan dari `education_level_templates` (global, seeded) saat organization dibuat —
dan **dapat ditambah/menghapus** oleh org admin. Sekolah meng-*reference* lewat
`schools.education_level_code`; sekolah TIDAK punya tingkat sendiri.

### platform_users

Super admin & tim support aplikasi Portal. Terpisah dari user organization.
`id, email, password_hash, name, role (superadmin, support), totp_secret, is_active`

### plans / subscriptions / invoices

> ⚠️ **Diekspansi** oleh `17-dynamic-configuration.md` §17.4. Paket **tidak** hardcode —
> ini baris database yang dibuat super admin lewat Plan Builder (`02` A11).
> **Subscription & invoice menempel ke `organization`**, bukan sekolah (kecuali split billing).

```
plans:
  id, code (unique), name, description
  price_monthly int, price_yearly int          -- null = custom (enterprise)
  trial_days int default 14                    -- config platform.trial_days
  trial_max_students int default 100
  max_schools int NULL                        -- NULL = unlimited (enterprise); default 1
                                              -- (catatan: sebagai anotasi perubahan — objects underlying baris DB)
  max_students int NULL                        -- NULL = unlimited, pooled lintas sekolah
  max_storage_gb int NULL
  max_admin_users int NULL
  max_teacher_users int NULL
  retention_days_after_terminate int default 90
  features jsonb                               -- { module_key: bool }
  settings jsonb                               -- config override per plan (17 §17.5)
  sort_order int, is_active bool, is_public bool
  created_at, updated_at

subscriptions:
  id, organization_id, plan_id,
  status(trialing,active,past_due,suspended,cancelled),
  current_period_start, current_period_end,
  trial_ends_at, grace_started_at, terminated_at, purge_scheduled_at

invoices:
  id, organization_id, school_id NULL,        -- NULL = 1 invoice untuk semua sekolah
  amount, status(DRAFT,PENDING,PAID,REFUNDED,OVERDUE),
  issued_at, due_at, paid_at, payload jsonb
```

### organization_school_quotas (soft cap per sekolah)

Kuota keras ada di `plans` (per organization). Ini **soft cap** yang bisa di-set org admin
agar satu sekolah tidak menghabiskan seluruh kuota yayasan.

```
organization_school_quotas:
  organization_id, school_id, quota_type(student|teacher|storage),
  quota_value int,
  created_by, created_at
UNIQUE (organization_id, school_id, quota_type)
```

### config_registry (global, read-only dari sisi tenant)

```
config_registry:
  key                 text PK     -- 'assessment.default_passing_grade'
  value_type          text        -- int, float, bool, string, jsonb, enum, time, date
  default_value       jsonb
  label               text        -- Bahasa Indonesia, untuk UI
  description         text
  scope               text[]      -- ['platform','plan','organization','school','class','subject','user']
  overridable_by_plan bool default true
  min_value, max_value            -- untuk validasi numerik
  allowed_values      text[]      -- untuk enum/multi-select
  options             jsonb       -- untuk select: [{value,label}]
  group               text        -- 'Akademik','Absensi','Keuangan',... (untuk UI group)
  sort_order          int
  depends_on          jsonb       -- [{ key, validation }] untuk validasi lintas-key
  is_sensitive        bool default false
  updated_at
```

### config_overrides (semua override, satu tabel)

```
config_overrides:
  id            bigserial PK
  key           text        -- FK → config_registry.key
  scope         text        -- 'platform','plan','tenant','class','subject','user'
  plan_id       uuid NULL   -- scope='plan'
  organization_id uuid NULL -- scope='organization'
  school_id       uuid NULL -- scope='school'
  class_id      uuid NULL   -- scope='class'
  subject_id    uuid NULL   -- scope='subject'
  class_subject_id uuid NULL -- scope='subject' (paling spesifik)
  user_id       uuid NULL   -- scope='user'
  value         jsonb NOT NULL
  effective_from timestamptz NULL   -- utk config yg berdampak ke data historis (17 §17.11)
  set_by        uuid, set_at timestamptz
UNIQUE (key, plan_id, organization_id, school_id, class_id, subject_id, class_subject_id, user_id)
```

Index untuk resolution cepat:
`CREATE INDEX ON config_overrides (organization_id, key) WHERE scope = 'organization';`
`CREATE INDEX ON config_overrides (school_id, key) WHERE scope = 'school';`
`CREATE INDEX ON config_overrides (class_subject_id, key) WHERE scope = 'subject';`

### role_permission_templates (permission per plan)

```
role_permission_templates:
  id, plan_code text, role text, permission text, effect text  -- allow | deny
UNIQUE (plan_code, role, permission)
```
Menggantikan sebagian `08` §8.7 yang hardcode. Permission `student.delete`,
`payment.refund`, `role.manage` tetap locked kecuali plan ini secara eksplisit mengizinkan.

## 4.3 Identity & Access (organization scope)

> ⚠️ **Revisi 2026-10.** `users` pindah ke **organization** scope (bukan tenant/sekolah),
> dan `role` **tidak lagi** kolom tunggal — role jadi 2 dimensi lewat `user_roles`.

### users

| Kolom | Catatan |
|---|---|
| id, **organization_id** | akun hidup di yayasan, bukan di sekolah |
| email (unique **per organization**) | |
| password_hash | argon2id |
| full_name, phone, photo_url | |
| is_active, last_login_at | |
| extra | jsonb (nip/nik, gelar, dsb) |
| ~~role~~ | **dihapus** — pindah ke `user_roles` |

Catatan: siswa & ortu juga jadi `users`, dengan `students` / `guardians` sebagai relasi
domain (kedua-duanya juga organization-scoped).

### user_roles (2 dimensi)

```sql
CREATE TABLE user_roles (
  id              uuid PK,
  organization_id uuid FK NOT NULL,
  user_id         uuid FK NOT NULL REFERENCES users,
  school_id       uuid FK NULL REFERENCES schools,   -- NULL = otoritas lintas sekolah
  role            text NOT NULL,   -- org: owner|admin|treasurer
                                   -- school: admin|principal|it
                                   --         |teacher|student|parent
                                   --         |finance|librarian|staff
  is_primary      bool DEFAULT false,   -- "sekolah utama" untuk guru/ortu multi-sekolah
  granted_by      uuid FK NULL REFERENCES users,   -- siapa yang menugaskan (D6, 21 §21.3)
  granted_at      timestamptz DEFAULT now(),
  revoked_by      uuid FK NULL REFERENCES users,   -- diisi saat role dilepas (soft, 21 R7)
  revoked_at      timestamptz NULL,
  is_active       bool DEFAULT true    -- false = dilepas tapi baris disimpan (riwayat akses)
);;

-- Aturan: Role org-level (owner/admin/treasurer) HARUS school_id NULL. Role school-level WAJIB school_id NOT NULL
-- (dicek di service + CHECK constraint di DB).
CREATE UNIQUE INDEX user_roles_org_unique
  ON user_roles (user_id, organization_id, COALESCE(school_id, '0'::uuid), role);

CREATE UNIQUE INDEX user_roles_school_unique
  ON user_roles (user_id, school_id)
  WHERE school_id IS NOT NULL;   -- 1 user hanya boleh punya 1 role per sekolah
```

Contoh yang harus didukung:

| User | user_roles |Meaning |
|---|---|---|
| Budi (owner) | `(school_id=NULL, owner)` | lihat semua sekolah |
| Sari (admin SMP) | `(school=SMP, admin)` | hanya SMP |
| Andi (guru) | `(school=SMP, teacher)`, `(school=SMA, teacher)` | ajar di dua sekolah, satu akun |
| Rina (ortu) | `(school_id=NULL, parent)` + `students_guardians` 2 anak | 1 akun, 2 anak beda sekolah |
| Super Admin | tidak punya row di sini | akses lewat role DB khusus |

### user_sessions
`id, user_id, refresh_hash, device, ip, user_agent, expires_at, revoked_at`

### role_permissions (P1)
`organization_id, role, permission, effect` — overriding default role permissions
(bisa juga per-plan lewat `role_permission_templates`, `17` §17.7). Cap jumlah
override per role per organization — anti role explosion (`21` R5).

### audit_logs
```sql
-- Dual-scope: satu tabel, dua kolom FK nullable (school_id NULL = event lintas sekolah)
id, organization_id NOT NULL,
school_id NULL,           -- NULL = organizational-level event
actor_id, action, resource_type, resource_id,
changes jsonb, ip, user_agent, created_at
```
Plus `platform_audit_logs` untuk event lintas organization (Portal).

## 4.4 Akademik Inti (school scope)

> ⚠️ **Revisi 2026-10 — semua tabel di bawah dapat `school_id`.** Ini **data boundary**
> (lihat `01` §1.4). Kolom `organization_id` **TIDAK** ada di tabel-tabel ini —
> organization hanya reachable lewat `school_id → schools.organization_id`.

### academic_years
`id, school_id, name ("2026/2027"), start_date, end_date, is_active`
> TA **per sekolah** — yayasan dengan SMP + SMA punya kalender berbeda.

### semesters
`id, school_id, academic_year_id, name ("Ganjil"/"Genap"), start_date, end_date, is_active`

### education_levels — **sudah didefinisikan di §4.2 (organization scope)**

### grade_levels (per organization, dipakai sekolah-sekolahnya)
`id, organization_id, code ("VII"), name, sort_order, is_graduating bool`
Dibentuk otomatis dari `education_levels` milik organization. Sekolah mereference lewat
`classes.grade_level_id`; sekolah **tidak** punya tabel tingkat sendiri — supaya SMP dan
SMA dalam satu yayasan tidak bentrok kodenya.

### majors (per organization)
`id, organization_id, code, name ("IPA","RPL","TKJ"), is_active, sort_order`

### curricula (global, seeded)
`code PK (merdeka, k13, k13_revisi), name, description, structure jsonb,
grading_scale jsonb, default_weights jsonb, report_components jsonb, is_active`

### classes
| Kolom | Catatan |
|---|---|
| id, **school_id**, academic_year_id | |
| name | "XII RPL 1" |
| `grade_level_id` | FK ke `grade_levels` (organization-scoped) |
| `major_id` | FK ke `majors`, nullable (SMA/SMK) |
| homeroom_teacher_id FK users, capacity | |

### subjects (organization scope — mapel sama bisa dipakai di semua sekolah)
`id, organization_id, code, name, grade_level_ids uuid[] (FK ke grade_levels), is_active`
> Kenapa org-scoped: yayasan dengan SMP + SMA punya "Matematika" di **dua** jenjang —
> dua baris `subjects` berbeda, tapi **satu guru** bisa mengajar keduanya tanpa akun ganda.

### class_subjects (school scope — penempatan mengajar)
`id, school_id, class_id, subject_id, teacher_id, weekly_hours,
 passing_grade numeric(5,2)`
> Ini tabel yang mendefinisikan "guru ini mengajar mapel itu di sekolah ini".
> `teacher_id` = `users.id` yang punya `user_roles.role='teacher'` dengan `school_id` cocok.

### timetable_slots
`id, school_id, class_subject_id, day_of_week, start_time, end_time, room`

### enrollments (school scope — **the boundary** untuk data siswa)
`id, school_id, student_id, class_id, academic_year_id,
 status(active,transferred,graduated,dropped), enrolled_at`
Unique(student_id, academic_year_id, school_id).

### students (organization scope — identitas lintas sekolah)
`id, organization_id, user_id (nullable → diinvite), nis, nisn, full_name, gender,
birth_date, birth_place, address, photo_url, religion, entry_year, status, extra jsonb`
Unique(organization_id, nis).
> Pindah antar sekolah dalam yayasan = **enrollment baru**, bukan siswa baru.
> Riwayat nilai & absensi lama tetap nyambung.

### guardians (organization scope)
`id, organization_id, user_id nullable, full_name, phone, relationship, occupation`

### student_guardians
`id, organization_id, student_id, guardian_id, is_primary`

### teachers (organization scope — profil guru)
`id, organization_id, user_id, nip, is_active`

> ⚠️ **`subject_specialty` dihapus.** Relasi mapel guru sepenuhnya lewat `class_subjects`.
> Kalau `org.teacher_single_subject_across_levels = false` (default), satu guru **tidak**
> boleh punya `class_subjects` dengan mapel yang sama di 2 jenjang berbeda — dicek saat
> assign, bukan lewat tabel terpisah.

## 4.5 Absensi (school scope)

### attendance_sessions
`id, school_id, class_id, date, recorded_by, type(daily, subject), class_subject_id, note`

### attendance_records
`id, school_id, session_id, student_id, status(had,sakit,izin,alpa,terlambat), check_in_at, note`
Unique(session_id, student_id).

## 4.6 Penilaian (school scope)

### assessments
`id, school_id, class_subject_id, semester_id, name, type(uh,pts,pas,tugas,praktik),
weight, max_score, date`

### grades
`id, school_id, assessment_id, student_id, score, graded_by, graded_at, note`
Unique(assessment_id, student_id).

### report_cards (P1)
`id, school_id, semester_id, student_id, payload jsonb, pdf_url, published_at, status`

## 4.7 Tugas & Materi (school scope)

### assignments
`id, school_id, class_subject_id, title, description, attachments jsonb[], due_date,
max_score, created_by, published_at`

### assignment_submissions
`id, school_id, assignment_id, student_id, content, files jsonb[], submitted_at, late,
score, feedback, graded_by, status`
Unique(assignment_id, student_id).

### materials
`id, school_id, class_subject_id, title, body, attachments jsonb[], created_by, published_at`

## 4.8 Keuangan

### bill_types (organization scope — jenis SPP sama untuk semua sekolah yayasan)
`id, organization_id, name ("SPP"), default_amount, frequency(monthly,once,term), is_active`

### student_bills (school scope — tagihan selalu milik anak di sekolah tertentu)
`id, school_id, student_id, bill_type_id, period ("2026-10"), amount, due_date,
discount, status(unpaid,partial,paid,void)`

### payments (school scope)
`id, school_id, student_bill_id, amount, method(cash,transfer,va,gateway),
reference_no, proof_url, status(pending,verified,rejected), recorded_by, verified_by, paid_at`
Unique(reference_no) — **global**, bukan per sekolah (lihat §4.13).

## 4.9 Komunikasi

### announcements (school scope)
`id, school_id, author_id, title, body, audience(all,class,personal), class_ids jsonb,
user_ids jsonb, attachments jsonb[], published_at, expires_at`
> Pengumuman lintas sekolah (dari yayasan) → `school_id NULL` + `organization_id` set.

### notifications (organization scope — user harus lintas sekolah bisa lihat)
`id, organization_id, user_id, school_id NULL, type, title, body, data jsonb, read_at, channel`

## 4.10 PPDB (P1, school scope)

admissions: `id, school_id, year, name, status(open,closed), settings jsonb`
admission_applications: `id, school_id, admission_id, reg_no, applicant_name, dob,
parent_contact, documents jsonb[]/uploads, test_scores jsonb,
status(submitted,verified,tested,accepted,rejected,waitlisted,enrolled),
converted_student_id nullable`

## 4.11 Perpustakaan & Inventaris (P2, school scope)

books: `id, school_id, isbn, title, author, category, stock`
book_loans: `id, school_id, book_id, student_id, borrowed_at, due_at, returned_at, fine`

## 4.12 Flag & Config

| Tabel | Fungsi |
|---|---|
| `feature_flags` | organization_id, key, enabled, rollout jsonb |
| `webhook_endpoints` | integrasi tenant (P2) |
| `files` | metadata file (S3 key, owner, size, mime, **organization_id**) |
| `imports_exports` | job: organization_id, school_id NULL, type, status, file_url, error, processed_by |

## 4.12b Konsolidasi Lintas-Sekolah (P1)

Tabel untuk fitur org-level yang menggabungkan data antar sekolah.

### organization_reports (P1)
`id, organization_id, type (enrollment_consolidated|financial_consolidated|grade_stats),
school_ids uuid[], period, payload jsonb, generated_by, generated_at`
> Tidak materialized. Data live di-*aggregate* saat query, dengan RLSorganization-level.
> Kalau volumenya besar nanti → **read replica** atau materialization terjadwal.

### transfers_between_schools (P1)
`id, organization_id, from_school_id, to_school_id, student_id, requested_by,
approved_by, status(requested,approved,rejected,executed), note, created_at`
> Dipakai saat siswa transfer antar sekolah dalam yayasan (lihat `07` §7.4.4).
> `executed` = buat enrollment baru + set enrollment lama `status='transferred'`.

## 4.13 Indeks & Constraint Penting

- Semua tabel school-scoped: index `(school_id, ...)` — **wajib**, ini yang dipakai RLS.
- Semua tabel org-scoped: index `(organization_id, ...)`.
- `users`: unique(organization_id, email); `students`: unique(organization_id, nis)
- attendance_records: unique(session_id, student_id)
- grades: unique(assessment_id, student_id)
- `user_roles`: unique(user_id, school_id) WHERE school_id IS NOT NULL
- student_bills: unique(school_id, student_id, bill_type_id, period)
- audit_logs: index (organization_id, created_at), (school_id, created_at), (actor_id)
- Partial index untuk notifikasi belum dibaca: `(user_id) WHERE read_at IS NULL`

---

## 4.13b RLS & Scope (contoh implementasi)

```sql
-- Session variable, di-set SETIAP TRANSACTION oleh API (03 §3.4 Lapis 2)
SET LOCAL app.current_organization = '<uuid>';
SET LOCAL app.accessible_schools  = '<uuid1>,<uuid2>,<uuid3>';

-- School-scoped table: WAJIB terisolasi per sekolah
ALTER TABLE attendance_records ENABLE ROW LEVEL SECURITY;
CREATE POLICY school_isolation ON attendance_records
  USING (
    school_id = ANY (
      string_to_array(current_setting('app.accessible_schools'), ',')::uuid[]
    )
  );

-- Org-scoped table: terisolasi per yayasan
ALTER TABLE students ENABLE ROW LEVEL SECURITY;
CREATE POLICY org_isolation ON students
  USING (
    organization_id = current_setting('app.current_organization')::uuid
  );

-- Platform staff (Portal): role DB terpisah, RLS tidak berlaku
-- app_bypass_rls  → SET LOCAL app.bypass_rls = on (hanya role platform_staff)
```

**Aturan wajib:**
1. `accessible_schools` **tidak pernah** kosong untuk user yang sudah login. Kalau kosong
   (user tidak punya satu pun sekolah), API harus return `403`, bukan query tanpa filter.
2. Setiap query harus punya `school_id IN (...)` atau `organization_id = ...`.
   Kalau tidak, **tolak** di code review — jangan bergantung pada RLS saja.
3. Test isolation (`08` §8.9, `10` §10.10) harus menguji **dengan RLS aktif**.
   Test yang mematikan RLS hanya menguji lapis aplikasi saja.

---

## 4.14 Delta dari Dokumen Turunan (07–16)

Tabel & kolom tambahan yang dibutuhkan oleh dokumen yang lebih baru. **Wajib diimplementasikan
bersamaan**, bukan menyusul — karena `07-business-rules.md`, `10`, `11`, `12`, dan `15`
semuanya merujuk ke sini.

### 4.14.1 Akademik & penilaian

**`class_subjects`** — tambah kolom:
| Kolom | Tipe | Catatan |
|---|---|---|
| `passing_grade` | numeric(5,2) | KKM, default 70 (`07` §7.2.4) |

**`grade_weight_configs`** (baru)
`id, organization_id, school_id NULL, subject_id nullable, class_subject_id nullable, component_type
(tugas|uh|pts|pas|praktik), weight numeric(5,2), is_active`
Resolusi tenant → subject → class_subject, total bobot per class_subject harus 100.

**`assessments`** — tambah: `semester_id` (nullable, jika lintas semester),
`is_remedial bool`, `replaces_assessment_id uuid nullable` (`07` §7.2.3).

**`remedial_attempts`** (baru, untuk batas 2 per mapel/semester)
`id, school_id, assessment_id, student_id, attempt_no, score, approved_by nullable, created_at`
Unique(assessment_id, student_id, attempt_no).

**`attendance_records`** — tambah: `reason text`, `reason_code`, `late_minutes int`,
`override_by uuid nullable`, `override_reason text`.

**`attendance_sessions`** — tambah: `status(draft,submitted,locked)`,
`submitted_at`, `locked_at`, `client_session_id uuid unique` (untuk offline sync, `12` §12.2),
`edited_by uuid nullable`, `edit_reason`.

**`promotion_holds`** (baru, `07` §7.4.2)
`id, school_id, student_id, from_class_id, to_class_id nullable, academic_year_id,
reason(text), failed_criteria jsonb, needs_placement bool, resolved_at, resolved_by`

### 4.14.2 Keuangan

**`student_bills`** — tambah: `discount_amount int`, `discount_label text`,
`prorate_factor numeric(4,2)`, `voided_at timestamptz nullable`, `void_reason text`,
`voided_by uuid nullable`.

**`payments`** — ubah `reference_no` menjadi unique **global** (bukan per tenant) untuk
mencegah transfer ganda terdaftar dua kali (`07` §7.5.4). Tambah:
`overpayment_amount int`, `credited_to_credit_id uuid nullable`.

**`student_credits`** (baru, `07` §7.5.4)
`id, school_id, student_id, amount int, source_payment_id uuid nullable,
applied_to_bill_id uuid nullable, balance int, created_at, description`
Overpayment **tidak boleh hilang** — ia menjadi kredit dan auto-offset ke tagihan berikutnya.

**`payments`** — tambah `refunded_at`, `refunded_by`, `refund_reason` (§7.5.5).

### 4.14.3 Identitas & lifecycle (`10`)

**`users`** — tambah:
| Kolom | Catatan |
|---|---|
| `login_id` | Untuk siswa = `nis`; untuk wali = email atau no HP |
| `must_change_password` | bool |
| `failed_login_count` | int |
| `locked_until` | timestamptz nullable |
| `data_status` | enum: active, inactive, alumni, deleted |

**`activation_codes`** (baru, `10` §10.4)
`id, organization_id, user_id, purpose(student|guardian|staff), code_hash,
expires_at, used_at, issued_by, channel, attempts, max_attempts`
Code disimpan **hash**. Index unique pada `code_hash`. Maks 5 percobaan.

**`organizations`** — tambah:
| Kolom | Catatan |
|---|---|
| `onboarding_state` | jsonb — progress wizard (`10` §10.2) |
| `dpa_signed_at`, `dpa_version` | bukti DPA (`11` §11.3 L-3) |
| `trial_ends_at` | sudah ada di §4.2 |
| `terminated_at`, `purge_scheduled_at`, `purged_at` | lifecycle terminate (`10` §10.5) |
| `contact_dpo` | kontak Data Protection Officer sekolah (`11` §11.1) |

**`tenant_settings`** → **`organization_settings`** (baru, `07` §7.10)
`id, organization_id unique, school_id NULL, timezone, locale, currency, settings jsonb, integrations jsonb,
schedule_settings jsonb, billing_settings jsonb, updated_by, updated_at`
(configurable per-tenant; default rules dibaca dari sini)

### 4.14.4 Privasi & consent (`11`)

**`consent_records`** (baru)
`id, organization_id, subject_user_id, guardian_user_id nullable,
consent_type(processing|photo_publication|wa_communication|marketing),
document_version, granted_at, revoked_at, evidence_file_id nullable,
collected_by, ip, user_agent`
**Tidak pernah dihapus.** Tabel ini tidak punya soft delete maupun purge job.

**`data_requests`** (baru, `11` §11.6)
`id, organization_id, subject_user_id, request_type(access|correction|deletion|portability),
status(received,verifying,processing,completed,rejected), requested_at, due_at,
completed_at, handled_by, rejection_reason, evidence jsonb`

**`photos`** — tambah `consent_revoked_at timestamptz nullable` + `is_public bool`.

### 4.14.5 Offline sync (`12`)

**`sync_logs`** (baru)
`id, organization_id, user_id, device_id, idempotency_key uuid unique, entity_type,
payload jsonb, status(synced|conflict|rejected|expired), conflicts jsonb,
server_version int, client_submitted_at, received_at, synced_at`
Idempotency key = UUID buatan client; unik global → retry tidak pernah duplikat (`12` §12.3 K5).

**`students`** — tambah `version int default 1` untuk deteksi konflik.
**`attendance_records`** — tambah `version int default 1`, `client_id uuid nullable`.

### 4.14.6 Integrasi & platform (`13`)

**`integration_logs`** (baru)
`id, organization_id, provider, operation, direction(outbound|inbound), entity_type,
entity_id, status(ok|error|retry), payload_redacted jsonb, error, latency_ms,
created_at` (payload **sudah** di-redact PII sebelum disimpan)

**`webhook_events`** (baru)
`id, provider, external_id, event_type, payload jsonb, processed_at, status,
organization_id nullable, school_id nullable, signature_valid bool`
Unique(provider, external_id) → callback duplikat aman (`13` §13.5).

**`feature_flags`** — sudah ada di §4.12, tambahkan `key` + `enabled` unique per tenant.

### 4.14.7 Analytics (`15`)

**`product_events`** (baru, platform-level, tanpa RLS tenant)
```
id BIGSERIAL PK, event TEXT, organization_id UUID NULL, user_id UUID NULL,
actor_role TEXT, properties JSONB, occurred_at TIMESTAMPTZ
```
Index: `(event, occurred_at)`, `(organization_id, occurred_at)`, `(user_id, occurred_at)`.
Retensi 24 bulan lalu di-rollup ke `product_events_daily`.
**Tidak boleh** berisi PII — hanya id dan enum (`15` §15.5 prinsip 4).

**`product_events_daily`** (rollup)
`date, event, organization_id NULL, count`, unique(date, event, organization_id).

### 4.14.8 Permission (`08`)

**`role_permissions`** — ganti `roles_permissions` (§4.3) dengan bentuk eksplisit:
`id, organization_id nullable (NULL = global default), role, permission, effect(allow|deny),
created_by, created_at`, unique(organization_id, role, permission).
`organization_id NULL` = default platform; baris organization = override.

**`tenants`** — tambah `plan_id` sudah ada; `subscriptions` sudah ada di §4.2.

### 4.14.9 Ringkasan tabel baru

| Tabel | Baris | Sumber |
|---|---|---|
| `grade_weight_configs` | ~20/tenant | `07` §7.2.1 |
| `remedial_attempts` | ~2% siswa/semester | `07` §7.2.3 |
| `promotion_holds` | ~5%/kelas/tahun | `07` §7.4.2 |
| `student_credits` | ~5% siswa/semester | `07` §7.5.4 |
| `activation_codes` | 1/siswa (purge setelah dipakai) | `10` §10.4 |
| `tenant_settings` | 1/tenant | `07` §7.10 |
| `consent_records` | 2–4/siswa | `11` §11.4 |
| `data_requests` | jarang | `11` §11.6 |
| `sync_logs` | ~30/guru/hari (purge 90 hari) | `12` §12.6 |
| `integration_logs` | tinggi (purge 30 hari) | `13` §13.1 |
| `webhook_events` | rendah | `13` §13.5 |
| `product_events` | tinggi (24 bulan) | `15` §15.6 |
| `product_events_daily` | rendah | `15` §15.6 |
| `role_permissions` | ~500 global | `08` §8.5 |
| `config_registry` | ~60 key (global) | `17` §17.3 |
| `config_overrides` | ~30/tenant + per-kelas | `17` §17.2 |
| `role_permission_templates` | ~200/plan | `17` §17.7 |
| `education_levels` | 4 baris (global) | `17` §17.6 |
| `grade_levels` | 3–6/tenant | `17` §17.6 |
| `majors` | 0–8/tenant (SMA/SMK) | `17` §17.6 |
| `curricula` | 3–5 baris (global) | `17` §17.6 |
