# 06 · Implementation Plan

Strategi: **API-first** (FastAPI + GraphQL dulu, sampai core modules selesai), lalu bangun dua frontend paralel dari API yang stabil.

> **Revisi 2026-10 (terkait dokumen 07–16).** Roadmap di bawah sudah disesuaikan dengan
> dokumen produk yang baru (07–16).
>
> | # | Perubahan | Alasan |
> |---|---|---|
> | 1 | Fase 0 tambah: **RBAC matrix + test IDOR**, PWA skeleton, tabel `organization_settings` & `product_events` | `08`, `12`, `04` §4.14 |
> | 2 | Fase 1 tambah: **alur aktivasi kode (siswa/ortu)**, consent & DPA gate | `10` §10.3, `11` |
> | 3 | Fase 2 tambah: **business rules** (KKM, bobot nilai, rapor immutable) | `07` §7.2 |
> | 4 | **Fase 3 tambah: offline sync absensi** — ini P0, bukan P2 | `12` |
> | 5 | **Tugas E1–E4 turun dari P0 ke P1** (moved ke Fase 6) | `09` §9.11 D1, `16` DEC-3 |
> | 6 | Fase 4 tambah: **global search**; export-all data di Fase 5 | `09` US-61, `10` §10.6 |
> | 7 | Fase 5 tambah: **billing rules** (prorate, void, kredit) | `07` §7.5 |
> | 8 | **Fase baru: 2A — Legal & Compliance** (sebelum beta) | `11` §11.9 |
> | 9 | Fase 7 tambah: **DPIA/DPA sign-off**, restore drill bulanan, load test radius | `11`, `14` §14.5 |
> | 10 | Exit criteria tambah: **North Star metric** terukur, bukan hanya test hijau | `15` §15.1 |
> | 11 | Fase 0 tambah: **config registry + resolution engine** (`config_registry`, `config_overrides`) | `17` §17.2–§17.3 |
> | 12 | Fase 0/1 tambah: **jenjang, tingkat, jurusan, kurikulum dari DB** (bukan enum) | `17` §17.6, `04` §4.4 |
> | 13 | Fase 2 tambah: **halaman Pengaturan Sekolah (M1–M9)** — config-driven UI | `17` §17.10, `09` US-29 |
> | 14 | Fase 5 tambah: **Plan Builder** (A11–A15) — harga & kuota dari DB | `17` §17.4, `09` US-76 |
> | 15 | **Model 2-level (organization → school)** di semua fase — `organizations` + `schools`, bukan `tenants` | `01` §1.4, `04` §4.2 |
> | 16 | Fase 0–1 tambah: **`user_roles` 2-dimensi + `accessible_school_ids`** | `08` §8.3–§8.4 |
> | 17 | Fase 2–3 tambah: **school switcher, dashboard gabungan yayasan, transfer antar sekolah** | `02` §O, `09` US-30–US-33 |
> | 18 | Fase 0–2 tambah: **RBAC bertingkat & delegasi admin sekolah (`it`)** — permission enum, invariant D1–D6, UI Pengguna & Role, test TD1–TD14 | `21` |
> | 19 | Fase 0 ganti: **1 service backend / 2 endpoint / 2 database** (`edulink_tenant` + `edulink_platform`) — bukan 2 service | `03` §3.3.1 |

## Status Implementasi (update 2026-10-30)

