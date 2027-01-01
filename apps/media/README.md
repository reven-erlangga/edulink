# Media Service

Flask + PostgreSQL microservice (feature-driven) for EduLink media: upload
endpoints migrated from `backend/app/main.py` + `backend/app/api/media.py`,
speech-to-text / attendance voice parsing, and learning-video transcoding into
segmented multi-rendition HLS with public streaming.

## Features

| Feature | Endpoints | Notes |
|---|---|---|
| Uploads | `POST /uploads/avatar`, `/uploads/logo`, `/uploads/chat`, `/uploads/attendance`, `/uploads/material`; `GET /media/object/<key>` | JSON base64 data URL for avatar/logo/chat/attendance; multipart `file` for material. Validates type/magic bytes and size limits from config/platform settings. Shared bearer auth; avatar/logo/chat need any valid token, attendance needs `attendance.write`, material needs `assessment.write`. |
| Object proxy | `GET /media/object/<key>` | Public stable URLs with whitelist prefixes (`avatars/`, `logos/`, `chat/`, `attendance/`, `materials/`), anti-traversal, HTTP `Range` support. |
| Speech / STT | `POST /api/v1/media/speech/transcribe`, `POST /attendance/voice` | Generic transcription + attendance voice review-first parser (`proposals`, `ambiguous`, `conflicts`, `unrecognized`, `ignored`). `stub` provider for dev/tests; `local` provider uses `faster-whisper` (optional, lazy import). Attendance voice checks class/roster/session through academic service, config/consent through platform service, size + rate limits, max duration, and maps STT errors (`BAD_AUDIO` 400, `AUDIO_TOO_LONG` 422, `STT_TIMEOUT` 504, `STT_UNAVAILABLE` 503). Audio is processed in memory and never persisted. |
| Videos | `POST /videos?wait=false|true`, `POST /videos/<id>/retry`, `GET/PUT/PATCH/DELETE /api/v1/media/videos[/<id>]` | Multipart upload (`file`/`video`, `classId`, optional `subjectId`, `title`, `description`). Stores source in object storage, persists metadata in PostgreSQL `vid`, probes with ffprobe and transcodes with ffmpeg to multi-rendition HLS (`master.m3u8`, `<height>p/index.m3u8`, `seg_XXXXX.ts`, `thumb.jpg`). Background threading when `wait=false`; retry resets failed/processing rows. |
| Public video streaming | `GET /media/t/<subdomain>/videos/<id>/meta`, `/media/t/<subdomain>/videos/<id>` (`master.m3u8`), `/media/t/<subdomain>/videos/<id>/<asset>` | Serves master/rendition playlists, `.ts` segments, `thumb.jpg`, `source` and JSON meta. Whitelisted asset paths, traversal protection, `Range` (206) support, immutable cache headers for segments, `409 VIDEO_PROCESSING` for non-ready assets. Serialized response includes `hls_url`, `master_playlist_url`, `mp4_url`, `thumbnail_url`, `embed_url`, `watch_url`, `embed_code`, `renditions`. |

Error body: `{"error":{"code":"...","message":"..."}}` using the same stable
codes as other services (`VALIDATION_FAILED`, `BAD_REQUEST`, `UNAUTHORIZED`,
`PERMISSION_DENIED`, `NOT_FOUND`, `CONFLICT`, `PAYLOAD_TOO_LARGE`,
`SERVICE_UNAVAILABLE`, `STORAGE_UNAVAILABLE`, `VIDEO_PROCESSING`,
`RATE_LIMITED`, etc.).

## Layout (feature-driven)

```text
apps/media/
├── app/
│   ├── main.py                 # Flask app factory, auth filter, public paths, errors
│   ├── config.py               # YAML + MEDIA_* env config/policy
│   ├── auth.py                 # shared HS256 JWT verifier + role helpers
│   ├── errors.py               # stable JSON error type
│   ├── storage.py              # ObjectStorage adapters: memory / fs / s3 (MinIO)
│   ├── streaming.py            # Range-capable streaming response helper
│   ├── integrations.py         # academic/platform HTTP gateways + rate limiter
│   └── features/
│       ├── uploads/            # domain validators + service + blueprint
│       ├── speech/             # stt engine, voice parser, service + blueprint
│       └── videos/             # domain/serialize, repository, postgres repo, processing, service, api
├── configs/config.yaml
├── migrations/0001_init.sql    # vid (learning video metadata + HLS state)
├── requirements.txt            # Flask, psycopg, requests, PyYAML, boto3, pytest
├── requirements-stt.txt        # optional faster-whisper runtime for local STT
├── tests/{unit,feature,integration,e2e}
├── Dockerfile, docker-entrypoint.sh, docker-compose.yml, Makefile
└── README.md
```

## External integrations & boundaries

