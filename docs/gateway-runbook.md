# Gateway Runbook (plans/35)

## Public surface (Pingap :3002)

Pingap is the only public entry point. The allowlist in
`infra/pingap/conf/locations.toml` exposes:

- **GraphQL:** pending — `/graphql` dan `/admin/graphql` belum diarahkan ke `apps/*` (backend monolith dihapus).
- **Realtime fallback:** `GET /events/chat` (SSE).
- **Infra/docs:** `/healthz`, `/readyz`, `/docs`, `/openapi.json`,
  `/telemetry/client-error`.
- **Binary/media:** `/uploads/*`, `/videos` (multipart upload),
  `/videos/{id}/retry`, `/media/object/*`, `/media/t/*` (HLS/stream),
  `/attendance/voice`, `/api/v1/media/speech/transcribe`.
- **Retained REST exceptions:** `POST /api/v1/assets`,
  `GET /api/v1/assets/{code}/content`, `POST /api/v1/rooms/{id}/attachments`,
  attendance evidence upload endpoints, `/api/v1/student-imports/template|export`,
  `/api/v1/schools/{id}/export`.
- **Webhook:** `POST /webhooks/midtrans/{subdomain}` (raw body + signature
  verified by finance service).

Everything else under `/api/v1/*` falls through to the gateway 404. Services remain reachable only on the private compose
network (or localhost published ports in local dev); gateway/validator calls
them directly, never through Pingap.

Hydra OAuth endpoints (`/oauth2/*`) remain on the separate Hydra public listener
(`:4444` in local dev), not routed through Pingap.

## Feature flags

Gateway resolver delegation is opt-in per domain with
`EDULINK_GATEWAY_DOMAINS` (comma-separated), for example:

```text
EDULINK_GATEWAY_DOMAINS=auth,access,platform,academic,communication,messaging,finance,cbt,media,asset
```

Default empty value keeps the legacy monolith path, which is the rollback
switch for every domain independently.

## Validation

```bash
# full gateway + cross-service + dual-run validator
backend/.venv/bin/python scripts/validate_gateway.py

# backend tests (schema contract + gateway + shadow compare)
cd backend
EDULINK_INTEGRATION_KEK='...' ../.venv/bin/python -m pytest -q
```

The validator checks:

1. Internal auth login/introspect (service REST is hidden publicly).
2. 30 representative migrated service REST paths return 403/404 at Pingap and
   are not gateway errors.
3. Retained public routes (GraphQL, SSE, docs, uploads, media object, asset
   content, exports, webhook) remain reachable.
4. Internal service routes remain reachable for gateway/validator calls.
5. Cross-service flows (platform → academic, communication → asset/Meilisearch,
   CBT → messaging, media/STT, finance, RBAC sync).
6. GraphQL schema/read contracts and presigned upload → PUT → media proxy.
7. Dual-run/shadow compare of critical reads (auth `me`, academic context,
   finance summary, CBT defaults); only field paths are compared/logged.

## Rollback

- **Per-domain:** remove the domain from `EDULINK_GATEWAY_DOMAINS` and restart
  backend; resolvers fall back to the monolith path (schema unchanged).
- **Routing:** restore a removed service location in
  `infra/pingap/conf/locations.toml` + `servers.toml`; Pingap autoreloads.
  Keep internal auth endpoints (`/api/v1/auth/introspect`,
  `/api/v1/auth/internal/*`) blocked in all cases.
- **Data:** services own their stores; no destructive migration is performed by
  gateway rollout. Re-run `scripts/validate_gateway.py` after rollback.
