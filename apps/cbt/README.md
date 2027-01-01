# CBT Service

Flask + PostgreSQL microservice for Computer-Based Test (CBT) exams, adapted
from `backend/app/features/cbt` (resolvers, domain rules, repository) and
`backend/app/domains/tenant/services/cbt.py`.

## Features

- Exam lifecycle: create draft, add/delete multiple-choice questions/options,
  publish (idempotent), close, delete draft only
- Public/manager config defaults (`exam.*` thresholds from config/env)
- Student attempts: start (deterministic question/option shuffle snapshot),
  autosave answers, submit/auto-grade, timer/grace handling, expiry auto-submit
- Proctoring: event recording (tab hidden, blur, fullscreen, copy/cut/paste,
  etc.), debounce window, per-exam flags, counted violation limit auto-submit
- Monitoring: teacher attempt list + proctor event timeline
- Student/parent `my-exams` (parent read-only) with phase/can_start/result flags
- Optional Messaging service integration: publish exam sends in-app notification
  for each enrolled student through `POST /api/v1/notifications`

## Layout

```text
apps/cbt/
├── app/
│   ├── main.py                 # Flask app factory, auth before_request, errors
│   ├── config.py               # YAML + CBT_* env config/policy
│   ├── auth.py                 # shared HS256 JWT verifier + AuthUser scopes
│   ├── integrations.py         # MessagingNotifier HTTP adapter
│   └── features/cbt/
│       ├── domain/rules.py     # pure grading/shuffle/proctoring helpers
│       ├── repository.py       # repository protocol + memory adapter
│       ├── postgres_repository.py # psycopg PostgreSQL adapter
│       ├── service.py          # CbtService (backend logic port)
│       └── api.py              # Flask blueprint routes
├── configs/config.yaml
├── migrations/0001_init.sql
└── tests/{unit,feature,integration,e2e}
```

## API (`/api/v1/cbt`, Bearer JWT)

| Method | Path | Notes |
|---|---|---|
| `GET` | `/healthz` | Public liveness + DB ping |
| `GET` | `/config/defaults?school_id=` | Manager; exam proctoring defaults |
| `GET` | `/exams?class_id=` | Manager list (teacher assigned/created only) |
| `POST` | `/exams` | Manager; create draft exam |
| `GET` | `/exams/<id>` | Manager detail + questions/keys |
| `DELETE` | `/exams/<id>` | Manager; draft only |
| `POST` | `/exams/<id>/questions` | Manager; add MCQ with 2–6 options, 1 correct |
| `DELETE` | `/questions/<id>` | Manager; draft only |
| `POST` | `/exams/<id>/publish` | Manager; validate questions/answers, notify students |
| `POST` | `/exams/<id>/close` | Manager; close exam |
| `GET` | `/exams/<id>/attempts` | Manager monitoring list |
| `GET` | `/attempts/<id>/events` | Manager proctor event timeline |
| `GET` | `/my-exams?student_id=` | Student own / parent child (read-only) |
| `GET` | `/my-exams/<exam_id>?student_id=` | Single my-exam view |
| `POST` | `/exams/<id>/attempts` | Student start/resume attempt |
| `GET` | `/attempts/<id>` | Student attempt detail (no answer key while running) |
| `GET` | `/attempts/<id>/status` | Student status/timer/score summary |
| `POST` | `/attempts/<id>/answers` | Autosave answer `{question_id, option_id}` |
| `POST` | `/attempts/<id>/submit` | Submit (manual or after grace = auto time_expired) |
| `POST` | `/attempts/<id>/events` | Record proctor event (debounce/limit auto-submit) |

Error body: `{"error":{"code":"...","message":"..."}}`.

## Configuration

`configs/config.yaml` defaults + environment overrides:

| Env | Default | Notes |
|---|---|---|
| `CBT_CONFIG_PATH` | `configs/config.yaml` | YAML path |
| `CBT_HTTP_HOST` / `CBT_HTTP_PORT` | `0.0.0.0` / `8109` | Listen address |
| `CBT_DB_STORE` | `memory` | `postgres` in compose/E2E |
| `CBT_DATABASE_URL` | `postgresql://cbt:cbt@127.0.0.1:5442/edulink_cbt` | Postgres DSN |
| `CBT_JWT_SECRET` / `CBT_JWT_ISSUER` / `CBT_JWT_AUDIENCE` / `CBT_JWT_LEEWAY_SECONDS` | dev fallback / `edulink` / empty / `0` | Shared JWT verification |
| `CBT_MESSAGING_URL` | empty | Optional Messaging HTTP base URL |
| `CBT_MESSAGING_TIMEOUT_SECONDS` | `3` | Messaging timeout |
| `CBT_EXAM_PROCTORING_ENABLED` | `true` | Default exam proctoring flag |
| `CBT_EXAM_TAB_SWITCH_DETECTION` | `true` | Default tab/blur detection |
| `CBT_EXAM_REQUIRE_FULLSCREEN` | `false` | Default fullscreen requirement |
| `CBT_EXAM_BLOCK_COPY_PASTE` | `true` | Default copy/paste block |
| `CBT_EXAM_MAX_VIOLATIONS` | `3` | Default violation limit |
| `CBT_EXAM_EVENT_DEBOUNCE_SECONDS` | `3` | Proctor debounce window |
| `CBT_EXAM_PROCTOR_ARM_DELAY_MS` | `1200` | Client arm delay exposed to client |
| `CBT_EXAM_HEARTBEAT_SECONDS` | `15` | Client heartbeat interval |
| `CBT_EXAM_SUBMIT_GRACE_SECONDS` | `20` | Submit/expiry grace window |

Read-model tables (`class_ref`, `subject_ref`, `teach_ref`, `student_ref`,
`enroll_ref`, `guard_ref`) hold projections from S4/S2 because CBT does not own
class/student master data. Owned tables: `exam`, `ques`, `opt`, `att`, `ans`,
`evt`.

## Running

```bash
# Compose: cbt (:8109) + cbt-postgres (:5442) + dopbase
COMPOSE_PROFILES=cbt docker compose up -d cbt-postgres cbt

# Local:
cd apps/cbt
python -m venv .venv && . .venv/bin/activate
pip install -r requirements.txt
python run.py
```

## Testing

```bash
cd apps/cbt
pytest -q tests/unit tests/feature        # hermetic unit + feature

# Integration + E2E against real PostgreSQL (:5442)
CBT_E2E_DATABASE_URL="postgresql://cbt:cbt@127.0.0.1:5442/edulink_cbt" \
  pytest -q tests/unit tests/feature tests/integration tests/e2e
```

E2E starts the real Flask server + PostgreSQL and a local Messaging stub HTTP
server, verifying exam publish notification delivery end-to-end.
