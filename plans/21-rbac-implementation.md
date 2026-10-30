# 21 · Implementation Plan — RBAC Bertingkat & Delegasi Admin ke Sekolah

Dokumen ini **mengeksekusi** `08` (matrix) ke dalam fase kerja. `08` menjawab
"siapa boleh apa"; dokumen ini menjawab "dibangun bagaimana, urutan apa, diuji so".

> **Konteks keputusan 2026-10.** Sistem ini SaaS dengan **3 tingkat aktor**:
>
> 1. **Platform** — kita, pengelola SaaS (superadmin + support, dari Portal).
> 2. **Organization** (yayasan) — `owner`, `admin`, `treasurer`.
> 3. **School** — `admin`, `principal`, **`it` (BARU)**, `teacher`,
>    `student`, `parent`, `finance`, `librarian`, `staff`.
>
> **Pengelolaan RBAC per sekolah didelegasikan ke role `it`** — bukan ke
> `admin`. Ini menerapkan pola *delegated administration* yang dipakai
> produk B2B SaaS matang: admin diberi wewenang **terbatas**, dengan allowlist,
> larangan self-escalation, dan audit penuh.

---

## 21.1 Prinsip dari Riset Industri (2025–2026)

Sumber: WorkOS *Multi-tenant RBAC*, Clerk *RBAC for B2B SaaS*, AWS Prescriptive
Guidance *Multi-tenant SaaS authorization*, Dev Observatory *Delegated tenant admin
boundaries*, Nevis *Delegated Administration*, plus studi 5+ produk School-ERP
(Nucleus, SchoolDeck, Edsby, Multi School ERP, Schoolyi). Temuan yang membentuk
perancangan di bawah:

| # | Prinsip | Konsekuensi di EduLink |
|---|---|---|
| R1 | **Role tidak punya makna tanpa tenant** — admin di sekolah A berarti apa-apa di sekolah B | Sudah benar: `user_roles(user_id, organization_id, school_id, role)` — evaluasi selalu per `(org, school)` |
| R2 | **Kekuasaan platform = control plane terpisah**, bukan role yang bocor ke tenant | Sudah benar: `platform_users` + role DB terpisah yang bypass RLS (`03` §3.4) |
| R3 | **Administrasi adalah capability yang di-scope**, bukan efek samping dari tabel-CRUD | `it` punya `role.assign` **hanya** dalam allowlist + scope sekolahnya (§21.3) |
| R4 | **Anti self-escalation menilai efek akhir**, bukan satu tombol | Larangan self-grant diuji juga lewat rute tidak langsung: buat akun kedua → jadikan admin, dsb (§21.6 TD6) |
| R5 | **Role explosion** — 500 tenant × 10 role kustom = tidak terkelola | Custom role **ditunda ke v2**; override `role_permissions` per-org itu P1 dengan cap jumlah |
| R6 | **Permission harus enumerable** — bisa menjawab "siapa punya X?" tanpa full scan | Enum permission di kode + seed `default_role_permissions`; satu sumber: `08` §8.5 |
| R7 | **Revocation path ditentukan sebelum rilis**, bukan setelah insiden | Role tidak pernah ditoken; perubahan role berlaku request berikutnya + revoke session user (TD11) |
| R8 | **Audit sukses & ditolak, dengan before→after** | `audit_logs` di service layer: `role.assign`/`role.unassign` mencatat versi lama & baru |
| R9 | **Export adalah eksfiltrasi data terbesar** | `export.this_school` default hanya `admin`, `principal`, `finance` (`08` §8.5) |
| R10 | **Default role jangan longgar** — Multi School ERP: role teacher membawa 70 permission, "baca dulu sebelum dibagikan" | Role bawaan kita sudah sempit (`08` §8.5); prinsip sama dipakai setiap menambah role baru (`it`) |
| R11 | **Scope dua lapis: row-level & field-level** | P0: row-level (`own_class`, `own_children`). Field-level (sembunyikan kolom medis/fee per role) **P2** |
| R12 | **Test jalur positif dan negatif** — bukan cuma "iya, boleh" | Extend `08` §8.9 dengan test delegasi TD1–TD14 (§21.6) |

Yang **belum** ada di `08` dan dirancang di dokumen ini: role `it`,
allowlist delegasi, kolom audit `granted_by`/`revoked_*`, proteksi
last-admin-lockout, dan step-up untuk aksi berdampak besar.

