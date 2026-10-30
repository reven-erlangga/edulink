# 08 · RBAC Matrix & Data Scope

`02-features.md` B2/B3 menyebut RBAC + custom permission, tapi **mapping konkret
role → permission tidak pernah ditulis**. Tanpa dokumen ini, resolver tidak bisa
dibangun dan tidak ada yang bisa diuji.

> ## ⚠️ Revisi 2026-10 — role jadi 2 dimensi
>
> Model lama: satu role per user. **Tidak berlaku lagi.**
>
> **Rename 2026-10-30:** semua role jadi **satu kata bahasa Inggris**
> (`yayasan_*`/`school_*` dihapus): `yayasan_owner→owner`, `yayasan_admin→admin`,
> `yayasan_finance→treasurer`, `school_admin→admin`, `school_head→principal`,
> `school_it→it`. Level ditentukan oleh `user_roles.school_id` (NULL vs NOT NULL),
> jadi string role sama (`admin`, `finance`) beda kewenangan sesuai level-nya.
>
> Sekarang ada dua level otorisasi (`01` §1.4, `04` §4.3):
>
> | Level | Role | `user_roles.school_id` |
> |---|---|---|
> | **Organization** (yayasan) | `owner`, `admin`, `treasurer` | `NULL` →Power semua sekolah |
> | **School** | `admin`, `principal`, `it`, `teacher`, `student`, `parent`, `finance`, `librarian`, `staff` | NOT NULL → hanya sekolah itu |
>
> Konsekuensi: satu orang bisa `admin` di SMP **dan** `teacher` di SMA
> yayasan yang sama. Permission efektif = union dari semua role-nya, **dibatasi**
> `accessible_schools` per role.

---

## 8.1 Dua Dimensi Otorisasi

Otorisasi di EduLink punya **dua sumbu yang terpisah**, dan sering dicampur jadi satu — itu
sumber bug kebocoran data yang paling umum.

| Sumbu | Pertanyaan | Diimplementasikan di |
|---|---|---|
| **Action** — permission string | "Boleh *melakukan* apa?" | `@permission("…")` di resolver, `default_role_permissions` |
| **Scope** — daftar sekolah | "Sekolah *mana* yang boleh diakses?" | `accessible_school_ids()` → `SET LOCAL app.accessible_schools` → RLS |

Contoh: guru punya action `grade.read` dan scope `own_subject` di sekolah A → dia boleh
melihat nilai kelas yang dia ajar **di sekolah A saja**. Guru yang juga mengajar di
sekolah B punya scope = A ∪ B.

> Di model 2-level, scope punya **dua lapis**: school-level (`accessible_school_ids`)
dan row-level (`own_subject` / `own_children`). Keduanya wajib — RLS hanya obligatorio
untuk yang pertama.

> **Aturan penting:** `deny by action`, `allow by scope`. Resolver tidak boleh mempercayai
> argumen `classId`/`studentId`/`schoolId` dari client sebagai pengatur scope — scope
> selalu diturunkan dari `context.user_roles`.

---

## 8.2 Format Permission String

```
{resource}.{action}[.{qualifier}]
```

- `resource`: `org, school, user, role, student, teacher, class, subject, enrollment, timetable,
  attendance, assessment, grade, report_card, assignment, material, bill, payment,
  credit, announcement, notification, admission, library, staff_attendance, audit, file, setting`
- `action`: `read, create, update, delete, publish, verify, void, export, override, manage`
- `qualifier` (opsional): `own`, `any`, `self`

Contoh: `grade.write`, `attendance.override`, `student.delete.own`.

Deklarasi di kode (`backend/app/core/permissions.py`) sebagai enum supaya typo ketahuan
saat compile, bukan saat runtime.

---

## 8.3 Role Bawaan (Default Roles)

### Level Organization (yayasan) — `user_roles.school_id = NULL`

| Role | Deskripsi | Jumlah |
|---|---|---|
| `owner` | Pemilik yayasan. Keputusan akhir lintas sekolah | **Tepat 1** per organization |
| `admin` | Admin operasional yayasan. Data master lintas sekolah, bulk operations | ≥ 1 |
| `treasurer` | Keuangan yayasan: rekonsiliasi, konsolidasi lintas sekolah. Akademik read-only | 0+ |

### Level School — `user_roles.school_id NOT NULL`

