# Infra EduLink — Info & Inventaris Konfigurasi

Folder ini adalah **indeks informasi infrastruktur**. Pada tahap ini file konfigurasi
yang benar-benar dibaca compose/script **belum dipindahkan** dari lokasinya sekarang;
folder ini menunjuk ke lokasi aktifnya agar tidak ada referensi yang putus. Pemindahan
fisik file infra (bila disetujui) dilakukan sebagai pekerjaan terpisah dengan gate
compose/build yang sama seperti pemindahan folder frontend (selesai 2026-12-20).

## 1. Peta konfigurasi aktif

| Area | File aktif saat ini | Fungsi |
|---|---|---|
| Orkestrasi lokal | `docker-compose.yml` | Semua service dev: Postgres, Redis, RabbitMQ, Meilisearch, Temporal, backend, client, portal, Tolgee, DopBase, OpenObserve, OTel Collector, Hydra |
| Database bootstrap | `db/init/01-create-databases.sql`, `02-create-roles.sql`, `03-tolgee.sql` | Inisialisasi database dan role saat container Postgres pertama kali dibuat |
| Database bootstrap/RLS | `db/bootstrap/rls.sql`, `db/bootstrap/rls_smoke.sql` | Helper policy RLS dan smoke check manual |
| Observability collector | `observability/otel-collector.yml` | Receiver/processor/exporter OTel; saat ini pipeline metrics untuk Postgres/Redis/RabbitMQ/Tolgee/Temporal dan log DBM PostgreSQL ke OpenObserve |
| Observability provisioning | `observability/provision-openobserve.py` | Membuat folder dan menerapkan dashboard OpenObserve secara idempotent |
| Dashboard OpenObserve | `observability/dashboards/app/*.json` | Dashboard backend/frontend/portal |
| Dashboard OpenObserve | `observability/dashboards/database/*.json` | Dashboard PostgreSQL/Redis |
| Dashboard OpenObserve | `observability/dashboards/infra/*.json` | Dashboard RabbitMQ/Temporal/Tolgee |
| Backend image | `backend/Dockerfile`, `backend/docker-entrypoint.sh` | Build dan startup API FastAPI |
| Client image | `frontend/client/Dockerfile` | Build Astro SSR client; setelah plan 34 lokasinya menjadi `frontend/client/Dockerfile` dengan context repository root |
| Portal image | `portal/Dockerfile` | Build aplikasi Laravel/Filament platform admin |
| CI | `.github/workflows/ci.yml` | Test backend dan check/build frontend; path ini wajib tetap di root karena dibaca GitHub |
| Laporan infra | `scripts/infra_report.py` | Ringkasan/report kebutuhan secret dan service untuk menjalankan stack |
| Target Makefile | `Makefile` | `up`, `db-init`, `migrate*`, `seed*`, `test`, `db-test`, `dev`, `build*`, `report*`, `docker-up/down`, `seed-tolgee` |
| Env template | `.env.example`, `frontend/client/.env.example`, `frontend/app/teacher/.env.example`, `frontend/app/education/.env.example`, `portal/.env.example` | Referensi variabel environment; file `.env` asli tidak di-commit |
| Secret runtime | DopBase environment `edulink-backend/development`, `edulink-client/development`, `edulink-portal/development` | Secret compose dibaca lewat runner token DopBase; token runner berada di `.env` root yang tidak ter-track |

## 2. Service pada `docker-compose.yml`

### Data dan messaging

| Service | Peran | Volume |
|---|---|---|
| `postgres` | PostgreSQL utama (`edulink_tenant`, `edulink_platform`, DB tenant lain) | `pgdata` |
| `temporal-postgres` | Database Temporal | `temporalpgdata` |
| `redis` | Cache, antrean ringan, pub/sub chat, rate-limit target shared store | `redisdata` |
| `rabbitmq` | Messaging/broker, saat ini tersedia untuk pengembangan | `rabbitdata` |
| `meilisearch` | Search engine yang disiapkan untuk pengembangan lanjutan | `meilidata` |

### Aplikasi

