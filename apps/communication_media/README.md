# S5 · Communication & Media

## Purpose

Own user communication and heavy media/content processing.

## Boundaries

**In scope**

- Notifications and announcements
- Class chat rooms, messages, read state, attachments
- WebSocket chat delivery
- Push subscriptions and delivery
- Uploads and object storage
- Media proxy and streaming
- Video transcoding and processing
- Speech processing and PDF report generation workers

**Out of scope**

- Student, guardian, teacher master data
- Academic grades and assignments
- Attendance and exam records
- Payment records
- Auth and permission definitions

## Owned Data

`notifications`, `announcements`, `chat_rooms`, `chat_messages`,
`chat_attachments`, `chat_read_state`, `push_subscriptions`, object storage
buckets and keys, and media processing job state.

Learning content metadata such as `learning_videos` rows remain owned by S2;
S5 owns binary objects and transcoding state.

## Current Source Modules

- `backend/app/features/communications`
- `backend/app/services/{chat_broker,push,storage,video_processing,speech,report_pdf}.py`
- `backend/app/api/media.py`
- Upload, speech, chat WebSocket, telemetry endpoints in `backend/app/main.py`

## Cross-Service Contracts

- Exposes notification command, push, storage, media URL, speech, PDF APIs.
- Uses S1 for permission checks and config.
- Reads student/class references from S4 and S2 for targeting and authorization.

## Extraction Order

After S4 and S2 because notifications and media need user/student/class context.
Run media, speech, and PDF jobs in dedicated workers.