- **Academic** (`MEDIA_ACADEMIC_URL`, token forwarded): class lookup
  (`GET /api/v1/classes/{id}`), subject existence (`GET /api/v1/subjects`),
  attendance roster (`GET /api/v1/attendance/classes/{class_id}/roster`) and
  session validation (`GET /api/v1/attendance/sessions/{id}`).
- **Platform** (`MEDIA_PLATFORM_URL`, token forwarded): school-settings config
  (`GET /api/v1/school-settings/config?school_id=...`) and voice consent status
  (`GET /api/v1/school-settings/voice-consent/{school_id}`). Values fall back to
  `MEDIA_*` config when platform is unavailable.
- **Object storage**: `MEDIA_STORAGE_DRIVER=memory|fs|s3`.
  - `memory`: thread-safe in-memory store for feature/dev tests.
  - `fs`: files under `MEDIA_STORAGE_DIR` with `.meta` sidecars and empty-dir
    pruning on delete.
  - `s3`: MinIO/S3 via lazy `boto3` client (`MEDIA_S3_ENDPOINT/ACCESS_KEY/SECRET_KEY/REGION/BUCKET`).
- **Video**: `ffmpeg` + `ffprobe` binaries (config `MEDIA_FFMPEG_BIN`,
  `MEDIA_FFPROBE_BIN`). HLS segment count includes all renditions (max segments
  across renditions), thumbnail is stored at `videos/<org>/<id>/thumb.jpg`.
- **No cross-service source imports**; only HTTP + shared JWT contract.

Storage keys:

- `avatars/<uuidhex>.<ext>`, `logos/<uuidhex>.<ext>`
- `chat/<uuidhex>.<ext>`, `attendance/<uuidhex>.<ext>`, `materials/<uuidhex>.<ext>`
- `videos/<org_id>/<video_id>/source.<ext>`
- `videos/<org_id>/<video_id>/hls/master.m3u8`, `.../<height>p/index.m3u8`, `.../<height>p/seg_XXXXX.ts`
- `videos/<org_id>/<video_id>/thumb.jpg`

## Configuration

`configs/config.yaml` defaults + `MEDIA_*` env overrides:

| Env | Default | Notes |
|---|---|---|
| `MEDIA_CONFIG_PATH` | `configs/config.yaml` | YAML path |
| `MEDIA_HTTP_HOST` / `MEDIA_HTTP_PORT` | `0.0.0.0` / `8110` | Listen address |
| `MEDIA_DB_STORE` | `memory` | `postgres` in compose/CI/E2E |
| `MEDIA_DATABASE_URL` | `postgresql://media:media@127.0.0.1:5443/edulink_media` | Postgres DSN |
| `MEDIA_JWT_SECRET` / `MEDIA_JWT_ISSUER` / `MEDIA_JWT_AUDIENCE` / `MEDIA_JWT_LEEWAY_SECONDS` | dev fallback / `edulink` / empty / `0` | Shared JWT verification |
| `MEDIA_ACADEMIC_URL` | empty | Academic service base URL |
| `MEDIA_PLATFORM_URL` | empty | Platform service base URL |
| `MEDIA_GATEWAY_TIMEOUT_SECONDS` | `5` | Gateway timeout |
| `MEDIA_STORAGE_DRIVER` | `memory` | `memory`, `fs`, or `s3` |
| `MEDIA_STORAGE_DIR` | empty | Required for `fs` |
| `MEDIA_S3_ENDPOINT` / `MEDIA_S3_ACCESS_KEY` / `MEDIA_S3_SECRET_KEY` / `MEDIA_S3_REGION` / `MEDIA_S3_BUCKET` | MinIO EnvKit defaults | S3-compatible storage |
| `MEDIA_PUBLIC_BASE_URL` | empty | Public URL base for returned media/video URLs; empty uses request host |
| `MEDIA_FRONTEND_URL` | `http://localhost:4321` | Embed/watch URL frontend base |
| `MEDIA_SUBDOMAIN` | `demo` | Fallback subdomain for public streaming URLs when token lacks tenant claim |
| `MEDIA_AVATAR_MAX_BYTES` | `1500000` | Avatar/logo max bytes |
| `MEDIA_CHAT_MAX_BYTES` | `5242880` | Chat attachment max bytes |
| `MEDIA_ATTENDANCE_MAX_BYTES` | `5242880` | Attendance evidence max bytes |
| `MEDIA_MATERIAL_MAX_UPLOAD_MB` | `25` | Fallback material max MB (platform `storage.material_max_upload_mb` overrides) |
| `MEDIA_VIDEO_MAX_UPLOAD_MB` | `512` | Fallback video max MB (platform `storage.video_max_upload_mb` overrides) |
| `MEDIA_VIDEO_HLS_SEGMENT_SECONDS` | `6` | HLS segment length (clamped 1–30; platform `video.hls_segment_seconds` overrides) |
| `MEDIA_VIDEO_RENDITION_HEIGHTS` | `360,720,1080` | Comma-separated rendition heights (platform `video.rendition_heights` overrides) |
| `MEDIA_FFMPEG_BIN` / `MEDIA_FFPROBE_BIN` | `ffmpeg` / `ffprobe` | Binary paths |
| `MEDIA_STT_PROVIDER` | `local` | `local` (faster-whisper) or `stub` |
| `MEDIA_STT_MODEL` / `MEDIA_STT_DEVICE` / `MEDIA_STT_COMPUTE_TYPE` / `MEDIA_STT_MODEL_DIR` | `small` / `cpu` / `int8` / empty | Local STT options |
| `MEDIA_STT_TIMEOUT_SECONDS` / `MEDIA_STT_MAX_AUDIO_SECONDS` | `45` / `30` | STT timeout and max generic audio duration |
| `MEDIA_STT_STUB_TEXT` | `semua hadir` | Stub transcript |
| `MEDIA_VOICE_ENABLED` / `MEDIA_VOICE_REQUIRE_CONSENT` | `false` / `false` | Fallback school voice config (platform settings override) |
| `MEDIA_VOICE_MAX_AUDIO_MB` / `MAX_AUDIO_SECONDS` / `RATE_PER_MINUTE` | `5` / `30` / `10` | Fallback voice limits |
| `MEDIA_VOICE_MATCH_MIN_SCORE` / `AMBIGUOUS_MARGIN` | `0.72` / `0.08` | Voice parser thresholds |