| Role | Deskripsi | Jumlah |
|---|---|---|
| `admin` | Admin operasional **satu** sekolah | ≥ 1 per sekolah |
| `principal` | Kepala sekolah | 0–1 per sekolah |
| `it` | **Admin terdelegasi** — kelola akun & role kepegawaian sekolahnya (dari `21` §21.3) | 0+ |
| `teacher` | Guru — dibatasi ke kelas yang diajar | ≥ 1 per sekolah |
| `student` | Siswa | ≥ 1 |
| `parent` | Orang tua/wali | 0+ |
| `finance` | Tata usaha / bendahara sekolah | 0+ |
| `librarian` | Pustakawan | 0+ |
| `staff` | Staf non-pengajar | 0+ |

### Aturan integritas

- `owner` **harus ada tepat 1**. Tidak boleh 0, tidak boleh 2.
  Saat org dibuat, owner pertama otomatis dibuat.
- User boleh punya **beberapa** `user_roles` selama tidak ada duplikat
  `(user_id, school_id)` untuk school-level role.
- Role organization-level (`owner`/`admin`/`treasurer`) **wajib** `school_id = NULL`.
- Role school-level **wajib** `school_id NOT NULL`.
  Divalidasi di service **dan** CHECK constraint di DB.
- Menghapus `owner` harus dilakukan lewat **transfer ownership**, bukan delete.
- Permission role **boleh** di-override per organization (`role_permissions`, P1),
  **kecuali** role yang dikunci di §8.7.

### Delegasi pengelolaan RBAC ke sekolah (`it`) — dari `21` §21.3

Pengelolaan akun & role **per sekolah** didelegasikan ke `it` dengan
6 invariant (D1 scope, D2 allowlist, D3 no-self, D4 containment, D5 last-admin,
D6 audit+notif) dan test TD1–TD14. `it` menerima delegasi dari
`owner/admin` — `admin` **tidak** mendelegasikan. Role yang
bisa ditugaskan `it` dikontrol config `school.it_assignable_roles`
(default `teacher,staff,librarian,finance`).

> Tambah role kustom **ditunda ke v2**. Untuk P0, 11 role bawaan sudah cukup.
> Prioritaskan isolation correctness dulu.

## 8.4 Data Scope per Role

> Scope dihitung **per role**, lalu di-**union** untuk user dengan banyak role.
> Contoh: guru SMP + guru SMA → scope = sekolah SMP ∪ sekolah SMA.

### Level Organization (yayasan)

| Role | Scope siswa | Scope kelas | Scope nilai | Scope tagihan | Scope absensi |
|---|---|---|---|---|---|
| `owner` | all sekolah | all sekolah | all sekolah | all sekolah | all sekolah |
| `admin` | all sekolah | all sekolah | all sekolah | all sekolah | all sekolah |
| `treasurer` | all sekolah (read) | read rekap | read rekap | **all sekolah** | read rekap |

### Level School (satu sekolah)

| Role | Scope siswa | Scope kelas | Scope nilai | Scope tagihan | Scope absensi |
|---|---|---|---|---|---|
| `admin` | all (sekolah ini) | all | all | all | all |
| `principal` | all | all | all | read | all |
| `teacher` | kelas yang diajar (+ dia wali) | own | own | read rekap kelas diajar | own |
| `student` | self | kelas aktif | self | self | self |
| `parent` | anak/anak (**bisa beda sekolah**) | kelas anak | anak | anak | anak |
| `finance` | all (read) | all (read) | read rekap | **all** | read rekap |
| `librarian` | read all | read all | read | read semua | read semua |
| `staff` | read all | read all | read | read semua | read semua |

### Configurable (via `17` §17.3)

| Key | Default | Kalau `false` |
|---|---|---|
| `org.teacher_multi_school` | true | Guru dipaksa 1 sekolah (hanya 1 `user_roles` row) |
| `org.parent_multi_school` | true | Ortu dipaksa 1 anak |
| `org.admin_multi_school` | false | Admin sekolah selalu 1 sekolah |
| `org.teacher_single_subject_across_levels` | true | 1 guru tidak boleh ajar mapel sama di 2 jenjang |
| `org.cross_school_consolidated_reports` | true | Org admin tidak bisa lihat laporan gabungan |

### Implikasi yang wajib diuji

- Guru A (SMP) **tidak bisa** membuka `student(id)` siswa kelas SMP lain yang tidak diajar.
- Guru A (SMP) **tidak bisa** membuka `student(id)` siswa **SMA** — sekolah lain,
  walaupun satu yayasan.