| Fase | Status | Keterangan |
|---|---|---|
| Fase 0 — Fondasi infra | 🟡 ~90% | monorepo, backend 2-DB, RLS core+config, RBAC engine, **config engine + 20 key**, plans seed, seed demo, 32 test. Sisa: CI workflow, PWA, curricula seed, minio (tunda — EnvKit tak ada), mailhog→Mailpit ✅ |
| Fase 0.5 · keputusan arsitektur | ✅ | 2 DB fisik + 1 service + naming DB (`03` §3.3.1); rename role 1 kata (`08`); dev stack = **EnvKit** (tanpa docker images) ; portal Laravel ditunda |
| Fase 1 — Auth & tenancy core | 🟢 selesai (inti) | ✅ JWT auth (reuse detect), pipelines 0003 `user_sessions`+`audit_logs`, context+`accessible_school_ids` pin, guards, GraphQL auth+me+schools, **Wizard A platform** (`platformLogin`/`createOrganization` + platform audit), **Wizard B** (`createSchool`), **RBAC loop utuh** (`assignRole`/`unassignRole` D1–D6 + config-driven allowlist + revoke sessions + audit allow/deny), seed platform superadmin. **37 test** (28 unit + 9 DB e2e). ⬜ tersisa → Fase 2 dependency: activation codes (butuh `students`), `own_subject` narrowing (butuh `class_subjects`), wizard B detail (TA→kelas→mapel) |
| Fase 1A — Legal & compliance | ⬜ 0% | — |
| Fase 2 — Data master | ⬜ 0% | — |
| Fase 3 — Akademik inti | ⬜ 0% | — |
| Fase 4+ ; UI Pengguna & Role (`21` P-R2/P-R3) | ⬜ | menunggu Fase 2 backend |
| Portal Laravel (opsi) | ⏸️ ditunda | tetap Astro `PortalShell`; belajar dari keputusan: tenant dulu (`03` §3.3.1) |

## Fase 0 — Fondasi Monorepo & Infra (± 4–6 hari)

> **Status per 2026-10-30:** mayoritas selesai. Sisa: CI, config engine,
> `organization_settings`/`product_events`, PWA, IDOR-DB. Detail status semua fase:
> `06` tabel "Status Implementasi" di bawah.

- [x] Init monorepo: `pnpm-workspace.yaml`, `client/`, `portal/`, `backend/`
- [x] Astro app (`client/` & `portal/`) dengan adapter Node + Tailwind v4 + tokens per-app
- [x] FastAPI skeleton: config (pydantic-settings), structlog, healthz — diupgrade:
      **2 endpoint GraphQL + 2 engine database** (`03` §3.3.1)
- [x] docker-compose: postgres + redis (**minio & mailhog ditunda sementara** — registry
      lokal membatasi image; lanjut Fase 1) — 2 database fisik di 1 cluster
- [x] SQLAlchemy + Alembic, mixin Timestamp/Uuid — **Alembic 2 branch** (`alembic_tenant` + `alembic_platform`)
- [x] Makefile: `make dev`, `make migrate`, `make seed`, `make test` (+ `up`/`db-init`)
- [ ] CI: lint (ruff, mypy, prettier), typecheck, pytest, build astro — pytest lokal hijau; CI belum ada
- [x] RLS policy bootstrap — inline di migration 0001 `03` §3.4 (organizations/education_levels/schools/users/user_roles, force + isolate)
- [🟡] **`organizations` + `schools` + `education_levels` migration** ✅ · `organization_settings` & `product_events` **belum** (04 §4.2, §4.14)
- [ ] **`config_registry` + `config_overrides` migration + seed ~90 key** (`17` §17.3)
- [ ] **Config resolution engine** + unit test (`17` §17.2) — `school.it_assignable_roles` masih konstanta sementara di `permissions.py`
- [🟡] **`education_levels` seed** ✅ (SD/SMP/SMA di seed.py) · **`curricula` seed** belum (`17` §17.6)
- [ ] **`plans` table + Plan Builder seed** (Basic/Standard/Premium/Enterprise) (`17` §17.4) — tabel plans menarget `edulink_platform`
- [x] **RBAC matrix diimplementasikan dari enum** (`08` §8.5) — `app/core/permissions.py` + guard engine
- [x] **Delegasi `it`**: role enum, allowlist default, invariant D1–D6 (`21` §21.3, P-R0)
- [🟡] **Test IDOR suite** (`08` §8.9 T1–T4, T9) — 17 test matrix+delegasi (TD1–TD12) hijau **tanpa DB**; IDOR versi resolver-reali menyusul Fase 1
- [ ] **PWA skeleton**: manifest + service worker (app shell cache only) (`12` §12.7)
- [ ] `SLO` & rate limit jadi config, bukan asumsi (`14` §14.1–§14.2)

**Output**: hello world di 2 Astro app + backend skeleton + DB + CI hijau + IDOR test aktif.
*(realisasi 2026-10-30: hello world ✅ · backend+DB+RLS+seed ✅ · CI & IDOR-DB ⬜)*

## Fase 1 — Platform, Auth & Tenancy Core (± 6–8 hari)

