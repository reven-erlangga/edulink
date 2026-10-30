# 17 · Dynamic Configuration & Config Engine

> **Keputusan produk:** hampir **tidak ada angka atau aturan bisnis yang hardcode di kode**.
> Semua aturan, batas, label, dan struktur configurable dari beberapa lapis.
> presently_hardcoded di `07-business-rules.md` berubah menjadi **nilai default** yang bisa
> ditimpa. Feature baru yang butuh aturan baru **tidak boleh** menambah konstanta di Python.

Ini penting untuk alasan bisnis, bukan sekadar elegensi teknis:
- Politeknik & SMK punya aturan **jurusan**; SMA punya **pilihan**; SD tidak punya rapor yang
  sama. Satu sekolah punya KKM 75, sekolah lain 70.
- Authorization: tiap yayasan butuh aturan sendiri.
- Kalau aturan hardcode, setiap variasi sekolah butuh **release baru**.

---

## 17.1 Prinsip

| Prinsip | Artinya |
|---|---|
| **Config, bukan konstanta** | Tidak ada `if school.grade == 12` di service. |
| **Default = fallback, bukan kebenaran** | Default di kode hanya dipakai kalau tidak ada config. |
| **Terdokumentasi & bertipe** | Setiap key ada di registry dengan tipe, batas, dan deskripsi. |
| **Dapat dicari** | UI "Tampilkan semua pengaturan sekolah" — sekolah bisa melihat & mengubah aturannya sendiri. |
| **Versioned** | Perubahan config tercatat (siapa, kapan, dari → ke). |
| **Hierarkis** | Config bisa diwarisi: platform → plan → organization → school → kelas → mapel → pengguna. |
| **Org-first** | Semua config punya default **per organization** dan **per sekolah**, bukan global. |

---

## 17.2 Lapis Resolusi Config (Config Resolution Chain)

Nilai final untuk sebuah setting =

```
  PLATFORM_DEFAULT   ← fallback terakhir (config_registry.default_value)
        ↓ override
  PLAN_DEFAULT      ← bawaan paket (Basic/Standard/Premium)
        ↓ override
  ORGANIZATION      ← pengaturan yayasan (set admin yayasan)
        ↓ override
  SCHOOL            ← pengaturan sekolah (set admin sekolah)
        ↓ override
  CLASS             ← pengecualian per kelas
        ↓ override
  SUBJECT           ← pengecualian per mapel / class_subject
        ↓ override
  USER              ← preferensi pribadi (mis. tema, notifikasi)
```

Contoh: `assessment.default_passing_grade`
- Basic punya default 70.
- **Yayasan** A set 75 → semua sekolahnya default 75.
- **Sekolah** B (dalam yayasan A) set 80 → hanya sekolah B yang 80.
- Kelas XII IPA set KKM 85 untuk mapel Fisika → hanya kelas itu.
- Guru tidak bisa override KKM (read-only, itu wewenang admin).

> **Aturan konsekuensi:** config yang `scope` tidak menyertakan `organization` (atau
> `school`) tidak boleh di-set di level itu — API menolak dengan error yang jelas.

**Aturan:** setiap lapis hanya boleh override key yang diizinkan untuk lapis tersebut
(`overridable_by_scope` di registry). Guru **tidak boleh** mengubah bobot nilai.

### Prioritas resolution di kode

```python
# api/app/services/config.py

async def resolve(ctx: Context, key: str, scope: Scope | None = None) -> Any:
    # 1. cek override paling spesifik (user → subject → class → school → organization)
    override = await _find_override(ctx, key, scope)
    if override is not None:
        return override

    # 2. config sekolah
    school_val = _settings_get(ctx.school.settings, key)
    if school_val is not None:
        return school_val

    # 3. config organization
    org_val = _settings_get(ctx.organization.settings, key)
    if org_val is not None:
        return org_val

    # 4. plan default
    plan_val = _plan_settings_get(ctx.organization.plan.settings, key)
    if plan_val is not None:
        return plan_val

    # 5. platform default
    return PLATFORM_DEFAULTS.get(key)

# helpers yang dipakai di service, bukan angka langsung
kkm = await resolve(ctx, "assessment.default_passing_grade")
batas_izin = await resolve(ctx, "attendance.max_excused_days")
```

