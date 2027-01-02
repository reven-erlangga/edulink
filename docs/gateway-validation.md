# Validasi Gateway Pingap & Komunikasi Antar-Service

Status: **PASS — 72/72 checker** (`scripts/validate_gateway.py`), seluruh 11 upstream
Pingap berstatus sehat (`academic:1/1, access:1/1, asset:1/1, auth:1/1, backend:1/1,
cbt:1/1, communication:1/1, finance:1/1, media:1/1, messaging:1/1, platform:1/1`).
Sejak plans/35, endpoint internal auth (`/api/v1/auth/introspect`,
`/api/v1/auth/internal/*`) diblokir di gateway publik (404) dan introspect diuji
langsung ke alamat internal auth service.
Client Astro (`http://localhost:4323/auth/login`) juga berjalan (HTTP 200).

Gateway publik: `http://localhost:3002` · Admin UI/API loopback: `http://127.0.0.1:3018`
(user `pingap`).

## Cara menjalankan ulang

```bash
# dari root repo
backend/.venv/bin/python scripts/validate_gateway.py
# atau tanpa venv jika dependency sistem tersedia
python3 scripts/validate_gateway.py --gateway http://127.0.0.1:3002
```

Script melakukan login owner ke auth internal, uji permukaan publik Pingap
(blocked REST migrasi + retained GraphQL/media/upload/export/webhook), cek RBAC
dan smoke test lintas service lewat alamat internal masing-masing service, lalu
dual-run compare critical reads. Exit code 0 jika semua lulus.

## Cakupan routing yang diverifikasi

| Upstream / grup lokasi | Contoh route lewat `:3002` | Hasil |
|---|---|---|
| `backend` | `/healthz`, `/readyz`, `/graphql`, `/admin/graphql`, `/events/chat` (SSE), `/telemetry/client-error`, `/docs`, `/openapi.json` | 200 |
| `auth` (internal only; public blocked) | `POST /api/v1/auth/login`, `GET /api/v1/auth/me`, `/introspect`, `/internal/roles/sync` | internal 200; public 404 |
| `access` (internal only; public blocked) | `GET /api/v1/access/roles`, `.../permissions/check`, `.../roles/assign`, `.../roles/revoke` | internal 200; public 404 |
| `platform` (internal only; exports retained) | `/api/v1/me`, `/api/v1/schools`, `/api/v1/settings`, `/api/v1/classes`; retained public `/api/v1/student-imports/template|export` | internal 200; public API 404; exports 200 |
| `academic` (internal only; public blocked) | `/api/v1/academic/context`, `/curricula`, `/classes`, `/subjects`, `/attendance/sessions`, `/attendance/recap`, `/assessments`, `/report-cards`, `/assignments`, `/materials`, `/learning-videos`, `/timetable-slots`, `/my-submissions`; retained public: `/api/v1/schools/{id}/export` | internal 200; public API `*` 404, export 200 |
| `communication` (internal only; public blocked) | `/api/v1/rooms`, `/api/v1/search`; retained public: `/api/v1/rooms/{id}/attachments` | internal 200; public API 404; attachment upload retained |
| `messaging` (internal only; public blocked) | `/api/v1/notifications`, `/notifications/unread-count`, `/announcements` | internal 200; public 404 |
| `finance` (internal only; webhook retained) | `/api/v1/finance/bill-types`, `/bills`, `/payments`, `/my-bills`, `/summary`, `/gateway/settings`; public `POST /webhooks/midtrans/demo` | internal 200; public API 404; webhook 400/404 (bad signature/transaksi tidak ada) |
| `cbt` (internal only; public blocked) | `/api/v1/cbt/config/defaults`, `/exams`, create/question/publish | internal 200/201; public 404 |
| `media` | public retained `/uploads/*`, `/videos`, `/videos/{id}/retry`, `/media/object/*`, `/media/t/*`, `/api/v1/media/speech/transcribe`, `/attendance/voice`; internal `/api/v1/media/videos` | public retained 200/401/404; list REST public 404; internal 200 |
| `asset` | public retained `POST /api/v1/assets`, `GET /api/v1/assets/{code}/content`; internal metadata/compress | upload 201, content 200; metadata/compress public 404; internal metadata 200 |

Public surface Phase 6: hanya GraphQL + media/upload/asset-content/export/webhook/SSE/docs;
seluruh REST layanan lain (`/api/v1/*`) di-rewrite ke 404 oleh `service_rest_guard`.
Validator juga menjalankan dual-run compare (GraphQL legacy vs service internal) untuk
`me`, academic context timezone, finance summary, dan CBT defaults.

## Smoke test lintas service (contoh payload)

1. **Login (auth, internal)** — `POST http://127.0.0.1:8102/api/v1/auth/login`
   ```json
   { "tenant": "demo", "identifier": "owner@demo.sch.id", "password": "demo-password", "role": "owner" }
   ```
   Token Hydra opaque dipakai ke seluruh service; service memverifikasi internal via
   `POST http://auth:8102/api/v1/auth/introspect`. Kedua endpoint tidak diekspos
   lewat gateway publik (`/api/v1/auth/login|me|introspect` → 404).

