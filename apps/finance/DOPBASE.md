# Finance — DopBase secrets

The finance service never stores its secrets in the repository. Local compose
uses `DOPBASE_ENV=finance/development` and the image entrypoint runs
`dopbase run finance/development -- java ...`; only `DOPBASE_TOKEN` needs to be
present in the host environment.

Configure these keys in the DopBase environment `finance/development`:

| Key | Required | Notes |
|---|---|---|
| `FINANCE_JWT_SECRET` | yes | Shared HS256 secret with platform/auth |
| `FINANCE_SECRET_KEY` | yes | AES-GCM key material for tenant Midtrans server keys |
| `FINANCE_MIDTRANS_SERVER_KEY` | optional | Midtrans server key fallback (global) |
| `FINANCE_MIDTRANS_CLIENT_KEY` | optional | Midtrans client key fallback |
| `FINANCE_MIDTRANS_MERCHANT_ID` | optional | Midtrans merchant id fallback |
| `FINANCE_MIDTRANS_ENVIRONMENT` | optional | `sandbox` or `production` |
| `FINANCE_DATABASE_URL` | optional | Defaults to local compose Postgres |
| `FINANCE_DATABASE_USER` / `FINANCE_DATABASE_PASSWORD` | optional | Postgres credentials |

Runtime precedence for Midtrans credentials: per-tenant encrypted row in
`gateway_credentials` first, then the DopBase global `FINANCE_MIDTRANS_*`
fallback. The webhook endpoint `POST /webhooks/midtrans/{subdomain}` verifies
the Midtrans SHA-512 signature with the resolved server key.