---

## 21.2 Tiga Tingkat Aktor — Peta Wewenang

```
┌─ TIER 1 · PLATFORM (Portal, port 4322) ─ tim internal EduLink ─────────────┐
│ superadmin   support                                                        │
│ • lifecycle org/school, plan, suspend   • monitoring & triage               │
│ • impersonate (step-up, time-boxed)     • TIDAK punya row di user_roles     │
└──────────────────────────────────┬─────────────────────────────────────────┘
                                   ▼ onboarding org (Wizard A, `10` §10.2)
┌─ TIER 2 · ORGANIZATION / yayasan (client, role org-level) ─────────────────┐
│ owner (tepat 1)   admin   treasurer                   │
│ • satu-satunya yang memegang `org.role.assign` untuk role org-level         │
│ • membuat sekolah, menunjuk admin & it per sekolah            │
└──────────────────────────────────┬─────────────────────────────────────────┘
                                   ▼ penunjukan admin/IT per sekolah
┌─ TIER 3 · SCHOOL (client, role school-level) ─ boundary data per sekolah ──┐
│ admin  principal  it  teacher  student  parent              │
│ finance  librarian  staff                                                   │
│ it = ADMIN TERDELEGASI: mengelola akun & role SEKOLAHNYA SENDIRI     │
└─────────────────────────────────────────────────────────────────────────────┘
```

Rantai delegasi selalu **menyempit, tidak pernah melebar** (*strict containment*):
Tier 1 memberi ruang ke Tier 2 (yayasan), Tier 2 menitipkan slot IT ke Tier 3
per sekolah. `it` menerima delegasi dari `owner/admin` — bukan
dari `admin` (§21.3 D2).

---

## 21.3 Role `it` — Admin Terdelegasi Sekolah

### Definisi

`it` = petugas TIK/operator sekolah yang mewakili owner & admin (org-level) untuk
identity & access management **satu sekolah itu sendiri**: membuat akun
guru/staff, me-reset password, menonaktifkan akun yang keluar, dan menugaskan
role operasional kepegawaian.

### Permission (tambahan ke `08` §8.5)

| Permission | it |
|---|---|
| `user.read` | ✓ (sekolah ini saja) |
| `user.create` (akun teacher/staff/librarian/finance) | ✓ |
| `user.update` (hanya `is_active=false` + data profil non-sensitif) | ✓ |
| `user.reset_password` | ✓ (dipaksa re-aktivasi + notifikasi + audit) |
| `role.read` | ✓ |
| `role.assign` / `role.unassign` | ✓ **dalam allowlist** |
| `student.read` | R (mencari akun terkait; tanpa data biaya/medis) |
| `export.this_school`, `grade.*`, `bill.*`, `org.*` | **—** |

### Delegation Matrix — 6 invariant WAJIB di service layer

```
D1  SCOPE        role.assign hanya untuk user_roles.school_id = sekolah IT itu.
                 Role org-level (`owner`/`admin`/`treasurer`) selalu ditolak, tak bisa
                 dibuka lewat override mana pun.
D2  ALLOWLIST    Role yang bisa ditugaskan = config school.it_assignable_roles.
                 Default: teacher, staff, librarian, finance
                 (admin/principal TIDAK di default — org bisa memperluas
                 via config jika operasionalnya menuntut).
D3  NO-SELF      it tidak boleh mengubah user_roles milik dirinya
                 sendiri (assign/unassign apa pun). Mengangkat user jadi
                 it adalah kewenangan org (owner/admin saja,
                 via org.role.assign).
D4  CONTAINMENT  Role yang diberikan tidak lebih luas dari izin IT sendiri:
                 role kandidat dengan permission yang tak IT punya (mis.
                 admin/principal) ditolak kecuali ada di allowlist
                 AND org memperluasnya.
D5  LAST-ADMIN   Proteksi lockout: akun pemegang admin boleh
                 dinonaktifkan/de-role-kan oleh it hanya jika masih ada
                 ≥1 admin aktif lain di sekolah itu.
D6  AUDIT+NOTIF  Setiap assign/unassign menuliskan granted_by/granted_at (atau
                 revoked_by/revoked_at) + audit_logs; perubahan role
                 admin/principal men-notifikasi principal dan
                 admin (`14` §14.7).
```