**Anti-pattern yang dilarang:**
```python
# ❌ JANGAN
if score >= 70: ...          # magic number
if status == 'izin' and days > 6: ...   # magic number
if user.role == 'admin': ...          # hardcode role

# ✅ PAKAI
kkm = await resolve(ctx, "assessment.default_passing_grade")
if score >= kkm: ...
if needs_permission(ctx, "attendance.override"): ...
```

---

## 17.3 Config Registry (Daftar Key)

Semua key terdaftar di satu tempat. Tiap key punya: tipe, default, rentang valid, dan
siapa boleh mengubahnya.

### Registri — Akademik & Nilai

| Key | Tipe | Default | Valid | Override oleh | Dipakai di |
|---|---|---|---|---|---|
| `assessment.default_passing_grade` | int | 70 | 1–100 | organization, school, class, subject | `07` §7.2.4 |
| `assessment.weight_default` | jsonb | `{tugas:30,uh:20,pts:25,pas:25}` | total=100 | organization, school, class_subject | `07` §7.2.1 |
| `assessment.min_completion_pct` | int | 50 | 0–100 | organization, school | `07` §7.2.2 (kelengkapan nilai) |
| `assessment.score_min` | numeric | 0 | ≥0 | organization, school | validasi score |
| `assessment.score_max` | numeric | 100 | >min | organization, school | validasi score |
| `assessment.score_decimals` | int | 1 | 0–2 | organization, school | pembulatan |
| `assessment.max_remedial_per_assessment` | int | 1 | 0–3 | organization, school | `07` §7.2.3 |
| `assessment.max_remedial_per_subject` | int | 2 | 0–5 | organization, school | `07` §7.2.3 |
| `assessment.require_remedial_reason` | bool | true | — | organization, school | `07` §7.2.3 |
| `assessment.allow_multiple_scores` | bool | false | — | organization, school | apakah boleh nilai lebih dari 1 |
| `assessment.types` | jsonb | `[uh,pts,pas,tugas,praktik]` | — | organization, school | dropdown jenis nilai (`07` §7.2.1) |
| `report.default_template_id` | uuid | null | — | organization, school | template rapor default |
| `report.show_rank` | bool | true | — | organization, school | tampilkan ranking di rapor |

### Registri — Absensi

| Key | Tipe | Default | Valid | Override oleh |
|---|---|---|---|---|
| `attendance.max_excused_days` | int | 6 | ≥0 | organization, school |
| `attendance.max_unexcused_days` | int | 6 | ≥0 | organization, school |
| `attendance.edit_window_hours` | int | 24 | 1–168 | organization, school |
| `attendance.reminder_threshold` | int | 10 | ≥0 | organization, school |
| `attendance.statuses` | jsonb | `[hadir,sakit,izin,alpa,terlambat]` | — | organization, school |
| `attendance.count_late_as_present` | bool | true | — | organization, school |
| `attendance.require_reason_statuses` | jsonb | `[izin,alpa]` | — | organization, school |
| `attendance.allow_attendance_correction_after_lock` | bool | false | — | organization, school |
| `attendance.holidays_source` | enum | school_calendar | — | organization, school |

### Registri — Jadwal

| Key | Tipe | Default | Valid |
|---|---|---|---|
| `schedule.first_hour` | time | `"07:00"` | HH:MM |
| `schedule.last_hour` | time | `"14:00"` | HH:MM |
| `schedule.school_days` | jsonb | `[1,2,3,4,5]` | 0–6 |
| `schedule.max_teacher_hours_per_week` | int | 24 | ≥0 |
| `schedule.max_student_hours_per_week` | int | 40 | ≥0 |
| `schedule.enforce_room_conflict` | bool | true | — |
| `schedule.allow_slot_overlap_hard` | bool | false | — |

### Registri — Kenaikan Kelas & Kelulusan

| Key | Tipe | Default | Valid |
|---|---|---|---|
| `promotion.require_passing_grade` | bool | true | — |
| `promotion.max_absent_per_semester` | int | 6 | ≥0 |
| `promotion.hold_if_unpaid` | bool | false | — |
| `promotion.auto_promote` | bool | false | — (default: manual) |
| `promotion.allow_overflow` | bool | true | — |
| `promotion.graduating_grade_levels` | jsonb | (dinamis per organization) | — |
| `graduation.auto_mark_graduated` | bool | true | — |

