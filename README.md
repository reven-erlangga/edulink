# EduLink

**Sistem manajemen sekolah multi-tenant (SaaS) untuk sekolah Indonesia (SD/SMP/SMA/SMK)** — satu codebase untuk panel admin yayasan/sekolah, aplikasi guru, aplikasi siswa & orang tua, dan portal platform super-admin.

Bahasa antarmuka: Bahasa Indonesia first, dengan toggle English. Data antar-tenant terisolasi per organisasi (PostgreSQL + Row Level Security), otorisasi ditegakkan di API berdasarkan matriks RBAC yang menjadi satu-satunya sumber kebenaran permission.

## Permukaan Aplikasi

| App | Path | Port dev | Untuk siapa |
| --- | --- | --- | --- |
| Admin panel | `frontend/client` | 4321 | Owner yayasan, admin sekolah, kepala sekolah, keuangan, staf |
| Teacher app (PWA) | `frontend/app/teacher` | 4323 | Guru |
| Education app (PWA) | `frontend/app/education` | 4324 | Siswa & orang tua |
| Portal platform | `portal` (Laravel + Filament) | 4322 | Super-admin EduLink |

Modul per peran dibatasi RBAC: guru tidak bisa membuka panel admin (diarahkan ke app-nya), siswa/orang tua hanya melihat data miliknya/anak tertaut, dan menu sidebar admin berubah mengikuti permission user yang login.

## Fitur Utama

- **Akademik** — data master (kurikulum, tahun ajaran, kelas, mapel, jadwal), siswa & wali (aktivasi mandiri berkode), guru, enrollment, impor Excel.
- **Presensi** — manual, QR dinamis, geofence, suara (voice check-in), check-in push dari siswa, rekap, sync offline-first.
- **Penilaian** — input nilai per tugas formatif/sumatif, KKM & bobot dari config engine (bukan hardcode), remedial, rapor terbit.
- **Tugas & materi** — guru membuat tugas dan mengunggah materi/video; siswa mengumpulkan dan menonton dari app-nya; orang tua memantau per anak.
- **Video pembelajaran ala YouTube** — upload di MinIO → transcode HLS tersegmentasi multi-resolusi (360/720/1080p, segmen 6 detik) → streaming adaptif + embed.
- **Ujian daring (CBT) + proctoring browser** — bank soal MCQ, timer server, autosave, deteksi pelanggaran (ganti tab, blur, keluar fullscreen, copy/paste) dengan auto-submit saat batas tercapai, monitoring guru real-time.
- **Komunikasi** — chat kelas per audiens (Siswa / Orang Tua, monitoring baca admin), pengumuman per audiens, notifikasi & push.
- **Keuangan** — tagihan massal terjadwal (prorata tengah bulan), pembayaran kasir + verifikasi, payment link Midtrans Snap, dunning & suspend otomatis lewat portal.
- **HR** — presensi pegawai, pengajuan izin guru dengan approval admin/principal, tugas staf.
- **Observability** — log terstruktur (structlog JSON → OTLP → OpenObserve), traces/metrics OpenTelemetry, metrik produk tanpa PII.

## Stack

| Layer | Pilihan |
| --- | --- |
| Admin panel | Astro 7 (SSR) + Svelte 5 (runes) + Tailwind CSS v4, design system `@edulink/ui` (Atomic Design) |
| Mobile PWA | Vite + Svelte 5 + Framework7, shared core `@edulink/mobile-core` |
| Portal | Laravel + Filament (terhubung langsung ke DB platform) |
| API | FastAPI + Strawberry GraphQL (tenant & platform, RLS per tenant) |
| Database | PostgreSQL (RLS multi-tenancy) — dua klaster logis: tenant & platform |
| Cache/queue | Redis |
| Storage | S3-compatible (MinIO lokal / S3 / R2) |
| i18n | Kamus JSON per app (`src/i18n/{id,en}.json`) yang di-seed ke Tolgee |
| Monorepo | pnpm workspaces |

## Struktur Repo

```
frontend/client/            Astro SSR — admin panel sekolah (tenant subdomain)
frontend/app/teacher/       PWA guru
frontend/app/education/     PWA siswa & orang tua
frontend/packages/ui/       Design system bersama (@edulink/ui)
frontend/packages/mobile-core/  Core bersama mobile PWA
portal/                     Laravel + Filament — platform super-admin
backend/                    FastAPI + GraphQL (tenant & admin/platform)
infra/                      Inventaris konfigurasi & service stack
observability/              Konfigurasi OpenObserve / OTel Collector
tests/                      E2E (browser) — relasi guru→siswa→ortu→admin
```

## Menjalankan Secara Lokal

Prasyarat: Node 22 + pnpm, Python 3.12, layanan berikut (EnvKit atau Docker):

- PostgreSQL (database `edulink_tenant` & `edulink_platform`)
- Redis, MinIO (S3), Tolgee (opsional, untuk pengelolaan terjemahan)

```bash
# Backend
cd backend
python -m venv ../.venv && ../.venv/bin/pip install -e ".[dev]"
make db-test   # atau jalankan migrasi sesuai Makefile
../.venv/bin/uvicorn app.main:app --port 8101

# Frontend (dari root repo)
pnpm install
pnpm dev                # admin panel → http://localhost:4321
pnpm --filter @edulink/teacher dev    # → http://localhost:4323
pnpm --filter @edulink/education dev  # → http://localhost:4324
pnpm dev:portal         # portal Laravel → http://localhost:4322
```

Perintah verifikasi:

```bash
pnpm check                                   # astro check admin panel
pnpm --filter @edulink/ui check              # svelte-check design system
pnpm build                                   # build semua app (wajib hijau)
node --test tests/unit/*.test.mjs            # guard test frontend
cd backend && ../.venv/bin/python -m pytest -q
```

## Akun Demo

| Tenant | Akses panel | Akun (password `demo-password`) |
| --- | --- | --- |
| Demo (`demo.sch.id`) | http://localhost:4321 | `owner@demo.sch.id`, `admin@demo.sch.id`, `guru@demo.sch.id`, `siswa@demo.sch.id`, `ortu@demo.sch.id` |
| Yadika (`yadika.sch.id`) | http://yadika.localhost:4321 | `owner@yadika.sch.id`, `guru@yadika.sch.id`, `siswa@yadika.sch.id`, `ortu@yadika.sch.id` |

## Konvensi Penting

- **Tidak ada business rule di kode** — ambang (KKM, batas, bobot, hari) berasal dari config engine; komponen hanya menampilkan nilai yang sudah di-resolve.
- **Tidak ada nilai desain hardcode** — hanya token design system.
- **Svelte 5 runes only** untuk UI interaktif; `.astro` tidak boleh memakai directive `{#if}`/`{#each}` (batasan toolchain — gunakan ekspresi).
- Detail arsitektur, aturan bisnis, dan matriks RBAC hidup di `AGENTS.md` (ringkasan) — baca sebelum mengubah perilaku produk.