> Baca D3 dua kali: **org yang mengangkat it; it hanya mengangkat
> kepegawaian.** IT tidak pernah punya jalur menjadi admin apa pun — termasuk
> jalur tidak langsung (TD6: buat akun kedua lalu angkat akun itu).

### Password reset — helpdesk dengan pagar

Reset password membuka akses akun, jadi:

- Ditulis ke audit + semua session lain user itu di-revoke.
- `it` **tidak bisa** reset password akun org (`owner`/`admin`/`treasurer`) — D1 menutup;
  `admin`/`principal` ikut allowlist org yang menentukan (default: **boleh**,
  karena helpdesk harian paling sering di sini — sesuaikan via org config).
- Password baru dikirim sebagai kode re-aktivasi sekali pakai, bukan password
  tetap yang dibacakan telepon (`10` §10.3).

### Config baru (daftarkan ke `17` §17.3 registry, lapis school)

| Key | Default | Arti | Override |
|---|---|---|---|
| `school.it_assignable_roles` | `teacher,staff,librarian,finance` | Role yang boleh ditugaskan it di sekolahnya | per org |
| `school.it_can_manage_admins` | `false` | Jika `true`: it boleh assign `admin` (tetap tunduk D4 & D6) | per org |
| `school.rbac_audit_retention_days` | `90` | Retensi log perubahan akses | per plan |

> Default `it_can_manage_admins=false` sesuai R10: kalau IT salah tangan,
> yang tergantikan paling guru/staff — bukan admin aplikasi.

---

## 21.4 Urutan Implementasi — 5 Fase (menempel fase `06`)

Setiap fase punya Definition of Done (DoD). RBAC di-deploy **sejak Fase 0**
(test matrix hijau sejak commit pertama), bukan ditumpuk di akhir.

### P-R0 · Permission Enum & Test Matrix (Fase 0 `06`, ± 1 hari)

- [ ] `backend/app/core/permissions.py`: enum semua permission `08` §8.5 +
      **it** + `role.read`/`role.assign`/`role.unassign` +
      `user.reset_password`
- [ ] Seed `default_role_permissions` (tabel DB, bukan dict di kode) — sumber:
      `08` §8.5 + §21.3
- [ ] Suite IDOR T1–T22 (`08` §8.9) jalan di CI sejak awal
- [ ] `audit_logs` writer service: actor, before→after, mencatat aksi **ditolak** juga

**DoD:** pytest hijau untuk matrix P0; tabel `default_role_permissions` adalah
satu-satunya sumber yang dibaca guard (matrix `08` hanya dokumen).

### P-R1 · Guard Engine & Delegation Invariants (Fase 1 `06`, ± 2–3 hari)

- [ ] Context builder: `user_roles` di-load per request (JWT hanya `organization_id`)
- [ ] `effective_permissions(ctx)` = union semua role + org-overrides − LOCKED
      (`08` §8.8), cache Redis per `(org, role)`
- [ ] `accessible_school_ids()` dipanggil di awal request +
      `SET LOCAL app.accessible_schools` untuk RLS
- [ ] Service `role_assignment` dengan invariant **D1–D6** + config keys §21.3
- [ ] Proteksi `owner` transfer (bukan delete) (`08` §8.3); last-admin (D5)
- [ ] Migration `user_roles`: tambah kolom
      `granted_by, granted_at, revoked_by, revoked_at`
- [ ] Revoke sessions user saat role di-unassign atau `is_active=false` (R7)
- [ ] Migration `users`: kolom `is_active` + `deactivated_reason` (audit wajib alasan)

**DoD:** D1–D6 diuji unit + integration; unassign role = permission hilang pada
request berikutnya, session revoked, audit trail ada.

### P-R2 · UI Sekolah — "Pengguna & Role" (Fase 2 `06`, ± 2–3 hari)

Halaman di client app (Astro + Svelte islands, ikut `18` §3):

- [ ] **Daftar Pengguna** (scope it): tabel users + role, filter, search; badge role
- [ ] **Tugaskan Role**: modal — cari user (atau invite baru), pilih role dari
      **allowlist saja**; role di luar allowlist tampil disabled dengan tooltip
      "dikelola yayasan" (transparansi, bukan rahasia)