### Registri — Keuangan

| Key | Tipe | Default | Valid |
|---|---|---|---|
| `billing.prorate_new_students` | bool | true | — |
| `billing.prorate_min_days` | int | 1 | ≥1 |
| `billing.grace_days` | int | 10 | ≥0 |
| `billing.allow_partial_payment` | bool | true | — |
| `billing.allow_overpayment_credit` | bool | true | — |
| `billing.require_payment_proof` | bool | false | — |
| `billing.payment_methods` | jsonb | `[cash,transfer,va,gateway]` | — |
| `billing.invoice_prefix` | str | `"INV"` | — |
| `billing.rounding_mode` | enum | `half_up` | — |

### Registri — Data Master

| Key | Tipe | Default | Valid |
|---|---|---|---|
| `students.auto_nis` | bool | false | — |
| `students.nis_format` | str | `"manual"` | — |
| `students.nis_required` | bool | true | — |
| `students.nisn_required` | bool | false | — |
| `students.max_import_rows` | int | 10000 | ≤20000 |
| `students.photo_max_size_mb` | int | 5 | ≤25 |
| `guardians.require_primary` | bool | true | — |
| `classes.require_homeroom_teacher` | bool | true | — |

### Registri — Kurikulum & Pendidikan

| Key | Tipe | Default | Valid |
|---|---|---|---|
| `education.level` | enum | null | sd/smp/sma/smk |
| `education.curriculum` | string | null | — |
| `education.grading_scale` | jsonb | `{min:0,max:100,decimals:1}` | — |
| `education.promotion_policy` | enum | `semester` | — |
| `education.report_format` | enum | `kurikulum_merdeka` | — |

### Registri — Platform & Plan (ditetapkan admin platform)

| Key | Tipe | Default | Valid |
|---|---|---|---|
| `platform.trial_days` | int | 14 | 0–90 |
| `platform.trial_max_students` | int | 100 | ≥0 |
| `platform.downgrade_grace_days` | int | 7 | ≥0 |
| `platform.quota_warn_threshold_pct` | int | 90 | 50–99 |
| `platform.invoice_due_days` | int | 7 | ≥0 |
| `platform.suspend_after_days` | int | 30 | ≥0 |
| `platform.retention_after_terminate_days` | int | 90 | ≥0 |


### Registri — Storage & Upload

| Key | Tipe | Default | Valid |
|---|---|---|---|
| `storage.max_file_size_mb` | int | 25 | 1–100 |
| `storage.max_total_gb` | int | 10 | Diseimbangkan dengan kuota plan |
| `students.photo_max_size_mb` | int | 5 | 1–25 |
| `students.max_import_rows` | int | 10000 | 1–20000 |

### Registri — Retensi (configurable per organization)

| Key | Tipe | Default | Catatan |
|---|---|---|---|
| `retention.student_profile_years` | int | 5 | Setelah kelulusan |
| `retention.grades` | int | 0 | 0 = selamanya (arsip) — **tidak bisa diubah** |
| `retention.attendance_years` | int | 5 | |
| `retention.financial_years` | int | 10 | Kewajiban pembukuan |
| `retention.sessions_days` | int | 30 | |
| `retention.notifications_days` | int | 90 | |
| `retention.audit_log_years` | int | 2 | |
| `retention.access_log_years` | int | 1 | |
| `retention.integration_logs_days` | int | 30 | |
| `retention.sync_logs_days` | int | 90 | |
| `retention.product_events_months` | int | 24 | Platform-level |
| `retention.consent_records` | int | 0 | **0 = selamanya, tidak bisa diubah** |
| `retention.max_days` | int | 3650 | Batas atas — platform tidak mengizinkan lebih |

### Registri — Keamanan

| Key | Tipe | Default | Valid |
|---|---|---|---|
| `security.password_min_length` | int | 8 | 6–32 |
| `security.password_max_attempts` | int | 5 | 3–10 |
| `security.password_expiry_days` | int | 0 | 0 = tidak ada kedaluwarsa |
| `security.force_2fa_admin` | bool | false | — |
| `security.session_max_count` | int | 0 | 0 = tidak dibatasi |
| `security.invite_ttl_days` | int | 7 | 1–30 |
| `security.activation_code_ttl_days` | int | 7 | 1–30 |
| `security.activation_code_max_attempts` | int | 5 | 3–10 |

