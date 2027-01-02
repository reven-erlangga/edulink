# EduLink Infrastructure

This directory holds reusable infrastructure Compose modules. Each folder owns
its service definitions, volumes, ports, and health checks.

The root `docker-compose.yml` only includes the deployable service composes:

```text
docker-compose.yml
├── backend/docker-compose.yml          # backend + backend-postgres + backend-redis
├── portal/docker-compose.yml           # portal + portal-postgres + portal-redis
├── frontend/client/docker-compose.yml  # client admin app
├── infra/pingap/docker-compose.yml      # Pingap API gateway (profile gateway)
├── apps/auth/docker-compose.yml        # Go Kratos auth service (profile sso)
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
├── fluent-bit/
│   ├── docker-compose.yml               # Auth audit JSONL -> OpenObserve log shipper
│   └── fluent-bit.conf                  # Tail auth audit JSONL, HTTP output to OpenObserve
├── hydra/docker-compose.yml             # Ory Hydra SSO + Hydra DB
├── temporal/docker-compose.yml          # Temporal server, UI, worker, Temporal DB
├── tolgee/docker-compose.yml            # Translation management + Tolgee DB + seed init
├── reportportal/docker-compose.yml      # Self-hosted ReportPortal test reporting
└── pingap/
    ├── docker-compose.yml               # Pingap API gateway (profile gateway)
    └── conf/                            # Pingap TOML config: basic, servers, locations, upstreams

backend/docker-compose.yml               # Backend app + backend-postgres + backend-redis
portal/docker-compose.yml                # Portal app + portal-postgres + portal-redis
frontend/client/docker-compose.yml       # Client admin app
apps/auth/docker-compose.yml             # Go Kratos auth service (profile sso)
apps/asset/docker-compose.yml            # Asset service (Rust + Rocket) + DopBase
```

## Shared Modules per Service

Shared infrastructure used across services is included from each consuming
service's compose file:

| Service compose | Included infra modules |
|---|---|
| `backend/docker-compose.yml` | `dopbase`, `hydra`, `openobserve`, `otel-collector`, `reportportal` |
| `portal/docker-compose.yml` | `dopbase`, `temporal`, `openobserve`, `otel-collector`, `reportportal` |
| `frontend/client/docker-compose.yml` | `dopbase`, `hydra`, `tolgee`, `openobserve`, `otel-collector`, `reportportal` |
| `apps/auth/docker-compose.yml` | `dopbase`, `hydra`, `plunk`, `openobserve`, `fluent-bit`, `reportportal` + own `auth-postgres` (profile `sso`) |
| `infra/pingap/docker-compose.yml` | self-contained `pingap` gateway service (profile `gateway`) |
| `apps/asset/docker-compose.yml` | `dopbase` |

Compose deduplicates repeated includes, so a shared module can be included by
several service composes without creating duplicate containers.

## Dynamic Toggles (Profiles)

Optional infrastructure is disabled by default and enabled through Docker Compose
profiles. Set `COMPOSE_PROFILES` in `.env` or pass `--profile` on the command line.

| Profile | Services enabled | Purpose |
|---|---|---|
| *(none)* | `backend`, `backend-postgres`, `backend-redis`, `portal`, `portal-postgres`, `portal-redis`, `client`, `dopbase` | Core local development stack |
| `observability` | `openobserve`, `openobserve-init`, `otel-collector`, `fluent-bit` | Logs, metrics, traces, auth audit shipper |
| `sso` | `hydra-db`, `hydra-migrate`, `hydra`, `auth`, `auth-postgres` | Ory Hydra SSO + auth service |
| `gateway` | `pingap` | API gateway (REST, GraphQL, WebSocket) in `infra/pingap/` |
| `workflow` | `temporal-postgres`, `temporal`, `temporal-ui`, `temporal-worker` | Temporal workflows for portal provisioning |
| `translation` | `tolgee-postgres`, `tolgee`, `tolgee-init` | Translation management tooling |
| `reporting` | `rp-gateway`, `rp-postgres`, `rp-rabbitmq`, `rp-migrations`, `rp-index`, `rp-ui`, `rp-api`, `rp-uat`, `rp-jobs` | Self-hosted ReportPortal test reporting |
| `email` | `plunk-postgres`, `plunk-redis`, `plunk-ses-mock`, `plunk-mailpit`, `plunk`, `plunk-seed` | Self-hosted Plunk transactional email + local SES mock + Mailpit |