- `admin` SMP **tidak bisa** melihat data SMA sama sekali — meski satu yayasan.
- Orang tua dengan 2 anak (SMP + SMA) melihat rekap **gabungan** lintas sekolah.
- `parent` **tidak bisa** melihat sibling (saudara sekelas) walau satu NFS-nya sama.
- `treasurer` boleh rekonsiliasi semua sekolah, tapi **tidak** bisa ubah nilai.
- `finance`/`staff`/`librarian` **read-only** di modul akademik — tidak bisa ubah nilai.

### Resolution: dari role ke `accessible_schools`

```python
# api/app/services/scope.py

async def accessible_school_ids(ctx: Context) -> set[UUID]:
    """Semua sekolah yang boleh diakses user ini, di-union dari semua role-nya."""
    ids: set[UUID] = set()

    for role in ctx.user_roles:
        # Level organization → semua sekolah dalam yayasan
        if role.school_id is None:
            if role.role in ORG_LEVEL_ROLES:
                ids |= await all_school_ids(ctx.organization.id)

        # Level school → hanya sekolah itu
        else:
            if role.role in SCHOOL_LEVEL_ROLES:
                ids.add(role.school_id)

    # Guru/siswa/ortu punya scope narrower dari role-nya (own_subject / own_children)
    ids &= await narrow_scope(ctx, ctx.user_roles)
    return ids

# Dipanggil SEKALI per request, hasilnya dipakai untuk SET LOCAL di RLS
SET LOCAL app.accessible_schools = '{uuid1,uuid2,...}';
```

**Wajib:** `accessible_school_ids` dipanggil **di awal request**, sebelum resolver
mana pun. Resolver **tidak pernah** melakukan query scope sendiri — dia hanya
memakai `ctx.accessible_schools`.

### Platform (Portal)

Super admin & support **tidak punya** baris `user_roles`. Akses lintas organization
mendapat `accessible_schools` berisi **semua** sekolah, dan memakai role database
terpisah yang bypass RLS (`03` §3.4). Semua aksinya tercatat di `platform_audit_logs`.

---

## 8.5 Matrix Permission (P0)

> **⚠️ Kolom di bawah = permission saja. Scope ditentukan terpisah di §8.4.**
> Jadi `✓` untuk `admin` berarti "boleh", untuk **semua sekolah dalam yayasan**.
> `O` = own-scope (lihat §8.4).

Legenda: **✓** boleh · **R** read-only · **—** tidak boleh · **O** own-scope saja

### Organization-level role

| Permission | owner | admin | treasurer |
|---|---|---|---|
| `org.read` / `org.update` | ✓ | R | — |
| `org.branding.update` | ✓ | ✓ | — |
| `org.config.update` | ✓ | ✓ | — |
| `org.billing.read` | ✓ | ✓ | ✓ |
| `org.billing.update` | ✓ | — | — |
| `org.school.create` / `school.update` | ✓ | ✓ | — |
| `org.school.delete` | ✓ | — | — |
| `org.quota.set` (soft cap per sekolah) | ✓ | ✓ | — |
| `org.role.assign` (user_roles) | ✓ | ✓ | — |
| `org.transfer.approve` (transfer antar sekolah) | ✓ | ✓ | — |
| `org.export.all_schools` | ✓ | ✓ | — |
| `school.read` (list & detail sekolah) | ✓ | ✓ | R |
| `school.config.update` | ✓ | ✓ | — |
| `student.read` | ✓ | ✓ | R |
| `user.read` | ✓ | ✓ | R |
| `report.consolidated` | ✓ | ✓ | ✓ |
| `audit.read` | ✓ | ✓ | R |
| `*` di modul akademik | ✓ (CRUD) | ✓ (CRUD) | **R saja** |

### School-level role