### DopBase

Container entrypoint executes `dopbase run "$DOPBASE_ENV" -- "$@"` when
`DOPBASE_ENV` and `DOPBASE_TOKEN` are set. Recommended environment
`media/development` containing e.g. `MEDIA_JWT_SECRET`, `MEDIA_DATABASE_URL`,
`MEDIA_S3_*`, `MEDIA_STT_*`, `MEDIA_ACADEMIC_URL`, `MEDIA_PLATFORM_URL`.
Compose includes `infra/dopbase/docker-compose.yml` and only passes
`DOPBASE_SERVER`, `DOPBASE_ENV`, and `DOPBASE_TOKEN` (`DOPBASE_MEDIA_TOKEN`).

## Database

PostgreSQL database `edulink_media` with one table:

- `vid` — learning video metadata and HLS processing state:
  `id`, `org_id`, `school_id`, `class_id`, `subject_id`, `teacher_id`,
  `subdomain`, `title`, `description`, `original_filename`, `source_mime`,
  `source_key`, `status` (`processing|ready|failed`), `error_message`,
  `duration_seconds`, `width`, `height`, `size_bytes`, `hls_prefix`,
  `thumbnail_key`, `renditions` JSONB, `segments_count`, `segment_seconds`,
  `processing_ms`, `created_at`, `updated_at`.

Schema is applied idempotently by `PostgresVideoRepository` on startup and
mounted by compose for fresh volumes (`migrations/0001_init.sql`).

## Running

```bash
# Compose: media (:8110) + Postgres (:5443) + MinIO (:9501/:9502) + dopbase
COMPOSE_PROFILES=media docker compose up -d media-postgres media-minio media

# Local (memory storage + memory repo, stub STT)
cd apps/media
python -m venv .venv && . .venv/bin/activate
pip install -r requirements.txt
MEDIA_STT_PROVIDER=stub python run.py
```

For local real STT install `requirements-stt.txt` (`faster-whisper`); Docker
builds with `ARG INSTALL_STT=true` by default and installs ffmpeg too.

## Testing

```bash
cd apps/media
pytest -q tests/unit tests/feature                # hermetic unit + feature

# Integration + E2E against real PostgreSQL (:5443), real Flask, FS storage, ffmpeg, and HTTP stubs
MEDIA_E2E_DATABASE_URL="postgresql://media:media@127.0.0.1:5443/edulink_media" \
  pytest -q tests/unit tests/feature tests/integration tests/e2e
```

Coverage:

- Unit: JWT verifier/permissions, config/YAML/env validation, memory/fs storage
  CRUD + range, upload validators, speech helpers (WAV probe/validation, stub
  provider, error mapping), Indonesian voice parser (exceptions/collective/
  fuzzy/ambiguous/conflicts), video domain (type/magic/renditions/bitrate/
  serialization/asset whitelist).
- Feature: Flask HTTP flows for all upload endpoints + object proxy/range,
  generic transcription + attendance voice auth/config/consent/rate-limit/
  parsing/errors, video upload/transcode/HLS streaming/range/embed/retry/
  background processing/management/delete/validation failures.
- Integration: `PostgresVideoRepository` CRUD/JSONB/status/ready/meta/delete.
- E2E: real Flask server + real PostgreSQL + FS storage + real ffmpeg + HTTP
  stubs for academic/platform, covering uploads, speech/voice, HLS streaming,
  retry and cleanup.
