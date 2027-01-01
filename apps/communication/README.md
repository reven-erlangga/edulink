# Communication Service

Rust + **Rocket** staff/student/parent chat service backed by **MongoDB**.
Registered users in the same organization can chat 1:1 or in groups: rooms,
membership, messages, file attachments, read markers, unread counts, and soft
deletion. Global search indexes rooms and messages into **Meilisearch** with
organization and room-membership filtering.

The service is feature-driven and owns its own MongoDB database
(`edulink_communication`). Chat attachments are uploaded to and resolved from
`apps/asset` over its **protobuf/gRPC** `edulink.asset.v1.AssetService`
contract (`UploadAsset` / `GetAsset`); binary storage and media compression
remain owned by the asset service.

## Stack

| Layer | Choice |
|---|---|
| Language | Rust (edition 2021) |
| Web framework | Rocket 0.5 (JSON API) |
| Database | MongoDB 7 via `mongodb` driver (NoSQL documents) |
| Search | Meilisearch (`COMM_MEILI_URL`, `COMM_MEILI_KEY`, `COMM_MEILI_INDEX`) |
| Auth | Shared HS256 JWT (`sub`, `org_id`, `name`, `role`/`roles`, `picture`) or normalized introspection via `apps/auth` (`/api/v1/auth/introspect`) |
| Asset integration | gRPC/protobuf client generated from `api/proto/asset/v1/asset.proto` (tonic) |
| Secrets | DopBase (`communication/development`) |
| Tests | Unit (inline modules), feature (Rocket local client + memory repo + gRPC asset stub), E2E (Rocket + real MongoDB + protobuf asset stub) |

## Feature Layout & Design Patterns

```text
apps/communication/
├── Cargo.toml, Cargo.lock, Rocket.toml
├── build.rs                           # compiles asset proto with vendored protoc
├── api/proto/asset/v1/asset.proto     # Asset gRPC contract (client copy)
├── configs/config.yaml                # non-secret defaults; COMM_* env overrides
├── src/
│   ├── main.rs, lib.rs                # entrypoint + Rocket app factory
│   ├── config.rs, error.rs, auth.rs   # config, JSON errors, JWT verifier/guard
│   ├── proto.rs                       # generated edulink.asset.v1 gRPC code
│   ├── integration/asset.rs           # AssetGateway port + gRPC/memory adapters
│   ├── features/search/               # SearchGateway + Meilisearch/memory adapters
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
│   ├── common/mod.rs                  # token signing, identities, gRPC asset stub
│   ├── feature_chat.rs                # HTTP feature tests (Rocket + memory adapters)
│   ├── feature_asset_grpc.rs          # real protobuf/gRPC integration test
│   └── e2e_chat.rs                    # E2E: real Rocket + real MongoDB + gRPC stub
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
`COMM_JWT_AUDIENCE`, `COMM_JWT_LEEWAY_SECS`; Hydra opaque tokens are verified
through `POST COMM_AUTH_INTROSPECTION_URL` (`/api/v1/auth/introspect`, cached up
to 30s). `sub` and `org_id` (fallback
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
| `POST` | `/api/v1/rooms/<id>/attachments` | Multipart `file` upload (member only) -> Asset gRPC `UploadAsset`; returns attachment metadata with `code` |
| `GET` | `/api/v1/rooms/<id>/messages?before=<RFC3339>&limit=50` | Message page, ascending, cursor `next_before` for older messages |
| `POST` | `/api/v1/rooms/<id>/messages` | Send message (`{"text":"...", "attachments":[...]}`); attachment `{"code":"AST-..."}` is resolved via Asset gRPC `GetAsset`; 201 |
| `POST` | `/api/v1/rooms/<id>/read` | Mark room read for caller |
| `DELETE` | `/api/v1/messages/<id>` | Soft-delete caller's message (group owner may moderate group messages) |
| `GET` | `/api/v1/search?q=<term>&limit=20` | Global search over caller's rooms/messages via Meilisearch; tenant + membership filtered, deleted messages excluded |

Message text may be empty when at least one attachment is present. The normal
chat attachment flow is:

1. `POST /api/v1/rooms/<id>/attachments` (multipart `file`) uploads the bytes to
   `apps/asset` over gRPC `UploadAsset` and returns
   `{id, code, url, name, mime, size}` where `code` is the asset code (`AST-...`).
2. Send the message with `attachments: [{"code": "AST-..."}]`. Communication
   resolves each code through Asset gRPC `GetAsset` and stores the canonical
   `code`, `url`, `name`, `mime`, and `size`; client-supplied metadata for a
   coded attachment is ignored.

Legacy URL-only attachments (`url`, `name`, `mime`, `size` without `code`)
remain accepted for compatibility and validate that URLs are `http(s)` or an
absolute `/...` path. Sizes are bounded by `chat.max_attachment_bytes` (5 MB).
Asset unavailability returns `503 SERVICE_UNAVAILABLE`; oversize files return
`413 PAYLOAD_TOO_LARGE`.

Error bodies are stable JSON:

```json
{ "error": { "code": "VALIDATION_FAILED", "message": "pesan tidak boleh kosong" } }
```

Codes: `VALIDATION_FAILED`, `BAD_REQUEST`, `UNAUTHORIZED`, `FORBIDDEN`,
`NOT_FOUND`, `CONFLICT`, `PAYLOAD_TOO_LARGE`, `SERVICE_UNAVAILABLE`,
`DATABASE_ERROR`, `INTERNAL_ERROR` (HTTP 400/401/403/404/409/413/422/500/503).

### Example

```bash
# 1. Create a direct room (or fetch the existing one)
curl -sS -X POST http://localhost:8106/api/v1/rooms/direct \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"user_id":"22222222-2222-4222-8222-222222222222","name":"Bob"}'

