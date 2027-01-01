# Communication Service

Rust + **Rocket** staff/student/parent chat service backed by **MongoDB**.
Registered users in the same organization can chat 1:1 or in groups: rooms,
membership, messages, attachments metadata, read markers, unread counts, and
soft deletion.

The service is feature-driven and owns its own MongoDB database
(`edulink_communication`). It replaces the old `communication_media` stub;
binary uploads and media processing remain with `apps/asset`.

## Stack

| Layer | Choice |
|---|---|
| Language | Rust (edition 2021) |
| Web framework | Rocket 0.5 (JSON API) |
| Database | MongoDB 7 via `mongodb` driver (NoSQL documents) |
| Auth | Shared HS256 JWT (`sub`, `org_id`, `name`, `role`/`roles`, `picture`) |
| Secrets | DopBase (`communication/development`) |
| Tests | Unit (inline modules), feature (Rocket local client + memory repo), E2E (Rocket + real MongoDB) |

## Feature Layout & Design Patterns

```text
apps/communication/
├── Cargo.toml, Cargo.lock, Rocket.toml
├── configs/config.yaml                # non-secret defaults; COMM_* env overrides
├── src/
│   ├── main.rs, lib.rs                # entrypoint + Rocket app factory
│   ├── config.rs, error.rs, auth.rs   # config, JSON errors, JWT verifier/guard
│   └── features/chat/
│       ├── api.rs                     # Rocket routes and DTOs
│       ├── domain/
│       │   ├── entity.rs              # Room, Member, Message, ReadState
│       │   └── repository.rs          # ChatRepository port + RepositoryError
│       ├── application/
│       │   └── service.rs             # ChatService, policy limits, validation, clock
│       └── infrastructure/
│           ├── mongo_repository.rs    # MongoDB repository (production/E2E)
│           └── memory_repository.rs   # in-memory repository (unit/feature tests)
├── tests/
│   ├── common/mod.rs                  # token signing + test identities
│   ├── feature_chat.rs                # HTTP feature tests (Rocket + memory repo)
│   └── e2e_chat.rs                    # E2E: real Rocket + real MongoDB
├── Dockerfile, docker-compose.yml, docker-entrypoint.sh
└── README.md
```

Patterns used:

- **Feature-driven / ports & adapters** — one `chat` feature with domain,
  application service, transport (Rocket) and repository adapters.
- **Repository pattern** — `ChatRepository` has MongoDB and in-memory adapters;
  `build_rocket` injects the port so tests stay hermetic.
- **Policy object** — all limits come from `ChatPolicy` (config/env), never
  hardcoded in service logic.
- **Org scoping** — every Mongo query filters by the JWT `org_id`; users from
  another organization can neither list nor access rooms.

## API

Base path: `/api/v1`. Every route except `GET /healthz` requires:

```http
Authorization: Bearer <access-token>
Content-Type: application/json
```

JWT verification uses `COMM_JWT_SECRET`, `COMM_JWT_ISSUER`, optional
`COMM_JWT_AUDIENCE`, `COMM_JWT_LEEWAY_SECS`; `sub` and `org_id` (fallback
`COMM_DEFAULT_ORG_ID`) must be UUIDs. `typ` must be empty or `access`.

| Method | Path | Description |
|---|---|---|
| `GET` | `/healthz` | Public liveness + MongoDB ping |
| `GET` | `/api/v1/me` | Current identity from the verified token |
| `POST` | `/api/v1/rooms/direct` | Create or return 1:1 room (`{"user_id":"...", "name":"..."}`); 201 new / 200 existing |
| `POST` | `/api/v1/rooms` | Create group (`{"name":"...", "member_ids":[...]}` or `members:[{user_id,name}]`); 201 |
| `GET` | `/api/v1/rooms?limit=50` | List caller's rooms with `unread_count` and `last_message`, newest activity first |
| `GET` | `/api/v1/rooms/<id>` | Room detail (member only) |
| `POST` | `/api/v1/rooms/<id>/members` | Add group members (owner only) |
| `DELETE` | `/api/v1/rooms/<id>/members/<user_id>` | Remove member / leave group (owner can remove others; last member deletes room) |
| `GET` | `/api/v1/rooms/<id>/messages?before=<RFC3339>&limit=50` | Message page, ascending, cursor `next_before` for older messages |
| `POST` | `/api/v1/rooms/<id>/messages` | Send message (`{"text":"...", "attachments":[...]}`); 201 |
| `POST` | `/api/v1/rooms/<id>/read` | Mark room read for caller |
| `DELETE` | `/api/v1/messages/<id>` | Soft-delete caller's message (group owner may moderate group messages) |

Message text may be empty when at least one attachment metadata item is present.
Attachments are metadata only (`url`, `name`, `mime`, `size`); binary uploads
belong to `apps/asset`. URLs must be `http(s)` or an absolute `/...` path, and
sizes are clamped to `chat.max_attachment_bytes`.

Error bodies are stable JSON:

```json
{ "error": { "code": "VALIDATION_FAILED", "message": "pesan tidak boleh kosong" } }
```

Codes: `VALIDATION_FAILED`, `BAD_REQUEST`, `UNAUTHORIZED`, `FORBIDDEN`,
`NOT_FOUND`, `CONFLICT`, `DATABASE_ERROR`, `INTERNAL_ERROR`,
`PAYLOAD_TOO_LARGE` (HTTP 400/401/403/404/409/413/422/500).