- [ ] Models: **organizations, schools, education_levels, education_level_templates**, platform_users,
  users, **user_roles** (2-dimensi, `granted_by/revoked_*` `21` §21.4), user_sessions, audit_logs, plans/subscriptions, activation_codes
- [ ] JWT auth (access 15m + refresh rotate + **deteksi token reuse**), argon2, login/refresh/logout/resets
- [ ] GraphQL `/graphql` + `/admin/graphql`, context building (**organization dari subdomain**,
  `user_roles`, `accessible_school_ids`)
- [ ] **`accessible_school_ids` di awal request + RLS `SET LOCAL app.accessible_schools`**
- [ ] Org-scoped session (`SET LOCAL app.current_organization`)
- [ ] Guards: IsAuthenticated, @permission(...) + **union dari `user_roles`** → permission map + Redis cache
- [ ] **JWT hanya membawa `organization_id`** — role & scope di-load per request (`03` §3.5)
- [ ] Admin schema: CRUD organization, CRUD sekolah, change plan, suspend (dengan **alasan wajib**)
- [ ] **Onboarding Wizard A** (organization: profil → jenjang → branding → sekolah pertama) (`10` §10.2)
- [ ] **Wizard B per sekolah** (profil → TA → kelas → mapel → guru → siswa) + `schools.onboarding_state`
- [ ] **`education_levels` & `grade_levels` & `majors` auto-generate per organization** (`17` §17.6)
- [ ] **Alur aktivasi kode untuk siswa & wali** (bukan email) + PDF kartu aktivasi (`10` §10.3–§10.4)
- [ ] **Consent gate**: checkbox consent wali saat Aktivasi, simpan `consent_records` (`11` §11.4)
- [ ] Seeder: platform owner + 1 organization demo (3 sekolah) + role default + settings default (`07` §7.10)
- [ ] Tests integrasi: login, RBAC matrix, **test kebocoran lintas organization**,
  **test kebocoran antar-sekolah dalam 1 organization** (`08` §8.9 T1–T14)

**Output**: sistem auth 2-level solid + admin bisa create organization/sekolah + siswa/wali bisa aktivasi.

## Fase 1A — Legal & Compliance Gate (± 2–3 hari, bisa paralel dengan Fase 1)

> **Blocker untuk beta, bukan untuk coding.** Lihat `11-privacy-compliance.md` §11.9.

- [ ] Privacy policy + ToS published (id-ID)
- [ ] **DPA template** ready, di-review legal
- [ ] **Form persetujuan wali** (parental consent) versioned + berkas bukti persetujuan
- [ ] Daftar sub-processor published
- [ ] Retention job terjadwal untuk session/notification/audit (§14.4)
- [ ] PII masking di log (test otomatis)
- [ ] Mekanisme export & delete data **diuji end-to-end** (`10` §10.6, `11` §11.6)
- [ ] SOP insiden 3×24 jam — minimal 1 dry-run

**Output**: dokumen legal published + kontrol teknis compliance aktif.

## Fase 2 — Data Master (± 6–8 hari)

- [ ] Models: academic_years, semesters, classes, subjects, class_subjects, timetable_slots, students, guardians, student_guardians, teachers, teacher_subjects, enrollments
- [ ] GraphQL modul: students, classes, teachers, subjects, enrollments, academic years, timetable (dengan deteksi bentrok)
- [ ] Dataloader untuk semua relasi; pagination cursor
- [ ] **Business rules validation layer** — hitung di service, bukan resolver (`07` §7.1)
- [ ] **Semua service pakai `resolve(ctx, key)` — nol angka bisnis hardcoded** (`17` §17.2)
- [ ] Import Excel siswa (job via Arq, **dry-run + report error baris + mapping kolom** US-12)
- [ ] Audit log otomatis via service layer decorator
- [ ] **Copy struktur kelas dari tahun lalu** (`09` US-14, P1 tapi sangat menentukan onboarding)
- [ ] **Kelola `user_roles`** (assign role per sekolah, transfer ownership yayasan) (`02` O4, O7)
  + UI **Pengguna & Role** (`it`) & riwayat akses (`21` §21.4 P-R2/P-R3)
- [ ] **Halaman Pengaturan M1–M9**: auto-generated form dari `configRegistry`, validasi
  lintas-key, riwayat perubahan (`17` §17.10, `09` US-29)