| Service | Peran | Port host dev |
|---|---|---:|
| `backend` | FastAPI GraphQL + HTTP edge endpoint | `8101` |
| `cosmo-router` | GraphQL Gateway (Cosmo Router) untuk supergraph tenant; config ada di `apps/gateway/` | `3002` |
| `client` | Astro SSR aplikasi sekolah/admin | `4323` pada compose dev host saat ini; port aplikasi tetap `4321` di dalam image/config |
| `portal` | Laravel/Filament control plane platform | `4322` |

### Platform pendukung

| Service | Peran |
|---|---|
| `hydra-db`, `hydra` | Ory Hydra SSO; Admin API hanya jaringan internal |
| `dopbase` | Secret manager development; hanya loopback/internal, tidak untuk dipublikasikan |
| `tolgee` + `tolgee-init` | i18n; init membaca kamus dari `frontend/app/teacher/src/i18n` dan `frontend/app/education/src/i18n` (setelah plan 34: `frontend/app/teacher/src/i18n` dan `frontend/app/education/src/i18n`) |
| `temporal`, `temporal-ui`, `temporal-worker` | Workflow/provisioning yang disiapkan pada compose |

### Observability (profile `observability`)

| Service | Peran |
|---|---|
| `openobserve` | Backend log/metric/trace; volume `openobserve-data` |
| `openobserve-init` | Menerapkan folder dan dashboard dari `observability/dashboards/` |
| `otel-collector` | Gateway pipeline metrics/logs; header Authorization saat ini masih literal dev di `observability/otel-collector.yml` dan wajib dipindah ke secret manager pada baseline security plan 33 |

Pipeline log aplikasi yang ditargetkan plan 33 §8.5:

```text
backend structlog JSON → OTel LoggerProvider → OTLP → otel-collector → OpenObserve
portal/worker stdout JSON → otel-collector → OpenObserve
infrastruktur (Postgres/Redis/dll.) → collector receiver → OpenObserve
```

## 3. Target pengelompokan bila file infra dipindah

Saat ini folder ini hanya indeks; tidak ada config aktif yang dipindah pada tahap dokumentasi ini. Bila pemindahan fisik disetujui, target yang disarankan:

```text
infra/
├── README.md                  # file ini
├── compose/
│   └── docker-compose.yml     # HANYA bila context dan semua path di dalamnya diperbarui sekaligus
├── observability/
│   ├── otel-collector.yml
│   ├── provision-openobserve.py
│   └── dashboards/
├── database/
│   ├── init/
│   └── bootstrap/
└── scripts/
    └── infra_report.py
```

Catatan pemindahan:

- `.github/workflows/` harus tetap di repository root; GitHub tidak membaca workflow dari `infra/`.
- `Dockerfile` tiap aplikasi sebaiknya tetap berdampingan dengan context aplikasinya (`backend/`, `frontend/client/` setelah plan 34, `portal/`) kecuali build context dan semua `COPY` path diperbarui dalam satu perubahan yang terverifikasi Docker build.
- Memindahkan `docker-compose.yml` mengubah arti path relatif untuk volume/bind mount dan build context; perubahan ini tidak boleh dilakukan tanpa membaca ulang compose dari lokasi baru dan menjalankan build service terkait.

## 4. File generated / tidak berguna untuk di-commit

Kategori berikut sudah tertutup pola `.gitignore` yang ada dan aman dihasilkan ulang oleh tooling. Ukuran adalah potret working tree saat inventaris dibuat.

