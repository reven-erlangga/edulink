# Messaging Service

Go **Kratos** microservice for tenant **notifications** and **announcements**,
with logic adapted from `backend/app/features/communications` (non-chat parts).
It owns its own PostgreSQL database (`edulink_messaging`) and exposes REST/JSON
under `/api/v1` with shared HS256 JWT auth.

## Features

| Feature | Table | Capabilities |
|---|---|---|
| `notifications` | `notif` | list (`unread_only`), unread count, mark one read, mark all read, admin create notification, batch fan-out writer |
| `announcements` | `ann` | audience-hierarchy create and visibility-filtered list, pinned ordering, recipient notification fan-out |

## Layout

```text
apps/messaging/
├── cmd/messaging/main.go
├── configs/config.yaml
├── migrations/0001_init.sql
├── internal/
│   ├── conf/                 # YAML + MESSAGING_* env config
│   ├── server/http.go        # Kratos HTTP + JWT middleware
│   ├── shared/               # apperr, authctx, httpx
│   └── feature/
│       ├── notifications/{biz,data,service}
│       └── announcements/{biz,data,service}
└── tests/{unit,feature,integration,e2e}
```

## API (`/api/v1`, Bearer JWT)

| Method | Path | Description |
|---|---|---|
| `GET` | `/notifications?unread_only=true` | Caller notifications (newest first, limit from config) |
| `GET` | `/notifications/unread-count` | Caller unread notification count |
| `POST` | `/notifications/{id}/read` | Mark notification read |
| `POST` | `/notifications/read-all` | Mark all caller notifications read |
| `POST` | `/notifications` | Create notification for a user (`owner/admin/principal/teacher`) |
| `GET` | `/announcements` | Visibility-filtered announcements (pinned first, newest first) |
| `POST` | `/announcements` | Create announcement with hierarchy rules + optional `recipient_ids` fan-out |

### Announcement hierarchy (adapted from backend)

- **Org level** (`owner/admin/treasurer`): may announce to any known audience except `foundation`; sees all announcements in the org.
- **Principal**: may announce to `staff/student/parent/all` within accessible school(s); `staff` requires a school.
- **Teacher**: may announce to `student/parent` only for a class claimed in the JWT (`classes`/`class_ids`/`taught_classes`) because messaging does not own class data.
- Recipient ids in `recipient_ids` receive an in-app notification (`category=announcement`, `link=/announcements`, body truncated to 500 chars).
- Visibility follows backend rules: org level sees all; otherwise allowed audiences + school scope + class claim filtering.

## Configuration

| Env | Default | Notes |
|---|---|---|
| `MESSAGING_CONFIG_PATH` | `configs/config.yaml` | YAML config path |
| `MESSAGING_HTTP_ADDR` | `:8107` | Kratos HTTP address |
| `MESSAGING_HTTP_TIMEOUT` | `15s` | Request timeout |
| `MESSAGING_DB_STORE` | `memory` | `postgres` in compose/prod |
| `MESSAGING_DATABASE_URL` | — | Required for `postgres` |
| `MESSAGING_JWT_SECRET` | dev fallback | Shared JWT secret (DopBase `messaging/development`) |
| `MESSAGING_JWT_ISSUER` | `edulink` | JWT issuer check |
| `MESSAGING_JWT_AUDIENCE` | empty | Optional audience |
| `MESSAGING_JWT_LEEWAY` | `0s` | Clock skew |
| `MESSAGING_NOTIFICATION_FETCH_LIMIT` | `50` | List limit |
| `MESSAGING_ANNOUNCEMENT_FETCH_LIMIT` | `50` | List limit |

## Running

```bash
# Compose: messaging + messaging-postgres (:5440) + dopbase
COMPOSE_PROFILES=messaging docker compose up -d messaging-postgres messaging

# Local binary (memory store)
cd apps/messaging && go run ./cmd/messaging
```

## Testing

```bash
cd apps/messaging
go test -count=1 ./tests/unit/...                    # unit
go test -count=1 ./tests/feature/...                 # feature (Kratos HTTP + memory repos)
MESSAGING_E2E_DATABASE_URL="postgres://messaging:messaging@127.0.0.1:5440/edulink_messaging?sslmode=disable" \
  go test -tags integration -count=1 -v ./tests/integration/...   # integration (Postgres repos)
MESSAGING_E2E_DATABASE_URL="postgres://messaging:messaging@127.0.0.1:5440/edulink_messaging?sslmode=disable" \
  go test -tags integration -count=1 -v ./tests/integration/...  # Integration (live Kratos + Postgres)
```
