# EduLink Infrastructure

This directory holds reusable infrastructure Compose modules. Each folder owns
its service definitions, volumes, ports, and health checks.

The root `docker-compose.yml` only includes the deployable service composes:

```text
docker-compose.yml
├── backend/docker-compose.yml          # backend + backend-postgres + backend-redis
├── portal/docker-compose.yml           # portal + portal-postgres + portal-redis
├── frontend/client/docker-compose.yml  # client admin app
├── apps/gateway/docker-compose.yml     # GraphQL gateway (Cosmo Router)
└── apps/asset/docker-compose.yml       # Asset service (Rust + Rocket) + DopBase
```

Each service compose includes only the shared infra modules it consumes, and
owns its own data stores. There is no shared PostgreSQL or Redis module.

## Layout

```text
infra/
├── README.md
├── dopbase/docker-compose.yml           # Development secret manager (core)
├── openobserve/docker-compose.yml       # Logs/metrics/traces UI + dashboard init
├── otel-collector/docker-compose.yml    # OpenTelemetry pipeline
├── hydra/docker-compose.yml             # Ory Hydra SSO + Hydra DB
├── temporal/docker-compose.yml          # Temporal server, UI, worker, Temporal DB
└── tolgee/docker-compose.yml            # Translation management + Tolgee DB + seed init

backend/docker-compose.yml               # Backend app + backend-postgres + backend-redis
portal/docker-compose.yml                # Portal app + portal-postgres + portal-redis
frontend/client/docker-compose.yml       # Client admin app
apps/gateway/docker-compose.yml          # Cosmo Router GraphQL gateway
apps/asset/docker-compose.yml            # Asset service (Rust + Rocket) + DopBase
```

## Shared Modules per Service

Shared infrastructure used across services is included from each consuming
service's compose file:

| Service compose | Included infra modules |
|---|---|
| `backend/docker-compose.yml` | `dopbase`, `hydra`, `openobserve`, `otel-collector` |
| `portal/docker-compose.yml` | `dopbase`, `temporal`, `openobserve`, `otel-collector` |
| `frontend/client/docker-compose.yml` | `dopbase`, `hydra`, `tolgee`, `openobserve`, `otel-collector` |
| `apps/auth/docker-compose.yml` | `dopbase`, `hydra` + own `auth-postgres` (profile `sso`) |
| `apps/gateway/docker-compose.yml` | self-contained `cosmo-router` service (profile `gateway`) |
| `apps/asset/docker-compose.yml` | `dopbase` |

Compose deduplicates repeated includes, so a shared module can be included by
several service composes without creating duplicate containers.

## Dynamic Toggles (Profiles)

Optional infrastructure is disabled by default and enabled through Docker Compose
profiles. Set `COMPOSE_PROFILES` in `.env` or pass `--profile` on the command line.

| Profile | Services enabled | Purpose |
|---|---|---|
| *(none)* | `backend`, `backend-postgres`, `backend-redis`, `portal`, `portal-postgres`, `portal-redis`, `client`, `dopbase` | Core local development stack |
| `observability` | `openobserve`, `openobserve-init`, `otel-collector` | Logs, metrics, traces |
| `sso` | `hydra-db`, `hydra`, `auth`, `auth-postgres` | Ory Hydra SSO + auth service |
| `gateway` | `cosmo-router` | GraphQL gateway |
| `workflow` | `temporal-postgres`, `temporal`, `temporal-ui`, `temporal-worker` | Temporal workflows for portal provisioning |
| `translation` | `tolgee-postgres`, `tolgee`, `tolgee-init` | Translation management tooling |

Examples:

```bash
# Core stack only
docker compose up -d

# Enable selected toggles from the shell
COMPOSE_PROFILES=observability,sso docker compose up -d

# Enable all optional infrastructure
COMPOSE_PROFILES=observability,sso,gateway,workflow,translation docker compose up -d

# Or persist toggles in .env (see .env.example)
# COMPOSE_PROFILES=observability,sso

# Using Makefile
make docker-up PROFILES=observability,sso
```

## Services

| Folder | Services | Host port(s) | Profile | Notes |
|---|---|---:|---|---|
| `dopbase` | `dopbase` | `127.0.0.1:8840` | core | Development secret manager; network alias `dopbase.local` |
| `openobserve` | `openobserve`, `openobserve-init` | `5080` | `observability` | Init applies dashboards from `observability/dashboards/` |
| `otel-collector` | `otel-collector` | internal | `observability` | Config from `observability/otel-collector.yml` |
| `hydra` | `hydra-db`, `hydra` | `4444`, `127.0.0.1:4445` | `sso` | Admin API stays loopback/internal only |
| `temporal` | `temporal-postgres`, `temporal`, `temporal-ui`, `temporal-worker` | `7233`, `8083` | `workflow` | Worker uses `portal/Dockerfile` and the portal database |
| `tolgee` | `tolgee-postgres`, `tolgee`, `tolgee-init` | `8085` | `translation` | Own PostgreSQL instance; init seeds dictionaries from frontend apps |