Examples:

```bash
# Core stack only
docker compose up -d

# Enable selected toggles from the shell
COMPOSE_PROFILES=observability,sso docker compose up -d

# Enable all optional infrastructure
COMPOSE_PROFILES=observability,sso,gateway,workflow,translation,reporting,email docker compose up -d

# Or persist toggles in .env (see .env.example)
# COMPOSE_PROFILES=observability,sso
# COMPOSE_PROFILES=sso,email  # auth + Plunk email delivery stack

# Using Makefile
make docker-up PROFILES=observability,sso
```

## Services

| Folder | Services | Host port(s) | Profile | Notes |
|---|---|---:|---|---|
| `dopbase` | `dopbase` | `127.0.0.1:8840` | core | Development secret manager; network alias `dopbase.local` |
| `openobserve` | `openobserve`, `openobserve-init` | `5080` | `observability` | Init applies dashboards from `observability/dashboards/` |
| `otel-collector` | `otel-collector` | internal | `observability` | Config from `observability/otel-collector.yml` |
| `fluent-bit` | `fluent-bit` | internal HTTP `2020` | `observability` | Tails shared `edulink-auth-audit-logs` volume (`/var/log/edulink/auth-audit.log`) and ships `login.success`, `login.failed`, `logout` audit records (with client IP) to OpenObserve stream `auth_audit` |
| `hydra` | `hydra-db`, `hydra-migrate`, `hydra` | `4444`, `127.0.0.1:4445` | `sso` | Admin API stays loopback/internal only |
| `temporal` | `temporal-postgres`, `temporal`, `temporal-ui`, `temporal-worker` | `7233`, `8083` | `workflow` | Worker uses `portal/Dockerfile` and the portal database |
| `tolgee` | `tolgee-postgres`, `tolgee`, `tolgee-init` | `8085` | `translation` | Own PostgreSQL instance; init seeds dictionaries from frontend apps |
| `reportportal` | `rp-gateway`, `rp-postgres`, `rp-rabbitmq`, `rp-migrations`, `rp-index`, `rp-ui`, `rp-api`, `rp-uat`, `rp-jobs` | `8090`, `127.0.0.1:8091` | `reporting` | Self-hosted ReportPortal core (analyzer/OpenSearch omitted); default login `default/1q2w3e` |
| `plunk` | `plunk-postgres`, `plunk-redis`, `plunk-ses-mock`, `plunk-mailpit`, `plunk`, `plunk-seed` | `8092`, `127.0.0.1:8026` | `email` | Self-hosted Plunk 0.21.0 + SES mock + Mailpit; seeded admin `admin@edulink.local` / `edulink-plunk-dev`; see `infra/plunk/README.md` |
| `pingap` | `pingap` | `3002`, `127.0.0.1:3018` | `gateway` | Pingap 0.19.0 API gateway; admin UI/API loopback-only; config mounted from `infra/pingap/conf/` |

### Pingap API gateway

`infra/pingap` is the single public entrypoint for the backend and all
`apps/*` microservices. Configuration lives in plain TOML data files:

| File | Purpose |
|---|---|
| `conf/basic.toml` | Process name, log level, worker threads |
| `conf/servers.toml` | Public listener `0.0.0.0:3002` and its location list |
| `conf/upstreams.toml` | Docker service upstreams + HTTP `/healthz` checks |
| `conf/locations.toml` | REST, GraphQL, SSE and WebSocket routing table, rewrites and overlap precedence |

Routing highlights:

- backend fallback `/` (weight 1) serves `/graphql`, `/admin/graphql`,
  `/events/chat`, `/telemetry/client-error`, `/healthz`, `/readyz` and any
  remaining legacy backend route.
- platform and communication keep their native routes and also accept
  `/api/v1/platform/*` and `/api/v1/chat/*` aliases (rewritten to `/api/v1/*`).
- academic owns `/api/v1/classes` and wins the overlapping
  `/api/v1/students/{id}/analytics`, `/api/v1/students/{id}/assignments` and
  `/api/v1/schools/{id}/export` endpoints via weighted regex locations.
- direct `/api/v1/me` goes to platform; communication `/api/v1/me` is reachable
  via `/api/v1/chat/me`.
- `h1_upgrade = "websocket_only"` on every upstream so WebSocket upgrades pass
  through Pingap; no read/write timeout is forced so SSE, WebSocket and large
  media transfers are not cut off.