| Permission | admin | principal | it | teacher | student | parent | finance | librarian | staff |
|---|---|---|---|---|---|---|---|---|---|
| `setting.read` | ✓ | ✓ | — | R | — | — | R | R | R |
| `setting.update` | ✓ | ✓ | — | — | — | — | — | — | — |
| `user.read` | ✓ | ✓ | ✓ | O | — | O | R | R | R |
| `user.create` | ✓ | ✓ | ✓ | — | — | — | — | — | — |
| `user.update` | ✓ | ✓ | ✓ (deactivate saja) | — | self | self | — | — | — |
| `user.delete` | ✓ | — | — | — | — | — | — | — | — |
| `user.reset_password` | ✓ | — | ✓ | — | self | — | — | — | — |
| `role.read` | ✓ | ✓ | ✓ | — | — | — | — | — | — |
| `role.assign` / `role.unassign` | — | — | ✓ (allowlist) | — | — | — | — | — | — |
| `student.read` | ✓ | ✓ | R | O | self | O | R | R | R |
| `student.create` | ✓ | ✓ | — | — | — | — | — | — |
| `student.update` | ✓ | ✓ | — | — | — | — | — | — |
| `student.delete` | ✓ | — | — | — | — | — | — | — |
| `teacher.read` | ✓ | ✓ | ✓ | R | — | R | R | R |
| `teacher.manage` | ✓ | ✓ | self | — | — | — | — | — |
| `class.read` | ✓ | ✓ | O | O | O | R | R | R |
| `class.manage` | ✓ | ✓ | — | — | — | — | — | — |
| `subject.read` | ✓ | ✓ | ✓ | R | — | R | R | R |
| `subject.manage` | ✓ | ✓ | — | — | — | — | — | — |
| `enrollment.manage` | ✓ | ✓ | — | — | — | — | — | — |
| `promotion.run` | ✓ | ✓ | — | — | — | — | — | — |
| `transfer.request` | ✓ | ✓ | — | — | — | — | — | — |
| `export.this_school` | ✓ | ✓ | O | self | O | ✓ | — | R |

## 8.6 Platform (Super Admin) Permission

Berbeda namespace — hanya bisa dipanggil dari endpoint `/admin/graphql`:

| Permission | superadmin | support |
|---|---|---|
| `platform.organization.create` | ✓ | — |
| `platform.organization.update` | ✓ | ✓ |
| `platform.organization.suspend` | ✓ | — |
| `platform.organization.delete` | ✓ | — |
| `platform.school.create` | ✓ | ✓ |
| `platform.school.update` | ✓ | ✓ |
| `platform.plan.manage` | ✓ | — |
| `platform.billing.manage` | ✓ | R |
| `platform.impersonate` | ✓ | ✓ |
| `platform.audit.read` | ✓ | ✓ |
| `platform.stats.read` | ✓ | ✓ |
| `platform.monitoring.read` (health, error rate, feature usage) | ✓ | ✓ |
| `platform.flag.manage` | ✓ | — |

`support` **tidak boleh**: menghapus organization/sekolah, mengubah paket, billing write,
impersonate ke akun financial, melihat isi private message siswa/ortu.

> **Portal adalah aplikasi observability**, bukan cuma CRUD (lihat `02` A4, `15`).
> `platform.monitoring.read` adalah permission yang paling sering dipakai — dan paling
> sering menjadi alasan tim Anda membuka Portal setiap pagi.

---

## 8.7 Permission yang Tidak Bisa Dioverride Organization

- `student.delete` — hanya `owner` (`admin` sengaja dikecualikan;
  penghapusan data siswa adalah keputusan tingkat yayasan).
- `org.role.assign` untuk role `owner` — hanya `owner`, dan tidak bisa
  mengubah permission itu sendiri (anti-eskalasi).
- `org.school.delete` — hanya `owner`.
- `payment.refund` — hanya `owner`.
- Permission `platform.*` — tidak pernah bisa diberikan ke user organization.
- **`role.assign`/`role.unassign` untuk `it`** — hanya `owner`/`admin`
  yang boleh mengangkat/melepas `it` sendiri; dan `it` tidak pernah bisa
  assign role org-level maupun role di luar `school.it_assignable_roles` (21 D1/D2).
- **Self-modification `user_roles`** oleh `it` — invariant paling ini tak bisa
  dibuka oleh konfigurasi mana pun (21 D3).

Sisanya boleh di-override via `role_permissions` (P1) atau per plan via
`role_permission_templates` (`17` §17.7).

---

## 8.8 Guard Sisi Server

```python
# api/app/services/guards.py

DEFAULT_ROLE_PERMISSIONS: dict[Role, set[str]] = { ... }   # dari tabel §8.5

def permissions_for(ctx: Context) -> set[str]:
    if ctx.is_platform_staff:
        return set(PLATFORM_PERMISSIONS)

    # Union dari SEMUA role user, lalu filter lock di §8.7
    perms: set[str] = set()
    for role in ctx.user_roles:
        perms |= DEFAULT_ROLE_PERMISSIONS.get(role.role, set())

    # tenant-overrides per organization, cache Redis per (organization_id, role)
    perms |= organization_overrides(ctx)

    return perms - LOCKED_PERMISSIONS


async def accessible_school_ids(ctx: Context) -> set[UUID]:
    # §8.4 — dipanggil SEKALI per request, hasilnya di-SET LOCAL untuk RLS
    ...
```