### Example

```bash
# 1. Create a direct room (or fetch the existing one)
curl -sS -X POST http://localhost:8106/api/v1/rooms/direct \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"user_id":"22222222-2222-4222-8222-222222222222","name":"Bob"}'

# 2. Send a message
curl -sS -X POST http://localhost:8106/api/v1/rooms/$ROOM/messages \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"text":"Halo Bob"}'

# 3. List messages / mark read
curl -sS "http://localhost:8106/api/v1/rooms/$ROOM/messages?limit=20" \
  -H "Authorization: Bearer $TOKEN"
curl -sS -X POST "http://localhost:8106/api/v1/rooms/$ROOM/read" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{}'
```

## Database (MongoDB)

Database `edulink_communication`, three collections with **one-syllable names
and one-syllable fields** (all limits/counts/sizes are one syllable, e.g.
`size`, `at`, `upd`, `del`, `org`, `mem`, `att`):

| Collection | Fields | Purpose |
|---|---|---|
| `room` | `_id`, `org`, `type`, `name`, `key`, `mem[]`, `by`, `at`, `upd`, `last` | Direct (`type=direct`, unique `org+key`) and group rooms; `mem` holds member snapshots `{id,name,role,pic,at}`; `last` holds preview `{id,by,name,text,at}` |
| `msg` | `_id`, `org`, `room`, `by`, `name`, `role`, `pic`, `text`, `att[]`, `at`, `del` | Messages and embedded attachment metadata `{id,url,name,mime,size}`; `del` is the soft-delete marker |
| `read` | `_id`, `org`, `room`, `by`, `at` | Per-room read marker (`_id = <room>:<user>`) |

Indexes are created idempotently on startup:
- `room`: unique partial `{org,key}` where `key` is a string (direct rooms), plus `{org,"mem.id",upd}`
- `msg`: `{org,room,at}`, `{org,by}`
- `read`: unique `{org,room,by}`

## Configuration

`configs/config.yaml` holds development defaults; environment variables override
them (prefix `COMM_`):

| Env | Default | Notes |
|---|---|---|
| `COMM_CONFIG_PATH` | `configs/config.yaml` | YAML path |
| `COMM_HTTP_ADDR` | `0.0.0.0:8106` | HTTP listen address |
| `COMM_MONGO_URI` | `mongodb://comm:comm@127.0.0.1:27019/?authSource=admin` | MongoDB URI |
| `COMM_MONGO_DB` | `edulink_communication` | Database name |
| `COMM_MONGO_MAX_POOL_SIZE` | `10` | Driver connection pool |
| `COMM_JWT_SECRET` | dev fallback | Load from DopBase `communication/development` |
| `COMM_JWT_ISSUER` | `edulink` | JWT `iss` check |
| `COMM_JWT_AUDIENCE` | empty | Optional JWT `aud` check |
| `COMM_JWT_LEEWAY_SECS` | `0` | Clock-skew allowance |
| `COMM_DEFAULT_ORG_ID` | demo UUID | Fallback org if token omits org claim |
| `COMM_MAX_TEXT_LEN` | `2000` | Max message text characters |
| `COMM_MAX_ATTACHMENTS` | `5` | Max attachments per message |
| `COMM_MAX_ATTACHMENT_BYTES` | `5242880` | Attachment size clamp (5 MB) |
| `COMM_MAX_MEMBERS` | `100` | Max members per group |
| `COMM_MAX_ROOMS` | `200` | Max rooms per user |
| `COMM_MAX_NAME_LEN` | `100` | Max group/member display name length |
| `COMM_PAGE_DEFAULT` | `50` | Default page size |
| `COMM_PAGE_MAX` | `100` | Max page size |

### DopBase

The container entrypoint loads secrets when `DOPBASE_ENV` and `DOPBASE_TOKEN`
are set: `dopbase run "$DOPBASE_ENV" -- "$@"`. Recommended environment:
`communication/development`, storing `COMM_JWT_SECRET` and optionally
`COMM_MONGO_URI`.

## Running

```bash
# Compose: communication + MongoDB 7 (:27019) + dopbase
COMPOSE_PROFILES=communication docker compose up -d communication-mongo communication

# Local binary (MongoDB required)
cd apps/communication
cargo run
```

Compose mounts the MongoDB volume `communication-mongo`; the service listens on
`:8106` and waits for MongoDB health before starting.

## Testing

Test Pyramid layout:

```bash
cd apps/communication

# Unit tests (config, JWT verifier, domain, service policy/validation, memory repo)
cargo test --lib

# Feature tests (real Rocket local client, auth/error catchers, full chat flows)
cargo test --test feature_chat

# E2E tests (real Rocket HTTP server + real MongoDB, field-name assertions, restart persistence)
docker run -d --name edulink-communication-mongo -p 127.0.0.1:27019:27017 \
  -e MONGO_INITDB_ROOT_USERNAME=comm -e MONGO_INITDB_ROOT_PASSWORD=comm mongo:7
COMM_E2E=1 cargo test --test e2e_chat -- --nocapture
```

Without `COMM_E2E=1` the E2E test skips so `cargo test` stays hermetic.
`COMM_E2E_MONGO_URI` (default `mongodb://comm:comm@127.0.0.1:27019/?authSource=admin`)
and `COMM_E2E_MONGO_DB` (default `edulink_communication_e2e`) override the E2E
target.
