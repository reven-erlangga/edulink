# Plunk (self-hosted transactional email)

`infra/plunk/docker-compose.yml` provides self-hosted
[Plunk](https://github.com/useplunk/plunk) (`ghcr.io/useplunk/plunk:0.21.0`) for
the `apps/auth` password-reset flow. It is gated by the `email` Compose profile
so the default development stack stays unchanged.

## Services

| Service | Image | Host port(s) | Purpose |
|---|---|---:|---|
| `plunk` | `ghcr.io/useplunk/plunk:0.21.0` | `8092` | Plunk dashboard + API (`/v1/send`) |
| `plunk-postgres` | `postgres:16-alpine` | internal | Plunk database (run once on start, then seeded) |
| `plunk-redis` | `redis:7-alpine` | internal | Plunk email queue/cache |
| `plunk-ses-mock` | `python:3.12-slim` | internal TLS (`:443`) | Local AWS SES/STS mock forwarding to Mailpit |
| `plunk-mailpit` | `axllent/mailpit:v1.35` | `127.0.0.1:8026` | Captured email UI + HTTP API |
| `plunk-seed` | `postgres:16-alpine` | none | One-shot idempotent seed (admin, project, domain, template, API key) |

Start the module together with auth:

```bash
COMPOSE_PROFILES=sso,email docker compose up -d
```

## Local seed

`plunk-seed` runs after Plunk is healthy and upserts deterministic records:

| Record | Value |
|---|---|
| Admin login | `admin@edulink.local` / `edulink-plunk-dev` (override with `PLUNK_ADMIN_PASSWORD`) |
| Project | `EduLink` — `22222222-2222-4222-8222-222222222222` |
| Verified domain | `edulink.local` — `44444444-4444-4444-8444-444444444444` |
| API key | `sk_plunk_EduLinkLocalDevKey20270000000000000000000001lkINx` (override with `PLUNK_API_KEY`) |
| Reset template | `EduLink Reset Password` — `11111111-1111-4111-8111-111111111111` |
| Security notification template | `EduLink Security Notification` — `33333333-3333-4333-8333-333333333333` |

The API key is stored only as a SHA-256 hash in `api_keys`. The reset template
body lives in `templates/password-reset.html` and is injected by `seed.sh`; it
uses Plunk Liquid variables `{{ name }}`, `{{ email }}`, `{{ reset_url }}`,
`{{ login_url }}`, `{{ expires_minutes }}`, `{{ tenant }}`, and `{{ year }}`,
supplied by the auth service as transient template data (`persistent: false`).
`apps/auth` selects this template through
`AUTH_PLUNK_PASSWORD_RESET_TEMPLATE_ID` (config `plunk.password_reset_template_id`,
default `11111111-1111-4111-8111-111111111111`).

To reset all Plunk state (destructive):

```bash
docker compose down
docker volume rm edulink_plunk-pgdata edulink_plunk-redis edulink_plunk-data edulink_plunk-ses-certs
```

## Local mail capture (SES mock)

Plunk sends email only through the AWS SES SDK, and the pinned SDK version does
not honor `AWS_ENDPOINT_URL`. The local module therefore runs `plunk-ses-mock` as
an HTTPS endpoint with Compose network aliases
`email.us-east-1.amazonaws.com` and `sts.us-east-1.amazonaws.com`. It generates
a local CA and server certificate in the `plunk-ses-certs` volume at startup;
Plunk trusts it via `NODE_EXTRA_CA_CERTS=/certs/ca.crt`. The mock accepts the SES
actions Plunk calls and forwards `SendRawEmail` messages to
`plunk-mailpit:1025`.

Inspect captured email:

```bash
curl -s http://127.0.0.1:8026/api/v1/messages | jq '.messages[] | {Subject, To}'
curl -s -X DELETE http://127.0.0.1:8026/api/v1/messages
```

## Production / real AWS SES

Replace the mock in production: remove `plunk-ses-mock`, remove the
`NODE_EXTRA_CA_CERTS` mount, and provide real `AWS_SES_ACCESS_KEY_ID` /
`AWS_SES_SECRET_ACCESS_KEY` with a verified sending domain in the configured
`AWS_SES_REGION`. Store the Plunk API key and AWS credentials in DopBase; the
`apps/auth` service consumes `AUTH_PLUNK_URL`, `AUTH_PLUNK_API_KEY`,
`AUTH_PLUNK_TEMPLATE_ID`, `AUTH_PLUNK_FROM_EMAIL`, and `AUTH_PLUNK_FROM_NAME`.

`DISABLE_SIGNUPS=true` keeps the public dashboard closed; manage users/projects
through the seeded admin account or seed SQL.

## Configuration overrides

See `.env.example` for `PLUNK_PORT`, `PLUNK_MAILPIT_UI_PORT`,
`PLUNK_DB_PASSWORD`, `PLUNK_JWT_SECRET`, `PLUNK_ADMIN_PASSWORD`, `PLUNK_API_KEY`,
and the `PLUNK_*_DOMAIN` / `AUTH_PLUNK_*` variables.
