from __future__ import annotations

import strawberry


@strawberry.type
class ReportCardType:
    id: strawberry.ID
    student_id: strawberry.ID
    academic_year_id: strawberry.ID
    status: str
    final_average: float | None
    payload_json: str
    published_at: str | None


@strawberry.input
class GradeEntryInput:
    student_id: strawberry.ID
    score: float
    comment: str | None = None


@strawberry.type
class AssessmentType:
    id: strawberry.ID
    class_id: strawberry.ID
    subject_id: strawberry.ID | None
    title: str
    assessment_type: str
    category: str = "daily"
    max_score: float = 100.0
    academic_year_id: strawberry.ID | None = None


@strawberry.type
class GradeType:
    id: strawberry.ID
    assessment_id: strawberry.ID
    student_id: strawberry.ID
    score: float
    comment: str | None