- [ ] **Riwayat perubahan akses** per user: siapa, aksi apa, kapan (R8)
- [ ] **Reset password** flow (kode re-aktivasi + notifikasi)
- [ ] **Nonaktif** dengan guard last-admin (D5) — error inline yang menjelaskan
- [ ] Semua layar selalu dikunci ke sekolah aktif (school switcher)

**DoD:** it mampu siklus penuh assign→reset→nonaktif tanpa menghubungi
yayasan; setiap langkah ter-audit.

### P-R3 · UI Org-Level (Fase 2 `06`, paralel dengan P-R2)

- [ ] `owner/admin`: kelola sekolah; angkat `admin` per sekolah;
      kelola `it`
- [ ] **Transfer ownership yayasan**: step-up re-auth + konfirmasi ketik email
      target (`10` §10)
- [ ] Halaman **"Siapa punya akses X"** (R6): pilih permission → daftar user +
      jalur role-nya

**DoD:** owner mampu mengelola lifecycle admin/IT tanpa bantuan platform support.

### P-R4 · Portal & Step-up (backend Fase 1, UI mengikuti `19`)

- [ ] `/admin/graphql` + namespace `platform.*` (`08` §8.6) — terpisah total dari
      namespace tenant
- [ ] **Impersonate**: step-up auth + alasan wajib + token time-boxed; semua query
      ter-audit `10` §10.5
- [ ] Suspend org/school wajib menyimpan alasan
- [ ] Tegaskan: platform staff tidak pernah masuk `user_roles` (`platform_users` saja)

**DoD:** support bisa menyelesaikan 1 insiden end-to-end dengan impersonate
teraudit.

### P-R5 · Override & Ekspansi (P1, setelah beta)

- [ ] `role_permissions` (per-org override) + `role_permission_templates`
      per-plan (`17` §17.7)
- [ ] Guard: LOCKED list (`08` §8.7) tak pernah bisa dioverride; `platform.*` tak
      pernah masuk union tenant (T3/T8)
- [ ] UI org admin: matrix checkbox + **diff preview sebelum save** (R8)
- [ ] Cap: maksimal override kecil per role per org (config), tampil metrik
      "role bawaan sudah cukup" — mendorong TIDAK memodifikasi (R5)
- [ ] Custom role dari nol → **v2**. P1 = override bawaan atau clone-template

**DoD:** org dengan kebutuhan spesifik bisa menyesuaikan tanpa kode; IDOR suite
tetap 100% hijau.

---

## 21.5 UI → API → Guard (ringkasan layar)

| Layar (`18`) | API | Guard |
|---|---|---|
| Daftar Pengguna sekolah | `schoolUsers(...)`.query | `user.read` + scope school aktif |
| Tugas/Lepas Role | `assignRole` / `unassignRole` | `role.assign` / `role.unassign` + D1–D6 |
| Riwayat Akses | `accessHistory(userId)` | `role.read` + user dalam scope |
| Reset Password | `resetUserPassword` | `user.reset_password` + scope |
| Angkat Admin/IT (org) | `assignSchoolAdmin` / `assignSchoolIt` | `org.role.assign` (org-level saja) |
| Transfer Ownership | `transferOrganization` | hanya `owner` + step-up |
| Portal — Org CRUD | `platform.organization.*` | `08` §8.6 (superadmin/support) |

---

## 21.6 Test Matrix Delegasi — TD1–TD14 (extend `08` §8.9)

| # | Skenario | Ekspektasi |
|---|---|---|
| **TD1** | `it` A assign `teacher` ke user di sekolah A | ✓ berhasil, granted_by terisi |
| **TD2** | `it` A assign `teacher` di sekolah B (org sama) | `PermissionDenied` (D1) |
| **TD3** | `it` A assign `admin` di sekolah A | `PermissionDenied` (allowlist default) |
| **TD4** | org enable `school.it_can_manage_admins=true`, lalu IT assign `admin` | ✓ + audit + notifikasi principal & admin (D6) |
| **TD5** | `it` mengubah user_roles-nya sendiri ke `admin` | `PermissionDenied` (D3) |
| **TD6** | `it` buat akun kedua lalu assign `admin` ke akun itu | `PermissionDenied` — efek akhir nilai (D3/D4) |
| **TD7** | `it` assign `admin` (org-level) | `PermissionDenied` — D1, tak bisa via override |
| **TD8** | custom permission org memberi `it` `platform.organization.create` | diabaikan (T3) |
| **TD9** | Sekolah punya 1 `admin`; IT menonaktifkan akun itu | `PermissionDenied` + pesan menjelaskan (D5) |
| **TD10** | Dua `admin`; IT menonaktifkan satu yang lain | ✓ berhasil |
| **TD11** | unassign role → token lama user masih dipakai | role diperiksa per-request → permission hilang ≤1 request; session revoked (R7) |
| **TD12** | IT reset password `owner` | `PermissionDenied` (D1) |
| **TD13** | IT reset password guru | ✓ + force re-activate + email + audit |
| **TD14** | `it` A membaca riwayat akses user di sekolah B | `PermissionDenied` |

