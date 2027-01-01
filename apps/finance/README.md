# Finance Service

Spring Boot 3 (Java 21) microservice for EduLink finance: bill types, student
bills, bulk billing preview/generate (idempotent + proration), payment
recording/verification with overpayment auto-allocation, voiding, finance
summary, `my-bills`, per-tenant Midtrans payment gateway settings/links, and
the public Midtrans settlement webhook (SHA-512 signature verification with the
tenant's decrypted server key). Midtrans secrets/encryption key are injected
from DopBase (`finance/development`). Logic mirrors
`backend/app/features/finance` and
`backend/app/domains/tenant/services/finance.py`.

## Stack

| Layer | Choice |
|---|---|
| Language | Java 21 |
| Framework | Spring Boot 3.5 (Spring Web MVC, Validation, JDBC) |
| Database | PostgreSQL (`edulink_finance`) |
| Auth | Shared HS256 JWT filter + backend-equivalent finance RBAC permissions |
| Gateway | Midtrans port (`PaymentGatewayClient`), AES-GCM encrypted server key, Midtrans webhook, DopBase-injected secrets |
| Tests | JUnit 5: unit, feature (`@SpringBootTest` memory), integration (JDBC + Postgres), E2E (HTTP + Postgres) |

## Feature layout

```text
apps/finance/
├── pom.xml
├── Dockerfile, docker-entrypoint.sh, docker-compose.yml, Makefile
└── src/
    ├── main/java/com/edulink/finance/
    │   ├── FinanceApplication.java
    │   ├── config/FinanceProperties.java
    │   ├── shared/                 # JWT, permissions, errors, AES-GCM cipher
    │   └── feature/finance/
    │       ├── domain/             # models + pure FinanceRules
    │       ├── application/        # FinanceService, PaymentGatewayService, ports
    │       ├── infrastructure/     # JDBC + memory repos, Midtrans HTTP adapter
    │       └── api/                # controllers + DTOs
    ├── main/resources/application.yml, schema.sql
    └── test/java/com/edulink/finance/{unit,feature,integration,e2e,support}
```

## API (`/api/v1/finance`, Bearer JWT)

| Method | Path | Permission / behavior |
|---|---|---|
| `GET` | `/bill-types` | List org/school-scoped bill types |
| `POST` | `/bill-types` | `bill.write` (owner/admin/finance), unique school+code |
| `GET` | `/bills?status=` | List bills scoped to accessible schools |
| `GET` | `/summary` | Total billed/paid/outstanding + unpaid/partial/paid counts |
| `GET` | `/payments?student_bill_id=&status=&payment_id=` | `payment.read` |
| `GET` | `/my-bills?student_id=` | Student own bills / parent children / finance staff scope |
| `POST` | `/bills/bulk/preview` | `bill.read`; dry-run counts + samples + prorated count |
| `POST` | `/bills/bulk/generate` | `bill.write`; idempotency key, period dedupe, mid-month proration |
| `POST` | `/bills/{id}/payments` | `bill.write`; records pending payment |
| `POST` | `/payments/{id}/verify` | `bill.write`; approve updates bill + auto-applies same-student excess, reject requires reason |
| `POST` | `/bills/{id}/void` | `bill.void` (owner/admin); refused if payments exist |
| `GET/PUT` | `/gateway/settings` | Owner/admin; Midtrans credentials, masked server key |
| `POST` | `/gateway/test` | Owner/admin; validates stored server key |
| `POST` | `/bills/{id}/payment-link` | Owner/admin/principal/finance or bill payer; creates Snap transaction |
| `POST` | `/webhooks/midtrans/{subdomain}` | Public (signature-authenticated); verifies SHA-512 signature, records verified Midtrans payment on capture/settlement, updates bill/transaction, idempotent on duplicate settlement |
| `GET` | `/healthz` | Public liveness + DB ping |

Error body: `{"error":{"code":"...","message":"..."}}` with codes such as
`VALIDATION_FAILED`, `BAD_REQUEST`, `UNAUTHORIZED`, `PERMISSION_DENIED`,
`NOT_FOUND`, `CONFLICT`, `PRECONDITION_FAILED`, `INTERNAL_ERROR`.

## Configuration

| Env | Default | Notes |
|---|---|---|
| `FINANCE_HTTP_PORT` | `8108` | Server port |
| `FINANCE_STORE` | `jdbc` | `memory` for feature tests/dev; `jdbc` production/E2E |
| `FINANCE_DATABASE_URL` | `jdbc:postgresql://127.0.0.1:5441/edulink_finance` | JDBC URL |
| `FINANCE_DATABASE_USER` / `FINANCE_DATABASE_PASSWORD` | `finance` / `finance` | DB credentials (DopBase `finance/development`) |
| `FINANCE_JWT_SECRET` / `FINANCE_JWT_ISSUER` | dev fallback / `edulink` | Shared JWT verification |
| `FINANCE_SECRET_KEY` | dev fallback | Key material for AES-GCM gateway secret encryption |
| `FINANCE_ALLOW_PRORATE` / `FINANCE_ALLOW_BACKDATED` | `true` / `true` | Billing policy switches (backend config equivalents) |
| `FINANCE_FRONTEND_URL` | `http://localhost:4321` | Midtrans finish URL base |
| `FINANCE_MIDTRANS_ENVIRONMENT` | `sandbox` | Global Midtrans fallback environment (`sandbox`/`production`) |
| `FINANCE_MIDTRANS_MERCHANT_ID` | empty | Global Midtrans fallback merchant id |
| `FINANCE_MIDTRANS_CLIENT_KEY` | empty | Global Midtrans fallback client key |
| `FINANCE_MIDTRANS_SERVER_KEY` | empty | Global Midtrans fallback server key (store in DopBase) |

### DopBase secrets (Midtrans)

The container entrypoint (`dopbase run finance/development -- ...`) injects
secrets from DopBase environment **`finance/development`**; the compose file
only passes `DOPBASE_SERVER`, `DOPBASE_ENV`, and `DOPBASE_TOKEN`
(`DOPBASE_FINANCE_TOKEN`). Store there:

| Secret key | Purpose |
|---|---|
| `FINANCE_JWT_SECRET` | Shared HS256 JWT verification |
| `FINANCE_SECRET_KEY` | AES-GCM key material for encrypting per-tenant Midtrans server keys |
| `FINANCE_MIDTRANS_SERVER_KEY` | Midtrans server key fallback when tenant settings are not configured |
| `FINANCE_MIDTRANS_CLIENT_KEY` / `FINANCE_MIDTRANS_MERCHANT_ID` / `FINANCE_MIDTRANS_ENVIRONMENT` | Optional global Midtrans fallback display/config |
| `FINANCE_DATABASE_URL` / `FINANCE_DATABASE_USER` / `FINANCE_DATABASE_PASSWORD` | Postgres connection |

Tenant admins may still save per-org Midtrans credentials via
`PUT /api/v1/finance/gateway/settings`; those are encrypted with
`FINANCE_SECRET_KEY` and take precedence over the DopBase global fallback. The
webhook verifies the signature against the tenant's stored server key when
present, otherwise the DopBase `FINANCE_MIDTRANS_SERVER_KEY`.

Schema `src/main/resources/schema.sql` is applied idempotently at startup.
It also contains read-model projection tables (`student_refs`,
`enrollment_refs`, `guardian_refs`) because students/enrollments are owned by
other services and finance must stay decoupled.

## Running

```bash
COMPOSE_PROFILES=finance docker compose up -d finance-postgres finance
# or locally:
cd apps/finance && mvn spring-boot:run
```

## Testing

```bash
cd apps/finance
mvn test                                      # unit + feature; integration/e2e skipped without env

# Integration + E2E against real PostgreSQL (:5441)
FINANCE_E2E_DB_URL="jdbc:postgresql://127.0.0.1:5441/edulink_finance" \
FINANCE_E2E_DB_USER=finance FINANCE_E2E_DB_PASSWORD=finance \
mvn test

make test-unit / test-feature / test-integration / test-e2e
```