### Registri — Integrasi & Kanal

| Key | Tipe | Default | Valid |
|---|---|---|---|
| `integrations.default_channel` | enum | wa | wa / sms / print / email |
| `integrations.wa_enabled` | bool | true | — |
| `integrations.email_enabled` | bool | true | — |
| `integrations.sms_fallback_enabled` | bool | true | — |
| `integrations.email_from_name` | str | nama sekolah | — |

### Registri — Tampilan & Branding

| Key | Tipe | Default |
|---|---|---|
| `ui.brand.primary_color` | str | `#2563eb` |
| `ui.brand.secondary_color` | str | `#1e40af` |
| `ui.brand.login_welcome_message` | str | "Selamat datang di {school_name}" |
| `ui.report_header_logo` | file_id | — |
| `ui.report_footer_text` | str | — |
| `ui.locale` | str | `id-ID` |
| `ui.date_format` | str | `DD/MM/YYYY` |
| `ui.currency_symbol` | str | `Rp` |
| `ui.timezone` | str | `Asia/Jakarta` |

> Registry key yang `is_sensitive = true` tidak pernah ditampilkan di UI biasa
> (butuh permission khusus untuk melihat nilainya).

### Registri — Organization (yayasan)

> Semua key di sini **default YES** — tidak perlu diubah organization kecuali ada
> kebutuhan khusus. Ini keputusan produk: default-nya longgar, admin yayasan yang
> bisa mengetat.

| Key | Tipe | Default | Arti |
|---|---|---|---|
| `org.teacher_single_subject_across_levels` | bool | **true** | true = satu guru boleh mengajar mapel yang sama (mis. Matematika) di 2 jenjang berbeda dalam yayasan. false = dibatasi 1 jenjang per mapel per guru |
| `org.parent_single_account_all_schools` | bool | **true** | true = 1 akun orang tua mencakup anak(-nya) di **semua** sekolah yayasan. false = 1 akun per anak (link manual) |
| `org.parent_single_account_max_schools` | int | 999 | Batas jumlah sekolah yang boleh di-cover satu akun orang tua. Berlaku kalau key di atas = true |
| `org.branding_scope` | enum | **organization** | `organization` = branding yayasan untuk semua sekolah · `school` = tiap sekolah bisa punya branding sendiri · `both` = ada default org, sekolah boleh override sebagian |
| `org.school_limit_enabled` | bool | **true** | true = enforceable `plans.max_schools`. false = abaikan batas jumlah sekolah |
| `org.student_transfer_allowed` | bool | **true** | true = siswa boleh pindah antar sekolah dalam yayasan (via `transfers_between_schools`) |
| `org.teacher_multi_school` | bool | **true** | true = satu guru boleh mengajar di >1 sekolah |
| `org.parent_multi_school` | bool | **true** | true = satu orang tua boleh punya anak di >1 sekolah |
| `org.admin_multi_school` | bool | **false** | true = satu admin bisa manage >1 sekolah (default: tidak, karenaveguruan) |
| `org.billing_split_by_school` | bool | **false** | true = invoice platform dipecah per sekolah. false = 1 invoice untuk yayasan |
| `org.cross_school_consolidated_reports` | bool | **true** | true = org admin bisa lihat laporan gabungan semua sekolah |
| `org.default_academic_year_start_month` | int | 7 | Bulan mulai TA (default 7 = Juli, umum di Indonesia) |

---

## 17.4 Plan & Tier (Paket Langganan)

Paket **tidak** hardcode. Plan adalah baris di database, dibuat/diubah super admin.

### Tabel `plans` (lengkap)

```
plans:
  id                uuid PK
  code              text unique        (basic, standard, premium, enterprise)
  name              text              (dasar, standar, premium)
  description       text nullable
  price_monthly     int (rp)          nullable (enterprise = custom)
  price_yearly      int (rp)          nullable
  trial_days        int               default 14
  trial_max_students int              default 100
  max_schools       int default 1     -- BATASAN JUMLAH SEKOLAH per organization
  max_students      int nullable      (null = unlimited, POOLED lintas sekolah)
  max_storage_gb    int nullable
  max_admin_users   int nullable
  max_teacher_users int nullable
  retention_days_after_terminate int  default 90
  features          jsonb             -- { module_key: bool }
  settings          jsonb             -- config overrides (lihat §17.5)
  sort_order        int
  is_active         bool default true
  is_public         bool default true -- organization bisa lihat & pilih sendiri
  created_at / updated_at
```