### Rule implementasi (WAJIB)

1. **`@permission()` jalan sebelum `@dataloaded`.** Resolver wajib guard di entry.
2. **`accessible_school_ids` dipanggil di awal request**, sebelum resolver mana pun.
   Resolver **tidak** pernah melakukan query scope sendiri.
3. **Scope check terpisah dari action check**, dan wajib jalan juga di resolver yang ambil
   data lewat `id` langsung (`student(id)`) — ini celah kebocoran yang paling sering terlewat.
4. **IDOR test wajib ada di CI**: untuk setiap resolver `xxx(id)`, ada test bahwa user
   **organization lain** dan user **sekolah lain dalam organization yang sama**
   **tidak bisa** membaca. Target: 100% coverage untuk resolver `by-id` P0.
5. Scope `own_subject` guru di-cache per hari, tapi **invalidated** saat `class_subjects` berubah.
6. **RLS adalah lapis ketiga, bukan satu-satunya.** Kalau RLS mati, guard masih holds.
   Kalau guard punya bug, RLS masih holds. Dua-duanya wajib.

---

## 8.9 Test Matrix Wajib

> **Setiap baris isolation wajib 100% lulus sebelum beta** (`06` Fase 7).
> Dipisah jadi 3 kategori: cross-org, cross-school, same-school.

### Cross-organization (sangat kritis)

| # | Skenario | Ekspektasi |
|---|---|---|
| **T1** | User org A akses `student(id)` milik org B (UUID acak) | `PermissionDenied` / not found |
| **T2** | Guru org A akses kelas org B via `classId` argumen | `PermissionDenied` |
| **T3** | Custom permission org A meng-*grant* `platform.organization.create` ke guru | diabaikan, tetap `PermissionDenied` |
| **T4** | User org A kirim header `X-Organization: <org B>` | diabaikan (org dari subdomain/JWT) |
| **T5** | Support platform impersonate → akses `/admin/graphql` | ✓ boleh, tercatat audit |
| **T6** | Impersonate platform → akses `/graphql` dengan token hasil impersonate | `PermissionDenied` |

### Cross-school dalam satu organization (KRITIS — ini yang baru)

| # | Skenario | Ekspektasi |
|---|---|---|
| **T7** | `admin` SMP A akses `student(id)` siswa SMA B (**yayasan sama**) | `PermissionDenied` |
| **T8** | Guru SMP A akses data kelas SMA B (**yayasan sama**) | `PermissionDenied` |
| **T9** | `admin` A akses `bills()` sekolah B | `PermissionDenied` |
| **T10** | `admin` A akses rekap absensi sekolah B | `PermissionDenied` |
| **T11** | `treasurer` akses `grade.write` | `PermissionDenied` (read-only) |
| **T12** | Guru SMP A input nilai kelas SMA B (dia ajar di sana) | **✓ BOLEH** — scope union benar |
| **T13** | Guru SMP A + SMA B → dashboard menampilkan kelas dari keduanya | 2 sekolah |
| **T14** | Ortu dengan anak SMP + SMA → dashboard gabungan | 2 anak, 2 sekolah |

### Same-school (regresi dari model lama)

| # | Skenario | Ekspektasi |
|---|---|---|
| **T15** | Guru A akses `student(id)` siswa kelas yang tidak diajar (sekolah sama) | `PermissionDenied` |
| **T16** | Ortu A akses anak orang tua lain | `PermissionDenied` |
| **T17** | Siswa akses tagihan siswa lain via `studentId` argumen | `PermissionDenied` |
| **T18** | `finance` sekolah coba `grade.write` | `PermissionDenied` |
| **T19** | `admin` (bukan owner) coba `student.delete` | `PermissionDenied` |
| **T20** | Guru A & Guru B input nilai assessment yang sama | tidak error, last-write + audit |
| **T21** | `owner` set `user_roles` guru jadi `admin` | **✓ BOLEH** (org-level) |
| **T22** | `admin` coba set `user_roles` di luar sekolahnya | `PermissionDenied` |

**Blocker untuk beta:** T1–T4, T7–T10 (semua isolation), plus T12–T14 sebagai
**positive test** yang memastikan union scope benar-benar bekerja.

> T7–T10 adalah test yang **tidak ada di plan lama** dan paling mudah bocor —
> karena orangenya "satu yayasan", jadi `./internal` JWT sama saja.
> Badge "yayasan sama" tidak boleh mengubah apa pun.