- [ ] Playwright: CRUD siswa end-to-end (pakai client app org demo) — atau tunggu Phase 4

**Output**: sekolah bisa mengelola data master lengkap.

## Fase 3 — Akademik Inti + Offline Absensi (± 9–12 hari)

- [ ] Absensi: sessions, records, submit massal, rekap, **rules §7.3 (batas izin, edit window, lock)**
- [ ] **Offline sync**: IndexedDB queue + idempotencyKey + `syncAttendance` + conflict UI (`12`)
- [ ] Jadwal + timetable UI data API (bentrok: kelas/guru/ruang + batas JP — rules §7.6)
- [ ] Penilaian: assessments, bulk submit grades, bobot, KKM, **formula nilai akhir §7.2.2**, remedial
- [ ] Rapor generator (payload immutable + publish)
- [ ] Dashboard queries per role (4 dashboard)
- [ ] Notifications in-app table + create dari event (**matriks §14.7**)
- [ ] Admin: grafik usage per organization & per sekolah (jumlah relasi)
- [ ] **School switcher untuk user multi-sekolah** (guru 2 sekolah, ortu 2 anak) (`09` US-30)
- [ ] **Dashboard gabungan yayasan** dengan health signal per sekolah (`09` US-31)
- [ ] **Instrument product_events** (`15` §15.5)

**Output**: guru bisa absen (offline & online) & input nilai; rapor ter-generate; dashboard berfungsi.

## Fase 4 — Frontend Client (± 10–15 hari, paralel dgn Fase 3 x 1 dev)

- [ ] GraphQL Codegen di `client/`: typed client dari schema FastAPI (`client/codegen.ts`)
- [ ] Astro SSR: middleware **organization resolution** (subdomain→org), template `TenantShell`
- [ ] Auth pages + session handling server-side + **UI sync status** (`12` §12.5)
- [ ] Halaman: Dashboard (role-based), Siswa, Guru, Kelas, Mapel, Jadwal, Absensi (input cepat per kelas), Nilai, Tagihan, Pengumuman, Notifikasi, Profil
- [ ] **Global search** (`09` US-61)
- [ ] Komponen: data table, modal, date picker, attendace grid, upload
- [ ] Dark mode, responsive, PWA (app shell + attendance queue — **bukan** P2 lagi)
- [ ] Playwright E2E: login → kelas → absen (termasuk offline) → input nilai → tagihan

**Output**: MVP client usable end-to-end.

## Fase 5 — Keuangan & Frontend Admin App (± 8–11 hari)

- [ ] Keuangan: bill_types, student_bills, generate massal, payments, verifikasi kwitansi
- [ ] **Billing rules**: prorate, void, kredit siswa (§7.5)
- [ ] Laporan: rekap, tunggakan, export Excel/PDF (job + signed URL)
- [ ] **Export data 3 level**: per anak / per sekolah / semua sekolah yayasan — `10` §10.6
- [ ] Portal app (`portal/`): login, list organization, list sekolah, detail, change plan/suspend, **monitoring dashboard** (health per org & sekolah), audit logs, impersonation
- [ ] **Plan Builder A11–A15**: CRUD paket (harga, kuota, **jumlah sekolah**, modul, config override), preview
  effective config, simulasi downgrade (`17` §17.4–§17.5, `09` US-76)
- [ ] Billing platform: record invoice payment manual (Stripe/P2 gateway wajib opsi)

**Output**: uang lancar dua sisi (ekonomi sekolah & platform).

## Fase 6 — Komunikasi, Tugas, PPDB, HR (± 7–10 hari)

- [ ] Tugas & submissions (upload, grading)
- [ ] Pengumuman + email/WA-blast gateway (provider abstraksi, `13`)
- [ ] **WA broadcast** (dengan channel consent, `11` §11.4)
- [ ] GraphQL subscriptions (websocket) utk notifikasi
- [ ] PPDB: form publik + verifikasi + konversi siswa (rules §7.7)
- [ ] HR: presensi pegawai
- [ ] Rapor: generator PDF via job

**Output**: fitur P1 lengkap.

## Fase 7 — Hardening & Beta Launch (± 6–8 hari)