### Modul yang Bisa Di-toggle per Plan

Setiap plan menentukan modul aktif. Ini menggantikan **tier paket hardcode** di `01` §1.6:

```
modules:
  attendance        (absensi)         — semua plan
  grades            (nilai & rapor)   — semua plan
  billing           (keuangan)        — semua plan
  assignments       (tugas & materi)  — standard+
  announcements     (pengumuman)      — semua plan
  ppdb              (PPDB online)     — standard+
  timetable         (jadwal)          — semua plan
  library           (perpustakaan)    — premium+
  hr                (presensi pegawai) — premium+
  cbt               (ujian online)    — enterprise
  custom_domain     (domain custom)   — premium+
  wa_broadcast      (WA blast)        — standard+
  offline_mode      (absensi offline) — semua plan
```

### Modul Organization (bukan school)

Beberapa fitur hanya meaningful di level yayasan. Plan menentukan apakah tersedia:

| Module key | Keterangan |
|---|---|
| `org_multi_school` | Aktifkan lebih dari 1 sekolah dalam 1 organization |
| `org_consolidated_reports` | Laporan gabungan lintas sekolah |
| `org_inter_school_transfer` | Transfer siswa antar sekolah |
| `org_brand_management` | Branding terpusat untuk semua sekolah |
| `org_school_quota_caps` | Soft cap kuota per sekolah |

Kalau `org_multi_school = false` → organization **hanya boleh punya 1 sekolah**
(jadi single-school). Sistem tetap sama, tidak ada branching di kode.

### Perilaku Modul yang Tidak Termasuk Plan

- Modul **dimatikan** (tidak bisa diakses) setelah grace period.
- Data **tidak** dihapus.
- Notifikasi ke owner sebelum downgrade/nonaktif.
- Tampilan readonly-only. Mapel yang tidak ada: guru yang teach mapel itu **tidak bisa input
  nilai** untuk mapel itu (tidak bisa dianggap "tidak ada nilainya" — harus tampil jelas sebagai nonaktif).

---

## 17.5 Plan Settings (Config Override per Plan)

Plan bisa override config global. Contoh Basic lebih ketat, Premium lebih longgar:

```json
// plans.settings untuk "basic"
{
  "assessment.default_passing_grade": 70,
  "attendance.max_excused_days": 3,
  "attendance.edit_window_hours": 12,
  "billing.grace_days": 5,
  "students.max_import_rows": 2000,
  "students.photo_max_size_mb": 2,
  "platform.downgrade_grace_days": 3
}

// plans.settings untuk "enterprise"
{
  "assessment.default_passing_grade": 75,
  "attendance.max_excused_days": 12,
  "attendance.edit_window_hours": 72,
  "billing.grace_days": 21,
  "students.max_import_rows": 20000,
  "students.photo_max_size_mb": 10,
  "platform.suspend_after_days": 60
}
```

Resolution: **class > subject > school > organization > plan > platform defaults**.
Plan **tidak bisa** meng-set
key yang tidak ada di registry.

---

## 17.6 Struktur Pendidikan Dinamis

Jenjang, tingkat, dan kurikulum **tidak** enum di kode.

### Tabel `education_level_templates` (global, seeded)

```
education_level_templates:
  code        text PK    (SD, SMP, SMA, SMK)
  name        text       (Sekolah Dasar, ...)
  sort_order  int
  has_promotion bool     (false untuk SD)
  min_grade, max_grade int  (tingkat 1-6, 7-9, 10-12, 10-12)
```

> Ini **template**, bukan tabel yang dipakai langsung. Setiap organization mendapat baris
> `education_levels` sendiri yang di-*derive* dari template saat organization dibuat —
> dan boleh ditambah/diubah oleh org admin.

### Tabel `education_levels` (per organization)

```
education_levels:
  id, organization_id
  code        text      (SD, SMP, SMA, SMK)   -- unik per org
  name        text
  sort_order  int
  min_grade, max_grade int
  has_promotion bool
  has_report_card bool
  is_active   bool
UNIQUE (organization_id, code)
```

