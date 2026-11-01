# backend — FastAPI + Strawberry GraphQL

**Fase 0 fisi selesai — 2026-10-30.** 1 service FastAPI dengan 2 endpoint GraphQL dan
2 database fisik (plans/03 §3.3.1).

Struktur (plans/03 §3.2):

```
backend/
├── app/
│   ├── main.py               # FastAPI: /graphql, /admin/graphql, /healthz, /readyz
│   ├── core/
│   │   ├── config.py         # settings (EDULINK_* env; default → layanan EnvKit)
│   │   ├── permissions.py    # RBAC matrix enum + default (sumber: plans/08 §8.5, plans/21)
│   │   └── rbac.py           # Context + invariant delegasi D1–D6 (plans/21 §21.3)
│   ├── db/{base,session}.py  # DeclarativeBase + TimestampMixin; 2 engine/pool
│   ├── services/
│   │   ├── config.py         # resolution engine (plans/17 §17.2) platform→plan→org→school
│   │   ├── config_repo.py    # SqlConfigRepo + seed helpers (tenant DB)
│   │   ├── auth.py           # JWT auth: login/refresh-rotate/reuse-detection/logout (F1)
│   │   └── scope.py          # compute_access() + pinned_session (RLS set_config) (F1)
│   └── domains/
│       ├── tenant/           # organizations, schools, users, user_roles, config_engine
│       │                     #  → edulink_tenant (RLS)
│       └── platform/         # platform_users, platform_audit_logs, plans, product_events
│                             #  → edulink_platform
├── api/graphql/
│   ├── tenant.py             # auth + me + schools + createSchool + assignRole/unassignRole
│   ├── platform.py           # platformLogin + createOrganization (guard superadmin)
│   └── guards.py             # require_permission → GraphQLError w/ extensions.code
├── migrations/
│   ├── alembic-tenant.ini    → tenant/env.py + versions/     (version_table: alembic_tenant)
│   └── alembic-platform.ini  → platform/env.py + versions/   (version_table: alembic_platform)
├── scripts/{db_init,seed,seed_config}.py
└── tests/                    # matrix RBAC + delegasi (pure) + config engine + isolasi RLS (DB)
```

## Stack (plans/03 §3.3)

- FastAPI + Strawberry GraphQL · SQLAlchemy 2.0 + Alembic · PostgreSQL (2 database)
- `edulink_tenant` → role app `edulink_api` (RLS), migrasi jalan sebagai `edulink`
- `edulink_platform` → role app `edulink_portal`

## Menjalankan (dev memakai layanan **EnvKit** — bukan docker images)

EnvKit menyediakan: postgres :5432 · redis :6379 · mailpit :8025. (minio **tidak ada
di EnvKit** — object storage tunda ke Fase 2.) `docker-compose.yml` disimpan untuk
dockerization di kemudian hari (port beda: 5435/6380).

```bash
make up          # db-init (idempotent, via psycopg) + migrate + seed-config + seed
make template    # (re)create edulink_tenant_template utk provisioning per-org DB (plans/22)
make test        # pytest unit (tanpa DB)
make db-test     # pytest isolasi RLS level DB (EDULINK_DB_TESTS=1, butuh EnvKit postgres)
make dev         # uvicorn :8100 → /docs, /graphql, /admin/graphql
```

`.env` opsional — contoh lihat `.env.example` (semua URL EnvKit).

## Catatan penting

- **Dev tanpa docker images — layanan EnvKit**: postgres :5432 · redis :6379 · mailpit
  :8025 (minio belum tersedia; object storage tunda ke Fase 2). `make db-init` portabel
  (psycopg, tak butuh psql binary) → jalan di EnvKit native maupun docker ke depan.
- RLS **sudah aktif**: organizations/schools/users/user_roles/config_overrides/
  organization_settings; runtime tanpa context = 0 row; fake org = 0 row (test T1/T7 hijau).
- Kedua database: `edulink_tenant` + `edulink_platform` — role app `edulink_api`
  (RLS) / `edulink_portal`, migrasi sebagai owner postgres. `make migrate-target` di 03 §3.3.1.
- Context GraphQL wajib me-resolve organization dari subdomain/JWT — tak pernah
  argumen client (plans/08 §8.1). Next Fase 1: auth JWT, guards `@permission()`,
  `accessible_school_ids` per request + `SET LOCAL`/set_config.
- Config engine **sudah ada**: `app/services/config.py` resolves
  platform→plan→org→school→…, validator tipe, valid key-check,
  `SqlConfigRepo` via SQL mentah (RLS applied); seed 20 key `scripts/seed_config.py`.
- Angka bisnis TIDAK di-hardcode — `resolve(ctx, key)`. RBAC `it_allowlist`
  masih konstanta (`permissions.py`) — pindah ke config_service di Fase 1 (job list).
- Level role ditentukan `school_id` NULL/NOT NULL; string `admin` legal di 2 level
  (org-admin vs school-admin) — sudah ditangani rbac.py + CHECK constraint DB.
- plans (billing tier) ada di DB `edulink_platform`; seed basic/standard/premium/enterprise.