**Blocker beta:** TD1–TD5, TD9, TD11, TD12. Sisanya sebaiknya selesai sebelum beta juga,
tapi tidak menghalangi rilis internal.

---

## 21.7 Rollout Checklist (sebelum claim selesai)

- [ ] Permission enumerable: Portal punya halaman "siapa punya akses X?" (P-R3)
- [ ] Enforce di **resolver/service**; cek di nav/page hanya dekorasi — jangan
      jadi sumber keamanan (pelajar Schoolyi: route handler kadang tidak dicek)
- [ ] Revoke path diuji (TD11), bukan diasumsikan
- [ ] Audit: allow **dan** deny, tapi jalankan stamped granted_by
- [ ] Least privilege: role baru (contoh `it`) dirilis dari set terkecil,
      perluasan hanya via config (R10)
- [ ] ABAC/ReBAC re-eval HANYA jika requirement nyata muncul (Clerk) —
      P2 field-level, hierarki kustom

## 21.8 Non-Goals

- **Custom role dari nol** — v2 (R5). P1 cukup override bawaan + clone template.
- **Field-level privacy** (sembunyikan kolom medis/fee per role) — P2 (R11).
- **SSO/SCIM per tenant** — v2, tercantum di `13`.
- **Authorization engine eksternal (SpiceDB/Ory)** — tidak dibutuhkan pada 12 role;
  re-evaluasi jika role kustom populer di v2.
- **Database-per-tenant (silo)** — P2/enterprise. Data tenant memang sudah
  **fisik terpisah dari data platform** (keputusan 2026-10-30: `edulink_tenant`
  vs `edulink_platform`, `03` §3.3.1) — tapi antar organization tetap satu
  database `edulink_tenant` + RLS. Silo khusus per org hanya dievaluasi jika ada
  pelanggan enterprise yang menuntut isolasi fisik; jalur anticipasinya: kolom
  `organizations.db_cluster` di config + router connection string per org
  (`edulink_org_<slug>`).

---

## 21.9 Referensi

- WorkOS — *How to design an RBAC model for multi-tenant SaaS* (2025) — per-tenant
  role namespace & role explosion
  https://workos.com/blog/how-to-design-multi-tenant-rbac-saas
- Clerk — *RBAC for B2B SaaS (Part 2)* — role tenant-scoped, revocation, checklist
  https://clerk.com/articles/role-based-access-control-rbac-for-b2b-saas-2
- AWS Prescriptive Guidance — *Multi-tenant SaaS authorization and API access control*
  https://docs.aws.amazon.com/pdfs/prescriptive-guidance/latest/saas-multitenant-api-access-authorization/saas-multitenant-api-access-authorization.pdf
- Dev Observatory — *Give tenant admins control without platform privileges* —
  final-effect self-escalation, invitationbounding, step-up
  https://www.devobs.io/articles/delegated-tenant-admin-boundaries/
- Nevis — *Multi-tenancy & Delegated Administration* — unit-tree/dataroom scoped admin
  https://docs.nevis.net/nevisid/delegated-administration
- Produk school-ERP studi banding: Nucleus, SchoolDeck (row/field-level scope,
  withhold-Export), Edsby (link+role), Multi School ERP (peringatan 70-permission),
  Schoolyi (enforce di API, bukan cuma navigation)
- Auth0 — *Fine-grained access control for SaaS* — entitlement vs permission
  https://auth0.com/intro-to-iam/fine-grained-access-control-multi-tenant-apps