**Yayasan dengan SMP + SMA** punya 2 baris di sini. Jenjang adalah **atribut yayasan**,
bukan sekolah. Sekolah mereference lewat `schools.education_level_code`.

### Tabel `grade_levels` (per organization, customizable)

```
grade_levels:
  id, organization_id
  code        text      (VII, VIII, X, XI, XII)
  name        text
  sort_order  int
  is_graduating bool    (untuk menentukan kelulusan)
```

### Tabel `majors` (per organization, untuk SMA/SMK)

```
majors:
  id, organization_id, code, name ("IPA","RPL","TKJ"), is_active, sort_order
```

### Tabel `class` (diubah)

- `grade_level` dari `text` (dari `04` §4.4) → **FK ke `grade_levels`** (org-scoped).
- `schools.education_level_code` → FK ke `education_levels`.

### Tabel `curricula`

```
curricula:
  code        text PK   (merdeka_2024, k13, k13_revisi, ...)
  name        text
  description text
  structure   jsonb     -- kurikulum per jenjang & tingkat
  is_active   bool
```

### Dampak ke Promosi & Kelulusan

Karena `is_graduating` dan urutan tingkat **dari database** (bukan hardcode):
- SMA: tingkat 10/11/12, 12 = graduating. Kelulusan saat naik dari 12.
- SMK: 10/11/12, 12 = graduating.
- SMP: 7/8/9, 9 = graduating.
- SD: 1–6, tidak ada kenaikan (tetap 1 tahun, naik kelas wajib).

Sekolah dengan jenjang tidak standar → yayasan bisa custom `education_levels` &
`grade_levels` sendiri, tanpa menyentuh kode.

---

## 17.7 Configurable per-Role (A9 Feature Flags, diperluas)

Plan lama A9 hanya on/off modul. Sekarang jadi **permission template per plan**:

```
role_permission_templates:
  plan_code, role, permission, effect
```

Contoh: di Basic, `billing.refund` tidak diizinkan untuk `finance` (hanya owner).
Di Enterprise, boleh. Config ini **per plan**, bukan per organization.

Ini menggantikan sebagian `08` §8.7 (permission locked) menjadi lebih fleksibel —
`student.delete`, `payment.refund`, `role.manage` tetap locked **tapi bisa** dibuka
per plan jika SUPER admin mau.

---

## 17.8 Configurable UI (Tampilan)

Sekolah harus bisa mengatur tampilan tanpa deploy:

### Branding (sudah ada di A5/L2, tapi diperluas)
| Configurable | Default |
|---|---|
| `ui.brand.primary_color` | `#2563eb` |
| `ui.brand.secondary_color` | `#1e40af` |
| `ui.brand.logo_url` | — |
| `ui.brand.favicon_url` | — |
| `ui.brand.login_welcome_message` | "Selamat datang di {school_name}" |
| `ui.brand.dashboard_greeting` | true |
| `ui.report_header_logo` | — |
| `ui.report_footer_text` | — |
| `ui.locale` | `id-ID` |
| `ui.date_format` | `DD/MM/YYYY` |
| `ui.currency_symbol` | `Rp` |
| `ui.timezone` | `Asia/Jakarta` |

### White-label Template Rapor
Template rapor (header, footer, format) **template-based**, bukan hardcode. Schools
bisa upload logo & atur kop surat. Lihat `07` §7.2 (rapor immutable).

---

## 17.9 Config Validation

### Saat menyimpan config (write-time)
- Key harus ada di registry.
- Tipe harus cocok (string/int/bool/jsonb/enum).
- Nilai harus dalam rentang valid (jika ada).
- `scope` key harus menyertakan level yang sedang di-set (org admin tidak bisa set
  key yang scope-nya cuma `school` di level organization).
- Config yang hanya boleh diubah owner (mis. `org.branding_scope`) → butuh
  `owner`, bukan `admin`.

### Saat membaca (read-time)
- Key tidak ada → pakai fallback, log warning **sekali** (bukan spam).
- Config tidak valid (mis. diubah manual di DB) → pakai fallback, log error.
- Config tidak bisa di-parse (JSON rusak) → pakai fallback, log error.

### Config "Half-Configured"
Untuk config yang interdependent (mis. `assessment.weight_default` harus total=100),
saat setup atau update, validasi **lintas-key**. Kalau tidak valid → **tolak** save,
tampilkan pesan jelas.

