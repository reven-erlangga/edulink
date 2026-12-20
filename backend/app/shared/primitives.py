"""Shared kernel — primitives."""
from __future__ import annotations

import uuid
from dataclasses import dataclass
from typing import NewType

OrganizationId = NewType("OrganizationId", uuid.UUID)
SchoolId = NewType("SchoolId", uuid.UUID)
UserId = NewType("UserId", uuid.UUID)
StudentId = NewType("StudentId", uuid.UUID)
ClassId = NewType("ClassId", uuid.UUID)
ExamId = NewType("ExamId", uuid.UUID)
AttemptId = NewType("AttemptId", uuid.UUID)
QuestionId = NewType("QuestionId", uuid.UUID)


def parse_uuid(value: object, *, label: str = "id") -> uuid.UUID:
    """Parse UUID atau raise ValueError dengan label yang jelas."""
    if isinstance(value, uuid.UUID):
        return value
    try:
        return uuid.UUID(str(value))
    except (ValueError, TypeError, AttributeError) as exc:
        raise ValueError(f"{label} tidak valid") from exc


@dataclass(frozen=True, slots=True)
class PageRequest:
    limit: int = 50
    offset: int = 0

    @classmethod
    def normalize(cls, limit: int | None, offset: int | None, *, max_limit: int = 200, default_limit: int = 50) -> "PageRequest":
        lim = int(limit) if limit is not None else int(default_limit)
        off = int(offset) if offset is not None else 0
        lim = max(1, min(lim, max(1, int(max_limit))))
        off = max(0, off)
        return cls(limit=lim, offset=off)


@dataclass(frozen=True, slots=True)
class Page:
    items: tuple[object, ...]
    total: int
    limit: int
    offset: int

    @property
    def has_next(self) -> bool:
        return self.offset + len(self.items) < self.total