- [ ] Perf: query cost limit, depth limit, dataloader audit, index tuning, load test k6
- [ ] Security: OWASP ZAP, **test antar-organization & antar-sekolah**, rate limit review, secret rotation
- [ ] Observability: Sentry di client + portal + backend, alerting, dashboard uptime
- [ ] Backup: pg_dump scheduled + **tested restore**, docs DR
- [ ] Landing/Onboarding wizard di `portal/` (create sekolah baru → introduce data → invite owner)
- [ ] **DPIA/DPA sign-off dengan pilot pertama** (`11` §11.9)
- [ ] **Restore drill bulanan** dijadwalkan (`14` §14.5)
- [ ] Beta invite 2–3 sekolah pilot (**gratis 3 bulan**, `16` §16.9 Q3)

**Output**: siap pilot.

## Fase 8 — Scale & Enterprise (post-launch, ongoing)

- [ ] Domain custom + otomatis TLS (on-demand TLS)
- [ ] Schema-per-organization / enterprise isolation opsional
- [ ] Payment gateway (Midtrans), WA business API official
- [ ] Perpustakaan, inventaris, payroll, CBT, e-rapor
- [ ] Marketplace template rapor per kurikulum
- [ ] Multi-region / read-replica jika perlu

## Estimasi Total

± 6–8 minggu untuk 1 fullstack dev (asumsi penuh fokus), atau ± 4 minggu untuk 2 dev (backend+frontend). MVP = Phase 0–4.

> **Revisi 2026-10:** dengan revisi di atas (offline sync, search, export-all, legal gate),
> estimasi realistis jadi **± 8–10 minggu untuk 1 dev**, atau **± 5–6 minggu untuk 2 dev**.
> Alasan: offline sync + legal/compliance + export-all menambah ~2 minggu, dan E1–E4 turun
> ke P1 meng hemat ~1 minggu. **Jangan kompres Phase 7 (hardening) — itu yang paling
> menentukan apakah ada kebocoran data antar organization atau antar sekolah.**

## Definisi "Done" MVP (exit criteria)

**Engineering:**
1. Sekolah baru bisa dibuat dari admin app + owner terkirim email onboarding.
2. Sekolah bisa CRUD siswa/guru/kelas + import Excel (dengan mapping kolom).
3. Guru absen (online & offline) & input nilai → ortu bisa lihat dari dashboard anak.
4. Tagihan SPP dibuat massal → tercatat pembayaran → laporan tunggakan.
5. **2 organization terisolasi DAN 2 sekolah terisolasi dalam 1 organization** (diverifikasi test — `08` §8.9).
6. E2E hijau di CI + coverage backend ≥ 70%.
7. **Semua test IDOR di `08` §8.9 lulus.**
8. **Absensi berhasil disubmit dalam kondisi offline** dan ter-sync dengan benar.
9. **Export data menghasilkan zip yang bisa di-import kembali** (round-trip), dan export per-sekolah **tidak** bocorkan sekolah lain.

**Produk & legal:**
10. Consent wali tercatat untuk semua siswa aktif (`11` §11.4).
11. DPA & privacy policy published, DPA signed dengan pilot.
12. **North Star (Weekly Active School) terukur** — ada 1 organization yang punya ≥1 aksi inti/minggu (`15`).
13. **Retention & purge job** berjalan & diverifikasi.
14. **Funnel onboarding terinstrumentasi** — kita tahu di mana organization berhenti (`15` §15.3).

**Arsitektur (wajib — config-driven):**
15. **Tidak ada angka bisnis hardcoded di kode** — semuanya dari `config_registry`
    (`17` §17.12). Verifikasi: `grep` magic number di `backend/app/services/` harus kosong.
16. **Config bisa diubah dari UI tanpa deploy** — ubah KKM di organization → rapor berikutnya
    memakainya, rapor lama tidak berubah.
17. **School switcher bekerja** — guru dengan 2 sekolah bisa berpindah konteks dengan benar
    (`09` US-30), dan dashboard gabungan yayasan menampilkan semua sekolah (`09` US-31).

**Tanpa nomor 7, 8, 9, 10, dan 11 terpenuhi, beta TIDAK boleh dijalankan.**
Nomor 15–16 adalah syarat arsitektur: kalau masih ada angka bisnis di kode, berarti
config engine belum selesai (`17`).
