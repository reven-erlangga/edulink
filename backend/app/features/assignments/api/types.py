from __future__ import annotations

import strawberry


@strawberry.type
class AssignmentGql:
    id: strawberry.ID
    class_id: strawberry.ID
    subject_id: strawberry.ID | None
    title: str
    description: str | None
    due_at: str | None
    max_score: float
    status: str
    attachment_url: str | None = None


@strawberry.type
class StudentAssignmentGql:
    """Tugas untuk satu siswa + status pengumpulannya (tampilan wali/siswa)."""

    id: strawberry.ID
    title: str
    description: str | None
    due_at: str | None
    max_score: float
    status: str
    submitted: bool
    score: float | None
    feedback: str | None
    submitted_at: str | None


@strawberry.type
class SubmissionGql:
    id: strawberry.ID
    assignment_id: strawberry.ID
    student_id: strawberry.ID
    student_name: str | None
    content: str | None
    attachment_url: str | None
    score: float | None
    feedback: str | None
    late: bool
    submitted_at: str
    graded_at: str | None


@strawberry.type
class MaterialAttachmentGql:
    id: strawberry.ID
    key: str
    name: str
    mime: str
    size_bytes: int
    url: str


@strawberry.input
class MaterialAttachmentInput:
    key: str
    name: str = "lampiran"
    mime: str = "application/octet-stream"
    size: int = 0


@strawberry.type
class VideoRenditionGql:
    name: str
    width: int
    height: int
    bandwidth: int
    playlist_url: str


@strawberry.type
class LearningVideoGql:
    id: strawberry.ID
    class_id: strawberry.ID
    subject_id: strawberry.ID | None
    teacher_id: strawberry.ID
    title: str
    description: str | None
    status: str
    error_message: str | None
    original_filename: str | None
    source_mime: str | None
    size_bytes: int
    duration_seconds: float | None
    width: int | None
    height: int | None
    segment_seconds: int
    segments_count: int
    processing_ms: int | None
    hls_url: str | None
    master_playlist_url: str | None
    mp4_url: str | None
    thumbnail_url: str | None
    embed_url: str
    watch_url: str
    embed_code: str
    renditions: list[VideoRenditionGql]
    created_at: str
    updated_at: str


@strawberry.type
class MaterialGql:
    id: strawberry.ID
    class_id: strawberry.ID
    subject_id: strawberry.ID | None
    teacher_id: strawberry.ID
    title: str
    description: str | None
    url: str | None
    created_at: str
    video_id: strawberry.ID | None = None
    attachments: list[MaterialAttachmentGql] = strawberry.field(default_factory=list)
