# ReportPortal (self-hosted)

Pull-only Docker Compose module for [ReportPortal](https://reportportal.io) test
reporting, enabled by the `reporting` Compose profile.

```bash
COMPOSE_PROFILES=reporting docker compose up -d
# UI: http://localhost:8090
# Traefik dashboard: http://127.0.0.1:8091 (loopback)
```

Included services (core stack, analyzer/OpenSearch omitted for local dev):
`rp-gateway` (Traefik), `rp-postgres`, `rp-rabbitmq`, `rp-migrations`,
`rp-index`, `rp-ui`, `rp-api`, `rp-uat`, `rp-jobs`.

Default first-boot credentials:

- `default / 1q2w3e`
- `superadmin / erebus`

Change the admin password after first login and create a project + API key. Set
`RP_ENDPOINT`, `RP_PROJECT`, `RP_API_KEY`, and optional `RP_LAUNCH` for test
runners. See `../../agents/reportportal-guide.md` for full integration docs.

Upstream reference: ReportPortal `docker-compose.yml` release `26.0.12` core
services, with local container/network names prefixed `rp-*` to avoid collisions
in the root Compose project.
