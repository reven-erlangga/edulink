# Asset · Media Asset Service

Rust + Rocket service for EduLink media assets. It stores binary media in
S3-compatible object storage (MinIO now, AWS S3 later), stores metadata in
PostgreSQL, serves assets by a unique code over HTTP and **protobuf/gRPC**, and
compresses images and videos.

## Stack

| Layer | Choice |
|---|---|
| Language | Rust (edition 2021) |
| Web framework | Rocket 0.5 (HTTP/JSON) |
| RPC | gRPC via tonic + compiled `edulink.asset.v1` protobuf contract (`:9103`) |
| Metadata store | PostgreSQL via SQLx (`assets` table) |
| Object storage | MinIO / AWS S3 via `rust-s3` (S3 adapter, path-style) |
| Image compression | `image` crate (downscale + JPEG quality / PNG best / WebP lossless) |
| Video compression | ffmpeg + ffprobe (H.264/AAC MP4, height cap, CRF/preset) |
| Secrets | DopBase (`edulink-asset/development`) |

## Feature Layout & Design Patterns

```text
apps/asset/
├── Cargo.toml, Cargo.lock, build.rs, Rocket.toml
├── api/proto/asset/v1/asset.proto  # canonical protobuf/gRPC contract
├── configs/config.yaml             # non-secret defaults; env overrides from DopBase
├── migrations/0001_create_assets.sql
├── src/
│   ├── main.rs, lib.rs             # entrypoint + HTTP/gRPC app factory
│   ├── config.rs, error.rs         # config loader, shared AppError -> JSON/gRPC
│   ├── proto.rs                    # generated edulink.asset.v1 types/stubs
│   └── features/assets/
│       ├── api.rs                  # Rocket routes and DTOs
│       ├── grpc.rs                 # tonic AssetService implementation
│       ├── domain/                 # Asset, UniqueCode, MediaKind, ports
│       │   ├── asset.rs
│       │   ├── repository.rs       # AssetRepository port
│       │   └── storage.rs          # ObjectStorage port
│       ├── application/
│       │   ├── service.rs          # AssetService orchestration
│       │   └── compressor.rs       # Compressor strategy + registry + policy
│       └── infrastructure/
│           ├── postgres_repository.rs  # repository pattern (PostgreSQL)
│           ├── memory_repository.rs
│           ├── minio_storage.rs        # adapter S3-compatible (MinIO/S3)
│           ├── memory_storage.rs
│           ├── image_compressor.rs     # strategy: images
│           └── video_compressor.rs     # strategy: video
└── tests/
    ├── common/mod.rs
    ├── feature_assets.rs           # HTTP feature tests (Rocket + memory adapters)
    └── e2e_assets.rs               # E2E: PostgreSQL + MinIO + ffmpeg
```

Patterns used:

- **Repository pattern** — `AssetRepository` port with PostgreSQL and in-memory adapters.
- **Adapter pattern** — `ObjectStorage` port; MinIO/S3 and in-memory adapters; switch
  MinIO → AWS S3 by changing config only (endpoint/region/credentials/path style).
- **Strategy + registry** — `Compressor` strategy per `MediaKind`; `CompressionRegistry`
  selects the image or video compressor. Policies come from `compression` config.
- **Ports & adapters** — application service depends only on traits; `build_rocket`
  injects concrete adapters so tests can swap them.

## Endpoints

| Method | Path | Description |
|---|---|---|
| `GET` | `/healthz` | Liveness + DB/storage readiness |
| `POST` | `/api/v1/assets` | Multipart upload (`file`, optional `compress=true`). Returns 201 metadata with unique `code`. |
| `GET` | `/api/v1/assets/<code>` | Fetch asset metadata by unique code (case-insensitive). |
| `GET` | `/api/v1/assets/<code>/content` | Stream binary content with stored content type. |
| `POST` | `/api/v1/assets/<code>/compress` | Compress stored image/video and update metadata + storage object. |

### gRPC / Protobuf

`api/proto/asset/v1/asset.proto` defines `edulink.asset.v1.AssetService`:

| RPC | Description |
|---|---|
| `UploadAsset(UploadAssetRequest)` | Upload filename/content_type/data (optional compress) -> `Asset` |
| `GetAsset(GetAssetRequest)` | Lookup metadata by code -> `Asset` |
| `GetAssetContent(GetAssetRequest)` | Metadata + binary bytes by code |
| `CompressAsset(GetAssetRequest)` | Compress stored image/video -> updated `Asset` |

`build.rs` compiles the proto with a vendored `protoc` (`protoc-bin-vendored`) and
`tonic-prost-build`, so no system `protoc` is required. Application errors map
to gRPC statuses: validation -> `InvalidArgument`, missing -> `NotFound`,
non-compressible -> `FailedPrecondition`, internal/storage -> `Internal`.

