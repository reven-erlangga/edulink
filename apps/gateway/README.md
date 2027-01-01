# G0 · GraphQL Gateway

## Purpose

Single public entrypoint for the new service architecture while preserving the
existing GraphQL contract.

## Boundaries

**In scope**

- Expose `/graphql` and `/admin/graphql`
- Compose tenant and platform schemas
- Forward auth token, tenant context, request ID, tracing headers
- Enforce query depth, alias, token, CORS, and rate limits
- Route requests during strangler migration

**Out of scope**

- Business logic
- Direct database access
- Session storage
- Permission decisions beyond forwarding auth context

## Data Ownership

None. The gateway stores no business data.

## Dependencies

- S1 for auth verification and permission context
- S6 for platform tenant resolution
- S2-S5 for domain subgraphs

## Implementation

Uses **Cosmo Router** (`ghcr.io/wundergraph/cosmo/router:0.389.0`, Apache-2.0)
with a static execution config so it can run locally without a Cosmo control
plane.

Current install:

- Tenant supergraph: `http://localhost:3002/graphql`
- GraphQL Playground: `http://localhost:3002/`
- Health: `http://localhost:3002/health` and `http://localhost:3002/health/ready`
- Tenant subgraph during migration: `http://backend:8100/graphql`

Platform `/admin/graphql` remains served directly by the backend until S6 is
extracted and a separate platform router config is added. Tenant and platform
graphs must stay isolated.

### Files

```text
apps/gateway/
├── docker-compose.yml   # Cosmo Router service (profile gateway)
├── config.yaml          # Router runtime config (listen, headers, error propagation)
├── router.json          # Generated static execution config
├── compose.yaml         # wgc composition input
└── schemas/
    └── tenant.graphql   # Tenant subgraph SDL exported from the current backend
```

### Run

Enable the `gateway` profile toggle:

```bash
# From repo root
COMPOSE_PROFILES=gateway docker compose up -d
# or
docker compose --profile gateway up -d
curl http://localhost:3002/health
curl http://localhost:3002/health/ready
```

Point a client at the gateway by setting its GraphQL URL to
`http://cosmo-router:3002/graphql` (inside compose) or
`http://localhost:3002/graphql` (from the host).

### Regenerate the execution config

Whenever the tenant schema or subgraph routing changes:

```bash
# Export the current tenant SDL from backend/app/api/graphql/tenant.py
cd backend
../.venv/bin/python - <<'PY'
from pathlib import Path
from app.api.graphql.tenant import _schema
Path("../apps/gateway/schemas/tenant.graphql").write_text(str(_schema) + "\n")
PY
cd ..

# Compose the supergraph into the static router execution config
npx -y wgc@0.137.2 router compose \
  -i apps/gateway/compose.yaml \
  -o apps/gateway/router.json
```

Restart the router after replacing `router.json`; static execution config is
loaded at startup.

### Settings Notes

- Header propagation is explicit: `Authorization`, `X-Tenant-Host`,
  `X-Request-ID`, `X-Forwarded-*`, and `User-Agent`.
- Subgraph error propagation uses `pass-through` so the existing frontend keeps
  receiving backend error `extensions.code` values.
- Introspection and Playground are enabled for local development. Disable both
  for production via environment-specific config or Cosmo control plane config.
- No `GRAPH_API_TOKEN` is set because the router uses the static execution
  config; Cosmo Cloud telemetry features remain disabled.

## Source

New service; no current monolith module.