### Audit trail
Semua perubahan config → `audit_logs` dengan `action=config_update`,
`changes={key: {before, after}}`.

---

## 17.10 Config API (GraphQL)

```graphql
type Query {
  # config resolution
  config(key: String!, scope: ConfigScopeInput): ConfigValue!
  allConfig(scope: ConfigScopeInput): [ResolvedConfig!]!   # UI "Lihat Semua Pengaturan"
  configRegistry: [ConfigKeyDefinition!]!                 # metadata key (untuk UI builder)
  planSettings: PlanSettings!                              # effective config saat ini
}

type Mutation {
  setConfig(key: String!, value: JSON!, scope: ConfigScopeInput): ConfigPayload!
  resetConfig(key: String!, scope: ConfigScopeInput): ConfigPayload!
  bulkSetConfig(items: [ConfigInput!]!): BulkConfigPayload!  # atomik: semua atau tidak ada
}
```

`ConfigScopeInput`: `{ level: organization|school|class|subject|user, organization_id,
school_id, class_id, subject_id, class_subject_id }`.

UI dinamis: dari `configRegistry`, frontend bisa **generate form** untuk semua key.
Tiap key punya `input_type` (number/text/switch/select/multiselect/json),
`label`, `help`, `min`, `max`, `options` — jadi halaman Pengaturan **otomatis utuh**
saat key baru ditambah. UI menampilkan dua tab: **Pengaturan Yayasan** & **Pengaturan Sekolah**.
School admin hanya melihat tab sekolah; org admin melihat keduanya.

---

## 17.11 Config Change Impact (⚠️ Careful)

Beberapa config **berdampak pada data historis** — harus hati-hati:

| Config | Impact |
|---|---|
| `assessment.score_max` diubah | Grade lama > max_baru jadi **invalid**. Harus recalc & validasi. |
| `assessment.weight_default` diubah | Grade semester **lama** tidak berubah. Hanya semester **baru** yang pakai bobot baru. |
| `assessment.default_passing_grade` diubah | Rapor **lama** tidak berubah (immutable). Hanya rapor baru. |
| `attendance.max_excused_days` diubah | Rekap **historis** tidak dihitung ulang, tapi **validasi** bisa berubah. |
| `education.curriculum` diubah | Rapor format berubah (untuk yang belum dipublikasikan). Rapor yang sudah dipublikasikan tetap immutable. |
| `org.parent_single_account_all_schools` diubah | **Berpengaruh ke data**: akun ortu yang sekarang jadi multi-sekolah harus di-*split* atau ditolak._System menolak toggle kalau ada ortu dengan anak di >1 sekolah_, dengan pesan jelas. |
| `org.teacher_single_subject_across_levels` diubah | Hanya menolak penugasan **baru** yang melanggar. Penugasan lama dibiarkan (historis immutable). |
| `org.teacher_multi_school` diubah `true → false` | Menolak kalau ada guru yang sudah mengajar di >1 sekolah._Bisa dipaksa dengan konfirmasi, tapi alors harus ada resolusi akses. |

**Aturan:** config yang bisa memengaruhi data historis → **effective date** atau **tidak
mengubah data lama**. Prinsip: **historis immutable**.

Kalau config diubah → **effective untuk data baru**, data lama tetap seperti aslinya.
Ini juga pertimbangan legal (`11` §11.2 purpose limitation).

### Config yang butuh resolusi, bukan sekadar penolakan

Beberapa key `org.*` tidak bisa sekadar ditolak kalau diubah. mereka butuh **wizard resolusi**:

| Kenaikan yang bermasalah | Wizard |
|---|---|
| `org_multi_school` → false | Pilih sekolah mana yang **tetap** aktif; others di-archive (soft delete, data utuh) |
| `org.teacher_multi_school` → false | Untuk tiap guru multi-sekolah, pilih sekolah mana yang dipertahankan; hapus `user_roles` lain |
| `org.parent_single_account_all_schools` → false | Buat akun ortu terpisah per anak, atau biarkan multi-akun dengan link/login bersama |

---

## 17.12 Config Defaults

Semua default ada di **satu tempat**: tabel `config_registry.default_value` (§4.2 data model).
Tidak ada konstanta bisnis di file Python. Kalau butuh nilai default di luar DB (mis. unit test),
ia **di-seed** dari registry yang sama, bukan ditulis ulang.