# 2a. Upload a chat attachment through the Asset gRPC contract
curl -sS -X POST http://localhost:8106/api/v1/rooms/$ROOM/attachments \
  -H "Authorization: Bearer $TOKEN" -F 'file=@laporan.pdf'

# 2b. Send a message (with optional attachment asset code)
curl -sS -X POST http://localhost:8106/api/v1/rooms/$ROOM/messages \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"text":"Halo Bob", "attachments":[{"code":"AST-..."}]}'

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
| `msg` | `_id`, `org`, `room`, `by`, `name`, `role`, `pic`, `text`, `att[]`, `at`, `del` | Messages and embedded attachment metadata `{id,code,url,name,mime,size}` (`code` optional for legacy URLs); `del` is the soft-delete marker |
| `read` | `_id`, `org`, `room`, `by`, `at` | Per-room read marker (`_id = <room>:<user>`) |

Indexes are created idempotently on startup:
- `room`: unique partial `{org,key}` where `key` is a string (direct rooms), plus `{org,"mem.id",upd}`
- `msg`: `{org,room,at}`, `{org,by}`, `{org,room,by,at}` (unread counts)
- `read`: unique `{org,room,by}`, plus `{org,by,room}`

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
| `COMM_AUTH_INTROSPECTION_URL` | empty | Auth service introspection URL (`http://auth:8102/api/v1/auth/introspect`); empty disables opaque-token verification |
| `COMM_AUTH_INTROSPECTION_CLIENT_ID` | empty | Optional basic-auth client id for introspection |
| `COMM_AUTH_INTROSPECTION_CLIENT_SECRET` | empty | Optional basic-auth client secret (store in DopBase) |
| `COMM_AUTH_INTROSPECTION_TIMEOUT_SECS` | `3` | Introspection HTTP timeout |
| `COMM_ASSET_GRPC_URL` | `http://127.0.0.1:9103` | Asset gRPC endpoint; compose uses `http://asset:9103`, empty disables asset calls |
| `COMM_ASSET_BASE_URL` | `http://localhost:8103` | Public asset base URL used to build attachment download URLs |
| `COMM_ASSET_TIMEOUT_SECS` | `5` | Asset gRPC request timeout |
| `COMM_MEILI_URL` | `http://127.0.0.1:7700` | Meilisearch base URL; empty disables search indexing |
| `COMM_MEILI_KEY` | empty | Meilisearch API/master key (store in DopBase) |
| `COMM_MEILI_INDEX` | `edulink_communication` | Meilisearch index name |
| `COMM_MEILI_TIMEOUT_SECS` | `3` | Search backend request timeout |
| `COMM_SEARCH_PAGE_DEFAULT` | `20` | Default search page size |
| `COMM_SEARCH_PAGE_MAX` | `50` | Maximum search page size |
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
`communication/development`, storing `COMM_JWT_SECRET`, `COMM_MEILI_KEY` and
optionally `COMM_MONGO_URI`.

## Running

```bash
# Compose: communication + MongoDB 7 (:27019) + Meilisearch (:7700) + dopbase
COMPOSE_PROFILES=communication docker compose up -d communication-mongo communication-meili communication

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

# Feature tests (Rocket local client, full chat flows)
cargo test --test feature_chat --test feature_asset_grpc

# E2E tests (real Rocket + real MongoDB + real Meilisearch + protobuf/gRPC asset stub)
docker run -d --name edulink-communication-mongo -p 127.0.0.1:27019:27017 \
  -e MONGO_INITDB_ROOT_USERNAME=comm -e MONGO_INITDB_ROOT_PASSWORD=comm mongo:7
docker run -d --name edulink-communication-meili -p 127.0.0.1:7700:7700 \
  -e MEILI_ENV=development -e MEILI_MASTER_KEY=dev-only-meili-master-key-change-me \
  getmeili/meilisearch:v1.60.2
COMM_E2E=1 cargo test --test e2e_chat -- --nocapture
```

Without `COMM_E2E=1` the E2E test skips so `cargo test` stays hermetic.
`COMM_E2E_MONGO_URI` (default `mongodb://comm:comm@127.0.0.1:27019/?authSource=admin`),
`COMM_E2E_MONGO_DB` (default `edulink_communication_e2e`),
`COMM_E2E_MEILI_URL` (default `http://127.0.0.1:7700`),
`COMM_E2E_MEILI_KEY` (default `dev-only-meili-master-key-change-me`) and
`COMM_E2E_MEILI_INDEX` (default `edulink_communication_e2e`) override the E2E
targets.