| Path | Ukuran teramati | Status | Keputusan |
|---|---:|---|---|
| `node_modules/` di root dan tiap app/package | root saja 619M | Sudah di-ignore (`node_modules/`) | Jangan commit; hasilkan ulang dengan `pnpm install` |
| `.venv/` | 537M | Sudah di-ignore | Jangan commit; hasilkan ulang dari `backend/pyproject.toml` |
| `portal/vendor/` | Bagian dari `portal/` 338M | Sudah di-ignore (`portal/vendor/`) | Jangan commit; hasilkan ulang dengan Composer |
| `portal/node_modules/` | Ada lokal | Sudah di-ignore (`node_modules/`) | Jangan commit |
| `frontend/client/dist/`, `frontend/app/teacher/dist/`, `frontend/app/education/dist/` | 3,7M / 2,3M / 2,3M | Sudah di-ignore (`dist/`) | Hasil build; hapus bebas |
| `portal-astro-legacy/` | — | Dihapus 2026-12-20 | Arsip shell lama (deprecated) dihapus setelah dipastikan tidak ada referensi build aktif; riwayat tetap di git. |
| `frontend/client/.astro/` | 160K | Sudah di-ignore (`.astro/`) | Cache Astro; hapus bebas |
| `**/__pycache__/`, `*.pyc`, termasuk `observability/__pycache__/` dan `scripts/__pycache__/` | Kecil | Sudah di-ignore | Hapus bebas |
| `.pytest_cache/`, `backend/.pytest_cache/`, `backend/.ruff_cache/` | 28K / 28K / 24K | Sudah di-ignore | Cache tool; hapus bebas |
| `backend/edulink_backend.egg-info/` | 20K | Sudah di-ignore (`*.egg-info/`) | Artefak instalasi editable; hapus bebas |
| `.DS_Store` di root | 8K | Sudah di-ignore | File OS; hapus bebas |
| `.logs/*.log` | 8K | Sudah di-ignore (`.logs/`) | Log lokal; hapus bebas |
| `.e2e/report.json`, `.e2e/results/` | Total `.e2e` 40K | Sudah di-ignore secara spesifik | Output test; hapus bebas |
| `.opencode/node_modules/` | 61M di dalam `.opencode/` | Sudah di-ignore (`node_modules/`) | Cache tool lokal; hasilkan ulang |

## 5. Kandidat tambahan untuk `.gitignore`

Belum diterapkan pada tahap dokumentasi ini; direkomendasikan sebelum cleanup working tree:

```gitignore
# Runtime upload lokal backend (file user sekarang menuju object storage;
# salinan lokal di folder ini bukan bagian dari source)
backend/uploads/
!backend/uploads/.gitkeep

# Semua output e2e yang dihasilkan tool, bukan konfigurasinya di root
.e2e/results/
.e2e/cache/
.e2e/sessions/
.e2e/videos/
.e2e/logs/

# Log lokal lain dan dump database lokal
*.log
*.sql
*.dump
*.backup

# Environment lokal selain template yang memang di-commit
.env.*
!.env.example

# Coverage yang akan dihasilkan gate testing plan 33
.coverage
htmlcov/
coverage/
```

Catatan:

- `*.sql` perlu tinjauan karena `db/init/*.sql` dan `db/bootstrap/*.sql` adalah source infra yang memang harus ter-track. Pola global `*.sql` hanya boleh dipakai dengan whitelist pengecualian eksplisit atau dibatasi ke folder dump lokal.
- `.env.*` harus tetap mengizinkan semua `.env.example` di subfolder (pola `!.env.example` pada Git saat ini hanya untuk file bernama persis itu di level yang relevan; verifikasi dengan `git check-ignore -v` sebelum mengadopsi).
- `backend/uploads/` saat ini berisi 3 file avatar lokal (68 byte) dan belum ter-track maupun belum ter-ignore. Ini kandidat ignore terkuat dari inventaris ini.

## 6. Kandidat obsolete / perlu keputusan manual

Item berikut **tidak langsung dihapus** hanya karena terlihat lama. Setiap item perlu pemilik/keputusan terpisah.