Enable the gateway together with all microservice profiles:

```bash
COMPOSE_PROFILES=gateway,sso,access,platform,academic,communication,messaging,finance,cbt,media \
  docker compose up -d
```

Admin UI/API is bound to `127.0.0.1:3018` (credentials from `PINGAP_ADMIN_USER`
/ `PINGAP_ADMIN_PASSWORD`, defaults in `.env.example`). Validate the
configuration without starting the server:

```bash
docker run --rm \
  -v "$PWD/infra/pingap/conf:/opt/pingap/conf:ro" \
  -e PINGAP_CONF=/opt/pingap/conf \
  vicanso/pingap:0.19.0 -t --strict
```

Application service data stores live in their service compose:

| Compose file | Services | Host port(s) | Notes |
|---|---|---:|---|
| `backend/docker-compose.yml` | `backend`, `backend-postgres`, `backend-redis` | `8101`, `5435`, `6380` | PostgreSQL holds `edulink_tenant` and `edulink_platform`; Redis for cache/rate limit/chat broker |
| `portal/docker-compose.yml` | `portal`, `portal-postgres`, `portal-redis` | `4324`, `5436`, `6381` | PostgreSQL holds `edulink_platform`; Redis prepared for portal cache/queue/session drivers |
| `frontend/client/docker-compose.yml` | `client` | `4323` | SSR admin panel |
| `apps/auth/docker-compose.yml` | `auth`, `auth-postgres` | `8102`, `5437` | Profile `sso`; Hydra SSO login/logout/refresh + forgot/reset password via Plunk (profile `email`); own `edulink_auth` DB |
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
COMPOSE_PROFILES=observability,sso,gateway,workflow,translation,reporting,email docker compose config --quiet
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
| Gateway compose/config | `infra/pingap/docker-compose.yml`, `infra/pingap/conf/` |
| Auth compose/config | `apps/auth/docker-compose.yml`, `apps/auth/configs/config.yaml` |
| Plunk compose | `infra/plunk/docker-compose.yml`, `infra/plunk/seed/seed.sql`, `infra/plunk/ses-mock/mock_ses.py` |
| ReportPortal compose | `infra/reportportal/docker-compose.yml` |
| Database bootstrap | `db/init/01-create-databases.sql`, `02-create-roles.sql`, `03-tolgee.sql` |
| RLS bootstrap | `db/bootstrap/rls.sql`, `db/bootstrap/rls_smoke.sql` |
| OpenTelemetry pipeline | `observability/otel-collector.yml` |
| OpenObserve provisioning | `observability/provision-openobserve.py` |
| OpenObserve dashboards | `observability/dashboards/{app,database,infra}/*.json` |
| Infra report | `scripts/infra_report.py` |
| ReportPortal runners | `scripts/reportportal/` |
| Environment template | `.env.example` and per-app `.env.example` files |

Runtime secrets are loaded through DopBase environments
(`edulink-backend/development`, `edulink-client/development`,
`edulink-portal/development`); runner tokens live in the untracked root `.env`.

## Observability pipeline

```text
backend structlog JSON -> OTel LoggerProvider -> OTLP -> otel-collector -> OpenObserve
portal/worker stdout JSON -> otel-collector -> OpenObserve
infrastructure (backend PostgreSQL/Redis, etc.) -> collector receiver -> OpenObserve
apps/auth audit JSONL -> shared volume edulink-auth-audit-logs -> fluent-bit (tail) -> HTTP -> OpenObserve auth_audit
```

Enable the auth audit pipeline with `COMPOSE_PROFILES=sso,observability` (OpenObserve and
Fluent Bit are both in the `observability` profile; auth writes `/var/log/edulink/auth-audit.log`
inside the shared named volume `edulink-auth-audit-logs`). Verify records in OpenObserve
stream `auth_audit` (`POST /api/default/_search` with SQL `SELECT * FROM auth_audit WHERE ip = ...`).

`otel-collector` currently reads its authorization header from the development
value in `observability/otel-collector.yml`; migrate that value to the secret
manager for non-development environments.

## Verification

```bash
docker compose config --quiet
COMPOSE_PROFILES=observability,sso,gateway,workflow,translation,reporting,email docker compose config --quiet
docker compose config --services | sort
COMPOSE_PROFILES=observability,sso,gateway,workflow,translation,reporting,email docker compose config --services | sort
```