2. **RBAC (access → auth sync, internal)** — assign/check lewat `http://127.0.0.1:8111`:
   ```json
   POST /api/v1/access/roles/assign
   { "user_id": "00000000-0000-0000-0000-000000000109", "role": "teacher" }

   GET /api/v1/access/permissions/check?user_id=00000000-0000-0000-0000-000000000109&action=class.manage
   → { "allowed": true, "reason": null, "missing": [] }
   ```
   Student ditolak (`allowed: false`). Assign `teacher` ke student lalu login ulang
   membuktikan access memanggil `POST /api/v1/auth/internal/roles/sync` ke auth.

3. **Platform** — `POST /api/v1/schools`
   ```json
   { "name": "SMA Gateway 1a2b3c", "code": "GW-1A2B3C", "education_level": "SMA" }
   ```
   Respons 201 + `id` dipakai untuk academic/finance.

4. **Academic → Platform** — `POST /api/v1/classes` dengan
   `homeroom_teacher_id: 00000000-0000-0000-0000-000000000109`; `GET /api/v1/classes/{id}`
   menampilkan `homeroom_teacher_name: "Demo teacher"` (hasil panggilan academic → platform).

5. **Finance** — snake_case:
   ```json
   POST /api/v1/finance/bill-types
   { "school_id": "<schoolId>", "code": "SPP-XXXX", "name": "SPP Bulanan",
     "default_amount": 150000, "frequency": "monthly" }
   ```

6. **Asset & Communication → Asset gRPC & Meilisearch**
   - Public retained: `POST /api/v1/assets` multipart `file=png` → `201 { "code": "AST-..." }`
   - Internal communication (`:8106`): `POST /api/v1/rooms` group → `POST /api/v1/rooms/{id}/messages`
   - Public retained attachment upload: `POST /api/v1/rooms/{id}/attachments` multipart → `{ "code": "AST-..." }`
     (communication memanggil Asset gRPC `UploadAsset`/`GetAsset`)
   - Internal communication: `POST /api/v1/rooms/{id}/messages` dengan `attachments: [{"code":"AST-..."}]`
   - Internal communication: `GET /api/v1/search?q=...` menemukan pesan (Meilisearch terindeks).

7. **Messaging (internal `:8107`)** — `POST /api/v1/notifications` lalu `GET /api/v1/notifications` memuat notifikasi baru.

8. **Media** — `POST /uploads/avatar` memakai key `dataUrl` (camelCase):
   ```json
   { "dataUrl": "data:image/png;base64,iVBORw0KGgo..." }
   ```
   `GET /media/object/<key>` lewat gateway mengembalikan byte PNG yang sama.
   Speech: `POST /api/v1/media/speech/transcribe` dengan body audio mentah
   `Content-Type: audio/wav` (bukan JSON `audio_base64`) → `{ "provider": "stub", "text": "semua hadir" }`.

9. **CBT → Messaging (internal `:8109`)** — `POST /api/v1/cbt/exams` → `/questions` → `/publish`;
   student yang terdaftar menerima notifikasi `category: "exam"` di messaging
   dengan `link: "/exams/<examId>"`.

10. **Backend GraphQL** — `POST /graphql` `authLogin` (subdomain `demo`,
    `owner@demo.sch.id`) → token legacy → `me` + `schools` 200. Also verifies the
    Phase 4 academic read contract (`academicContext`, `classes`, `subjects`,
    `assessments`, `reportCards`, `assignments`, `materials`) and Phase 5
    contract (`notifications`, `announcements`, `billTypes`, `financeSummary`,
    `exams`, `examConfigDefaults`) via the same gateway.

## Perbaikan stack yang diperlukan saat bring-up

- Dockerfile `chmod 755` untuk entrypoint di `/usr/local/bin` (sebelumnya mode host
  `771` membuat user `app` tidak bisa membaca script).
- Compose internal URL service dikunci ke DNS Compose (`http://auth:8102/...`,
  `http://asset:9103`, `http://communication-meili:7700`, `http://platform:8104`,
  `http://academic:8105`, `http://messaging:8107`) agar tidak tertimpa nilai `.env`
  `127.0.0.1` milik host dev.
- `communication`: tambah blok `search` di `configs/config.yaml`; `COMM_HTTP_ADDR`
  harus `0.0.0.0:8106` (bukan `:8106`).
- `messaging`: tambah env introspection auth; Dockerfile CMD `/app/messaging`.
- `backend`: tambah env DB/Redis + `httpx` runtime dependency di `pyproject.toml`.
- `asset`: arahkan `ASSET_DATABASE_URL` ke Postgres host gateway (`edulink_asset` dibuat)
  dan `ASSET_S3_ENDPOINT` ke MinIO `media-minio:9000`.
- Seed platform diselaraskan dengan identitas auth (`owner@demo.sch.id` dkk) dan
  role demo di `access.user_roles` diisi (`owner/teacher/student/parent`), lalu
  backend di-seed (`seed.py`, `seed_platform.py`, `seed_tenants_catalog.py`, `seed_config.py`).

## Catatan

- Endpoint `POST /api/v1/classes/{class_id}/subjects` dengan `teacher_id` masih
  ditolak `403 teacher tidak memegang role teacher di sekolah itu` karena academic
  membaca `roles` dari `GET /api/v1/users/{id}` platform, sementara platform sudah
  menerapkan identity boundary (roles kosong; pemilik roles adalah auth/access).
  Perlu tindak lanjut kontrak academic → access (permission check) di luar validasi
  gateway ini.
- `/api/v1/me` = platform; communication `/api/v1/me` lewat alias `/api/v1/chat/me`.