| Path / kelompok | Bukti | Rekomendasi |
|---|---|---|
| `frontend/client/src/lib/mock/*` | Ter-track dan masih diimpor komponen/halaman (mis. `academic-lms`, `peoples`) | **Bukan file tak berguna.** Jangan hapus. Perlakukan sebagai utang data demo/mock yang menyusut bertahap per halaman yang sudah memakai API nyata |
| Konstanta `MOCK_USER` di banyak halaman client | Nilai shell placeholder, bukan data file | Utang kualitas UI per halaman; perbaiki saat halaman terkait disentuh, bukan cleanup file massal |
| `.agents/`, `.claude/`, `.cursor/`, `.mcp.json` | Direktori/file tool lokal yang belum ter-track | Tentukan satu lokasi kanonis konfigurasi agent/tool yang di-commit (saat ini `.opencode/`), lalu putuskan apakah sisanya di-ignore sebagai konfigurasi mesin lokal atau dihapus dari working tree |
| `.opencode/node_modules/`, `.opencode/package-lock.json` | Cache/lock tool lokal di dalam folder tool | `node_modules` aman diabaikan. Lockfile tool hanya disimpan bila memang bagian dari konfigurasi tim yang disengaja |
| `db/bootstrap/rls_smoke.sql` | Script smoke manual untuk RLS | Tetap sampai ada pengganti test otomatis; jangan diklasifikasikan usang hanya karena bukan kode aplikasi |
| `docs/tenant-login-flow.md`, `docs/presensi-suara-guru.md` | Dokumentasi operasional yang masih dirujuk plan | Tetap. `docs/` bukan artefak generated |

## 6B. Catatan implementasi berjalan

- Backend: `configure_logging()` terpusat di `backend/app/shared/logging.py` (JSON, masking PII, context request/trace/tenant/school) dan dipasang dari `backend/app/main.py` bersama middleware request-id/security-header/body-limit. Telemetry backend mengaktifkan traces + metrics + logs (`LoggerProvider`, endpoint env `EDULINK_OTEL_LOGS_ENDPOINT`) bila `EDULINK_OTEL_ENABLED=true`; exporter terverifikasi lokal dengan fake OTLP receiver (`POST /v1/logs`, flush sukses). Bila exporter/collector mati, aplikasi tetap menulis JSON ke stdout.
- Collector: pipeline `logs/app` menerima OTLP dari aplikasi dan mengekspor ke OpenObserve; pipeline metrics/log DBM yang lama tetap dipertahankan.
- Database: migration tenant `0027_db_index_cleanup` sudah diterapkan ke `edulink_tenant` lokal — total index 168 → 165 pada migration `0027_db_index_cleanup`, lalu 165 → 160 pada migration `0028_drop_prefix_indexes` (4 index hot-path baru, total 12 index redundan dibuang, 4 constraint/index di-rename ke pola standar, 0 index invalid); migration `0029_column_renames` me-rename 10 kolom generik (config_registry.key/group, config_overrides.key/value, exam_events.metadata, staff_tasks.metadata, organization_settings.settings, material_attachments.key, users/students.extra). Fan-out terbukti 2026-12-20: pooled + template di 0029 (`migrate_all_tenants.py --check` OK), dedicated-DB clone 0028→0029 via `migrate_tenant_db.py` OK (up+down terverifikasi di scratch clone).. Inventory read-only tersedia di `backend/scripts/db_inventory.py` (duplikat exact saat ini 0; kandidat prefix-redundan dan FK tanpa leading index tetap dilaporkan untuk tindak lanjut berbasis `EXPLAIN`, bukan auto-hapus).
- Fan-out migration ke template/dedicated tenant DB belum dijalankan di mesin ini karena database template tidak ada secara lokal; gunakan `backend/scripts/migrate_all_tenants.py` pada environment yang lengkap.

## 7. Yang sengaja tidak di-commit tetapi bukan sampah

| Path | Alasan tetap tidak di-commit |
|---|---|
| `plans/` kecuali `plans/README.md` | Keputusan pemilik: dokumen internal di-gitignore; folder ini tetap berguna sebagai sumber kerja lokal |
| `.env` di root dan sub-aplikasi | Secret lokal; hanya `.env.example` yang menjadi template |
| `docker-compose.yml` secret literal lama | Nilai dev di compose harus bermigrasi ke secret manager sesuai plan 33; file compose-nya sendiri tetap source yang harus ter-track |

## 8. Perintah verifikasi inventaris

```bash
# Folder/file ter-ignore yang sedang ada di working tree
git status --ignored --short

# Ukuran kandidat artefak
du -sh node_modules .venv portal/vendor frontend/client/dist frontend/app/teacher/dist frontend/app/education/dist

# Pastikan sebuah path memang ter-ignore dan oleh pola mana
git check-ignore -v <path>
```