Konvensi penting:
- Tambah aturan baru = tambah row di `config_registry` (+ migration seed), **bukan** tambah konstanta.
- Hapus aturan = deprecate key, jangan hapus (data lama masih mereferensikannya).

---

## 17.13 Keputusan Tertunda (⚠️)

| # | Item | Rekomendasi |
|---|---|---|
| CF-1 | Config di kode atau di DB? | **DB** (via seed), kode hanya fallback. Supaya tidak perlu deploy |
| CF-2 | Config change versioned? | **Ya** — critical untuk data historis |
| CF-3 | Siapa boleh edit config? | owner + admin (dengan permission `config.update`). Guru/siswa **tidak boleh** |
| CF-4 | Plan settings override boleh semua key? | Tidak — ada `overridable_by_plan` di registry. `platform.*` key **tidak boleh** di-override plan |
| CF-5 | Config form auto-generated UI | **Ya** — dari `configRegistry`. Menghemat banyak kerja |
| CF-6 | Config change yang berdampak ke data historis | **Effective date** (untuk `score_max`, bobot nilai). Default: historis tetap immutable |
| CF-7 | Region/timezone default | `Asia/Jakarta` (WIB). Bisa diubah per organization (WITA/WIT) |
| CF-8 | Config mana yang boleh di-set plan? | Semua kecuali `platform.*` dan `security.*` |

---

## 17.14 Test Config

| # | Skenario | Ekspektasi |
|---|---|---|
| CF-T1 | Default ada → tidak ada override → dapat default | ✓ |
| CF-T2 | Plan set → tidak ada override org/sekolah → dapat plan value | ✓ |
| CF-T3 | Organization set → dapat org value (override plan) | ✓ |
| CF-T3b | Sekolah set (dalam org yg juga set) → dapat school value (override org) | ✓ |
| CF-T4 | Class set → dapat class value (override sekolah) | ✓ |
| CF-T5 | Guru coba set KKM → PermissionDenied | ✓ (guru tidak bisa `config.update`) |
| CF-T6 | Plan set `platform.trial_days` → **ignored / ditolak** | ✓ (`overridable_by_plan = false`) |
| CF-T7 | Set `weight_default` total ≠ 100 → ValidationError | ✓ |
| CF-T8 | Set `score_max` < nilai grade yang ada → ValidationError dengan detail | ✓ |
| CF-T9 | Config key tidak dikenal → ValidationError | ✓ |
| CF-T10 | Config JSON rusak di DB → fallback default + log error | ✓ (tidak crash) |
| CF-T11 | `configRegistry` → generate form di UI | ✓ semua key ada |
| CF-T12 | `allConfig` → resolusi benar semua key | ✓ |
| CF-T13 | Ubah bobot nilai → grade **lama** tidak berubah | ✓ |
| CF-T14 | Config change tercatat di audit log | ✓ |
| CF-T15 | Plan downgrade → config yang di-override plan revert ke default | ✓ (dengan grace period) |
| CF-T16 | Config update massal (bulk) — semua atau tidak ada | ✓ (transactional) |
| CF-T17 | Migrasi config (ubah key name) | Handled via migration, backward-compat |
| CF-T18 | Org admin set key yang scope-nya cuma `school` | Ditolak + pesan jelas |
| CF-T19 | `org.branding_scope` diubah oleh `admin` (bukan owner) | Ditolak |
| CF-T20 | `org_multi_school` → false saat org punya 3 sekolah | **Wizard resolusi** muncul, bukan error buta |
| CF-T21 | `org.teacher_multi_school` → false saat ada guru 2 sekolah | Wizard resolusi, `user_roles` lain di-remove |
| CF-T22 | `org.parent_single_account_all_schools` → false, ada ortu 2 anak beda sekolah | Wizard resolusi (split atau shared login) |
| CF-T23 | Sekolah set `assessment.default_passing_grade` di org yang juga set | Yang dipakai = nilai sekolah |
| CF-T24 | `allConfig(level=school)` untuk school admin | Hanya key yang boleh dia ubah |
| CF-T25 | Organization punya 2 jenjang (SMP+SMA), school A=SMP school B=SMA | `grade_levels` tidak bentrok kodenya |