Application service data stores live in their service compose:

| Compose file | Services | Host port(s) | Notes |
|---|---|---:|---|
| `backend/docker-compose.yml` | `backend`, `backend-postgres`, `backend-redis` | `8101`, `5435`, `6380` | PostgreSQL holds `edulink_tenant` and `edulink_platform`; Redis for cache/rate limit/chat broker |
| `portal/docker-compose.yml` | `portal`, `portal-postgres`, `portal-redis` | `4324`, `5436`, `6381` | PostgreSQL holds `edulink_platform`; Redis prepared for portal cache/queue/session drivers |
| `frontend/client/docker-compose.yml` | `client` | `4323` | SSR admin panel |
| `apps/auth/docker-compose.yml` | `auth`, `auth-postgres` | `8102`, `5437` | Profile `sso`; Hydra SSO login/logout/refresh; own `edulink_auth` DB |
| `apps/gateway/docker-compose.yml` | `cosmo-router` | `3002` | GraphQL gateway, mounted config from `apps/gateway/` |
| `apps/asset/docker-compose.yml` | `asset` | `8103` | Media asset service (Rust + Rocket); loads secrets via DopBase env `edulink-asset/development` |

The backend PostgreSQL and Redis containers keep the Compose network aliases
`postgres` and `redis` so existing DopBase secrets and the OTel collector config
continue to resolve them.

## Running

```bash
# Full core stack from the repository root
docker compose up -d

# Include selected profiles
COMPOSE_PROFILES=observability,sso docker compose up -d

# Inspect one infrastructure module directly (config only)
docker compose -f infra/tolgee/docker-compose.yml config

# Inspect the composed stack
docker compose config --quiet
COMPOSE_PROFILES=observability,sso,gateway,workflow,translation docker compose config --quiet
```

Compose resolves relative paths inside each module against that module's folder,
so `../../observability/...` in `infra/*` points to the root `observability/`
directory, and `../db/init` in `backend/docker-compose.yml` points to the
repository root `db/init/`.

## Configuration outside `infra/`

These files are still the active source of truth and are referenced by the
service modules:

| Area | Path |
|---|---|
| Backend compose/config | `backend/docker-compose.yml`, `backend/Dockerfile`, `backend/docker-entrypoint.sh` |
| Portal compose/config | `portal/docker-compose.yml`, `portal/Dockerfile` |
| Client compose/config | `frontend/client/docker-compose.yml`, `frontend/client/Dockerfile` |
| Gateway compose/config | `apps/gateway/docker-compose.yml`, `apps/gateway/config.yaml`, `apps/gateway/router.json` |
| Database bootstrap | `db/init/01-create-databases.sql`, `02-create-roles.sql`, `03-tolgee.sql` |
| RLS bootstrap | `db/bootstrap/rls.sql`, `db/bootstrap/rls_smoke.sql` |
| OpenTelemetry pipeline | `observability/otel-collector.yml` |
| OpenObserve provisioning | `observability/provision-openobserve.py` |
| OpenObserve dashboards | `observability/dashboards/{app,database,infra}/*.json` |
| Infra report | `scripts/infra_report.py` |
| Environment template | `.env.example` and per-app `.env.example` files |

Runtime secrets are loaded through DopBase environments
(`edulink-backend/development`, `edulink-client/development`,
`edulink-portal/development`); runner tokens live in the untracked root `.env`.

## Observability pipeline

```text
backend structlog JSON -> OTel LoggerProvider -> OTLP -> otel-collector -> OpenObserve
portal/worker stdout JSON -> otel-collector -> OpenObserve
infrastructure (backend PostgreSQL/Redis, etc.) -> collector receiver -> OpenObserve
```

`otel-collector` currently reads its authorization header from the development
value in `observability/otel-collector.yml`; migrate that value to the secret
manager for non-development environments.

## Verification

```bash
docker compose config --quiet
COMPOSE_PROFILES=observability,sso,gateway,workflow,translation docker compose config --quiet
docker compose config --services | sort
COMPOSE_PROFILES=observability,sso,gateway,workflow,translation docker compose config --services | sort
```