Error bodies are JSON on HTTP: `{"error": {"code": "...", "message": "..."}}` with stable
codes such as `ASSET_NOT_FOUND`, `VALIDATION_FAILED`, `NOT_COMPRESSIBLE`,
`PAYLOAD_TOO_LARGE`.

Unique codes use Crockford Base32 with the `AST-` prefix (16 characters total),
generated from UUID v4 bytes and enforced unique by a PostgreSQL constraint.
Retrieval accepts lowercase input and normalizes it.

## Data Ownership

Owns the `assets` table (in the `edulink_asset` database) and objects under
`assets/<code>` in the configured bucket. Cross-service references should use
immutable asset codes (and/or returned `id`).

## Configuration & DopBase Secrets

`configs/config.yaml` holds non-secret development defaults. Runtime values and
secrets are injected by DopBase when the service starts through
`dopbase run edulink-asset/development -- asset`. Compose only passes
`DOPBASE_SERVER`, `DOPBASE_ENV`, and `DOPBASE_TOKEN`.

Create a DopBase environment `edulink-asset` / `development` with these keys:

| Key | Example / notes |
|---|---|
| `ASSET_DATABASE_URL` | `postgres://postgres:postgres@127.0.0.1:5432/edulink_asset` (use `host.docker.internal` inside compose) |
| `ASSET_DATABASE_MAX_CONNECTIONS` | `10` |
| `ASSET_HTTP_ADDR` | `0.0.0.0:8103` |
| `ASSET_GRPC_ADDR` | `0.0.0.0:9103` | gRPC listen address |
| `ASSET_STORAGE_PROVIDER` | `minio` or `s3` (or `memory` for local dev) |
| `ASSET_S3_ENDPOINT` | MinIO `http://127.0.0.1:9500`; AWS `https://s3.<region>.amazonaws.com` |
| `ASSET_S3_REGION` | `us-east-1` |
| `ASSET_S3_BUCKET` | `edulink-media` |
| `ASSET_S3_ACCESS_KEY` | MinIO or AWS access key |
| `ASSET_S3_SECRET_KEY` | MinIO or AWS secret key |
| `ASSET_S3_PATH_STYLE` | `true` for MinIO, `false` for AWS virtual-hosted style |
| `ASSET_IMAGE_QUALITY` | `80` |
| `ASSET_IMAGE_MAX_DIMENSION` | `1920` |
| `ASSET_VIDEO_CRF` | `28` |
| `ASSET_VIDEO_PRESET` | `veryfast` |
| `ASSET_VIDEO_MAX_HEIGHT` | `720` |
| `ASSET_VIDEO_AUDIO_BITRATE` | `96k` |
| `ASSET_FFMPEG_BIN` / `ASSET_FFPROBE_BIN` | `ffmpeg` / `ffprobe` |
| `ASSET_MAX_UPLOAD_MB` | `512` |

Add `DOPBASE_ASSET_TOKEN` to the untracked root `.env` with a token from the
DopBase UI / CLI. Docker Compose includes `infra/dopbase/docker-compose.yml`.

## Run

```bash
# Local (PostgreSQL + MinIO available; ffmpeg installed)
cd apps/asset
cargo run

# Docker Compose (loads secrets via DopBase)
DOPBASE_ASSET_TOKEN=... docker compose -f apps/asset/docker-compose.yml up --build
```

The service applies `migrations/0001_create_assets.sql` idempotently on startup
and creates the bucket when it does not exist.

## Tests

```bash
cd apps/asset

# Unit tests (16) + feature tests (8, including gRPC upload/get/content); e2e skips unless ASSET_E2E=1
cargo test

# Full E2E against real PostgreSQL, MinIO, and ffmpeg
ASSET_E2E=1 \
ASSET_E2E_DATABASE_URL=postgres://postgres:postgres@127.0.0.1:5432/edulink_asset \
ASSET_E2E_S3_ENDPOINT=http://127.0.0.1:19500 \
ASSET_E2E_S3_BUCKET=edulink-asset-e2e \
cargo test --test e2e_assets -- --nocapture
```

Coverage:

- Unit: unique code generation/parsing, media kind detection, config validation,
  filename/content-type normalization, image compression (resize/quality/size),
  video compression (height cap, container signature, error path).
- Feature: Rocket HTTP flow with in-memory repository/storage — upload, lookup by
  code, content streaming, inline compression, compress endpoint, video
  transcode, error responses.
- E2E: real Rocket server + PostgreSQL row + MinIO object + ffmpeg, including
  verifying compressed bytes are stored in MinIO and metadata persisted in
  PostgreSQL.
