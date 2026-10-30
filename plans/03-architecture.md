# 03 · Arsitektur Sistem

## 3.1 High-Level Diagram

```
                      Internet
                          │
        ┌─────────────────┼──────────────────┐
        ▼                 ▼                  ▼
  sekolaku.edulink.id  akun.smp1.id     admin.edulink.id
  ┌──────────────┐   ┌──────────────┐  ┌──────────────┐
  │ CLIENT APP   │   │ CLIENT APP   │  │  ADMIN APP   │
  │ (Astro SSR)  │   │ (Astro SSR)  │  │ (Astro SSR)  │
  └──────┬───────┘   └──────┬───────┘  └──────┬───────┘
         │  server-side     │                 │
         └────────┬─────────┘                 │
                  ▼                           │
        ┌──────────────────┐                  │
        │   FASTAPI API    │◄─────────────────┘
        │ Strawberry+GraphQL│      (endpoint terpisah /admin-graphql
        └────────┬─────────┘        atau scope khusus)
                 │
     ┌───────────┼─────────────┐
     ▼           ▼             ▼
 PostgreSQL   Redis        Object storage
 (2 database, (cache/rate/ (S3/MinIO:
  §3.3.1:      queue)       foto, rapor, tugas)
  edulink_tenant,
  edulink_platform)
```

Catatan penting:
- **Dua entrypoint GraphQL pada backend yang sama** (bukan dua service):
  - `/graphql` — untuk Client App. Context: organization + school + user.
  - `/admin/graphql` — untuk Portal App. Context: platform staff. Lintas organization secara eksplisit.
- Client App melakukan **server-side rendering** dan memanggil GraphQL **dari server** (server-to-server, lewat Docker network / localhost) agar token tidak pernah turun ke browser. Data statis tetap astro.
- Admin App juga Astro SSR dengan pola yang sama.

## 3.2 Monorepo Layout

> **Revisi 2026-10** — struktur root disederhanakan: `client/`, `portal/`, `backend/`, `plans/`.
> Tidak ada lagi `apps/` atau `packages/`. Design system ada di dalam masing-masing app
> (`<app>/src/ui/`) — memang ada duplikasi token antara client & portal, tapi itu disengaja:
> portal **tidak** mengimpor kode dari client, jadi kedua app benar-benar terpisah.

```
edulink/
├── client/                 # Astro SSR — aplikasi sekolah (tenant subdomain) · port 4321
│   ├── src/
│   │   ├── pages/          # routes
│   │   ├── layouts/        # wrapper layout spesifik app
│   │   ├── components/
│   │   │   ├── molecules/  # menyusun atoms, state UI lokal
│   │   │   └── organisms/  # region fitur (boleh fetch data)
│   │   ├── lib/            # graphql client, auth, tenancy, offline queue
│   │   ├── ui/             # design system: atoms/, molecules/, templates/, tokens.css
│   │   ├── middleware.ts   # organization resolution dari subdomain (server-side)
│   │   └── pages/
│   ├── astro.config.mjs
│   ├── svelte.config.js
│   └── codegen.ts          # typed GraphQL client (codegen)
├── portal/                 # Astro SSR — aplikasi platform (super admin) · port 4322
│   ├── src/
│   │   ├── pages/
│   │   ├── lib/
│   │   ├── ui/             # tokens + template sendiri (TIDAK import dari client)
│   │   └── ...
│   └── astro.config.mjs
├── backend/                # FastAPI + Strawberry
│   ├── app/
│   │   ├── main.py
│   │   ├── graphql/            # strawberry schema (queries, mutations, types)
│   │   │   ├── client/         # schema untuk client app
│   │   │   │   ├── queries/  mutations/ types/ ...
│   │   │   │   └── guards.py   # auth/permission guards
│   │   │   ├── admin/          # schema khusus portal app
│   │   │   ├── common/         # pagination, dataloader, base types
│   │   │   └── context.py      # request context: db, organization, school, user, roles, scope
│   │   ├── core/               # config, security (JWT), deps
│   │   ├── db/                 # engine, base, mixins, RLS session helpers
│   │   ├── models/             # SQLAlchemy models
│   │   ├── services/           # business logic (tidak di resolvers)
│   │   └── workers/            # arq jobs (generate rapor, email)
│   ├── alembic/                # migrations
│   └── tests/
├── plans/                 # dokumentasi produk & engineering
├── docker-compose.yml
├── Makefile
└── pnpm-workspace.yaml    # packages: client, portal
```

### Path alias

Sama di `client/` dan `portal/`:

| Alias | Target |
|---|---|
| `@/` | `src/` |
| `@ui/` | `src/ui/` (design system: atoms, molecules, templates, tokens) |
| `@lib/` | `src/lib/` |
| `@components/` | `src/components/` |
| `@layouts/` | `src/layouts/` (client only) |

### Atomic Design vs lokasi folder

Atomic Design ditegakkan lewat struktur direktori:

| Layer | Lokasi | Boleh |
|---|---|---|
| Atom | `client/src/ui/atoms/` | import apa saja dari luar design system |
| Molecule | `client/src/components/molecules/` atau `client/src/ui/molecules/` | atoms |
| Organism | `client/src/components/organisms/` | atoms + molecules |
| Template | `client/src/ui/templates/` | atoms, molecules, organisms |
| Page | `client/src/pages/` | semua layer di atasnya |

Lower layer **tidak boleh** import higher layer.

## 3.3 Teknologi & Justifikasi

| Layer | Pilihan | Kenapa |
|---|---|---|
| Frontend | **Astro 7 (SSR, Node adapter)** | Halaman ±statis cepat + island interaktif; cocok dashboard read-heavy. UI interaktif (form absensi, jadwal) pakai **Svelte 5 islands**. |
| Styling | Tailwind v4, tokens per-app di `src/ui/tokens.css` | Konsistensi dalam app; duplikasi token antar app disengaja. |
| GraphQL client | `graphql-request` + **GraphQL Codegen** (client-preset) | Type-safety Astro ↔ Python. |
| API | **FastAPI + Strawberry** | Mature, ASGI, umum; Strawberry type-safe + dataloader. |
| DB | **PostgreSQL 16 — 2 database fisik** | Dua database dalam satu cluster: `edulink_tenant` (RLS multi-tenancy; jsonb; perf.) + `edulink_platform` (data internal, §3.3.1). |
| ORM | SQLAlchemy 2.0 + Alembic | Standard. |
| Auth | JWT (short access + refresh cookie), argon2 password | Stateless + rotasi. |
| Cache/queue | Redis + **Arq** (jika ringan) atau Celery | Job berat: generate rapor PDF, email massal, import Excel. |
| Storage | S3-compatible (MinIO dev, S3/R2 prod) | File siswa/tugas/rapor. |
| Deploy | VPS (pm2/systemd) atau Docker → Kubernetes saat scale | API tunggal yang di-scale untuk semua organization. |

### 3.3.1 Pemisahan Database & Backend (keputusan 2026-10-30)

**2 database fisik, 1 buah backend.**

| Database | Isi | Role DB (enforcement) |
|---|---|---|
| `edulink_tenant` | Data aplikasi sekolah/yayasan: `organizations`, `schools`, `users`, `user_roles`, `students`, `classes`, grades, bills, notifications, `audit_logs` | `edulink_api` (RLS aktif) · `edulink_api_bypass` (migrasi/Alembic saja) |
| `edulink_platform` | Data internal tim: `platform_users`, `platform_audit_logs`, `plans`, `subscriptions`, invoices, `product_events`, feature flags, monitoring | `edulink_portal` |

Konvensi penamaan: lowercase snake, prefix `edulink_`, **tanpa suffix environment** —
dev/staging/prod memakai nama database yang sama; yang membedakan host/cluster
(`db-dev`, `db-prod`) + credentials. Silo enterprise di masa depan (jika ada):
`edulink_org_<slug>` via `organizations.db_cluster` (`21` §21.8).

```
client (4321) ─────┐
                   ├──► FastAPI ──┬─ /graphql        schema tenant  ──► edulink_tenant  (edulink_api, RLS)
                   │              └─ /admin/graphql  schema platform ──► edulink_platform (edulink_portal)
portal (4322) ─────┘
```

- **Frontend: 2 aplikasi (sudah begitu)** — `client/` dan `portal/` punya authn,
  permission namespace, dan deploy cadence sendiri. Admin page tidak ditempel di
  dalam `client/`.
- **Backend: 1 service** — isolasi keamanan datang dari 4 pemisahan di atas
  (DB role, authn terpisah `users` vs `platform_users`, permission namespace
  `platform.*` vs tenant `08` §8.6, endpoint `/admin/graphql`), bukan dari jumlah
  proses. Portal memang kerap menyentuh data tenant (lifecycle org wizard `10`
  §10.2, impersonate, monitoring) — satu service menghindarkan
  cross-service call + partial failure untuk hal itu.
- Kode dipisah per modul: `app/domains/tenant/` + `app/domains/platform/`
  (schema Strawberry & pool terpisah per database) — kalau suatu saat Portal
  perlu jadi service sendiri (profil scaling beda / compliance), split bersifat
  mekanis.
- Alembic: dua branch migrasi (`alembic -c alembic-tenant.ini` dan
  `alembic-platform.ini`) karena targetnya dua database.
- Redis tidak dibagi per tenant tetap satu; namespace cache pakai prefix
  (`tenant:`, `platform:`).

## 3.4 Multi-Tenancy: 3 Lapis Pengaman (model 2-level)



> **Revisi 2026-10.** Tidak ada lagi `tenant` tunggal. Scope digantikan dua level:
> `organization` (yayasan, akun) dan `school` (data boundary). Detail produk: `01` §1.4.
> Otorisasi role 2-dimensi: `08` §8.3–§8.4.

### Lapis 1 — Context injection (app layer)

Setiap request GraphQL membangun objek `Context`:

```python
@dataclass
class Context:
    db: AsyncSession
    organization: Organization | None    # dari subdomain yayasan / JWT
    school: School | None               # sekolah aktif (jika user punya akses >1)
    user: User | None                  # dari JWT
    user_roles: list[UserRole]          # 2-dimensi (org-level & school-level)
    accessible_school_ids: set[UUID]    # dihitung SEKALI per request
    loaders: LoaderRegistry             # dataloaders
    is_platform_staff: bool             # super admin / support (Portal)
```

Semua resolver menerima `organization` & `accessible_school_ids` dari context —
**tidak pernah dari argumen user**. Otorisasi tetap di API (RLS + permission).

### Lapis 2 — Scope filter (app layer)

`accessible_school_ids` dihitung di awal request dari `user_roles`
(lihat `08` §8.4). Helper `school_query(model, ctx)` menambahkan
`.where(model.school_id.in_(ctx.accessible_school_ids))` untuk tabel school-scoped,
atau `.where(model.organization_id == ctx.organization.id)` untuk tabel org-scoped.

Dilarang `session.get()` langsung di kode school/org-scoped tanpa helper.

### Lapis 3 — PostgreSQL RLS

```sql
ALTER TABLE attendance_records ENABLE ROW LEVEL SECURITY;

CREATE POLICY school_isolation ON attendance_records
  USING (
    school_id = ANY (
      string_to_array(current_setting('app.accessible_schools'), ',')::uuid[]
    )
  );
```

Session API set per-transaksi:
```sql
SET LOCAL app.accessible_schools = '<uuid1>,<uuid2>,...';
SET LOCAL app.current_organization = '<uuid>';
```

Untuk platform staff (Portal) & migrasi: `SET LOCAL app.bypass_rls = on` via role DB khusus.
**Perhatikan:** platform staff **tidak** memakai policy di atas — mereka punya role DB
sendiri, jadi RLS tidak berlaku (dan itu memang yang diinginkan: mereka lintas organization).

## 3.5 Auth & Session Flow

```
┌────────┐   1. POST /auth/login (email, password, organization dari subdomain)
│ Astro  │ ───────────────────────────────► FastAPI
│ Server │ ◄────────────── access JWT (15 mnt) + refresh cookie httpOnly
│        │    2. Astro server simpan refresh (di sesi restore)
└────────┘    3. Setiap render: kirim GraphQL dgn Bearer access token
                    │
                    ▼
        FastAPI verifikasi JWT
          → resolve organization, user
          → load user_roles (2-dimensi)
          → hitung accessible_school_ids   ← SEKALI per request
          → SET LOCAL app.accessible_schools (untuk RLS)
          → guards per resolver
```

- **JWT hanya membawa `organization_id`** (bukan role/scope). Permission, `user_roles`, dan
  `accessible_school_ids` di-load dari DB setiap request (cache Redis per user). Ini wajib:
  kalau role ikut di JWT, revoke permission tidak berlaku sampai token expired.
- Refresh token httpOnly cookie → mitigasi XSS.
- Rate limit login per IP+email (Redis).
- Semua resolver sensitif pakai decorator `@permission("students.create")` dsb.

## 3.6 Subdomain & Custom Domain

- Wildcard DNS `*.edulink.id` → satu deploy client app.
- Middleware Astro: parse subdomain → validasi organization aktif → Organization ID diteruskan
  dari server ke API. **Jangan** percaya header dari browser (`X-Tenant` dari client
  diabaikan); organization & school selalu dari JWT/session server-side.
- Custom domain (P1): CRUD di admin app + verifikasi DNS CNAME; sert TLS otomatis (Caddy/Traefik on-demand TLS).

## 3.7 Keamanan

| Aspek | Mekanisme |
|---|---|
| AuthN | argon2id, JWT 15m + refresh rotate |
| AuthZ | RBAC permission string per resolver + RLS |
| Input validity | Pydantic + Strawberry input validation |
| Upload | whitelist MIME, batas ukuran, scan antivirus, signed URL |
| Rate limit | Redis token bucket per IP/user/organization |
| Audit | tabel `audit_logs`: actor, organization, school, action, resource, ip, ua, created_at |
| Secrets | env vars; seeder Tidak pernah commit |
| CORS | hanya origin aplikasi sendiri |
| GraphQL | depth limit, query cost limit, disable introspection di prod |
| TLS | HSTS, secure cookie |

## 3.8 Observability

- **Sentry** (backend + 2 frontend)
- **OpenTelemetry** → Grafana/Tempo (opsional)
- Structured logging (`structlog`), request-id корrelation
- Health endpoint: `/healthz`, `/readyz`

## 3.9 Testing Strategy

| Jenis | Tool | Target |
|---|---|---|
| Unit | pytest | services, helpers |
| GraphQL integration | pytest + httpx → `graphql` endpoint | mutation+query utama per modul |
| E2E | Playwright | login → alur kelas → absensi → nilai |
| Load | k6 | endpoint hot: login, dashboard, absensi |
| Security | OWASP ZAP + test antar-organization & antar-sekolah leak | blocker beta (`08` §8.9, `10` §10.10) |
