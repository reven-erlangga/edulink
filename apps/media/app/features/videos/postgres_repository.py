"""PostgreSQL video repository using psycopg (sync, dict rows)."""
from __future__ import annotations

import json
import threading
from datetime import datetime
from pathlib import Path
from typing import Any

import psycopg
from psycopg.rows import dict_row
from psycopg.types.json import Jsonb

SCHEMA_PATH = Path(__file__).resolve().parents[3] / "migrations" / "0001_init.sql"

VIDEO_COLS = (
    "id::text, org_id::text, school_id::text, class_id::text, COALESCE(subject_id::text,'') AS subject_id, "
    "COALESCE(teacher_id::text,'') AS teacher_id, subdomain, title, description, "
    "original_filename, source_mime, source_key, status, error_message, duration_seconds, "
    "width, height, size_bytes, hls_prefix, thumbnail_key, renditions, segments_count, "
    "segment_seconds, processing_ms, created_at, updated_at"
)


class PostgresVideoRepository:
    def __init__(self, dsn: str, apply_schema: bool = True) -> None:
        self._lock = threading.RLock()
        self._conn = psycopg.connect(dsn, row_factory=dict_row)
        if apply_schema:
            self.ensure_schema()

    def ensure_schema(self) -> None:
        sql = SCHEMA_PATH.read_text()
        with self._lock:
            with self._conn.cursor() as cur:
                for stmt in sql.split(";"):
                    stmt = stmt.strip()
                    if stmt:
                        cur.execute(stmt)
            self._conn.commit()

    def close(self) -> None:
        with self._lock:
            self._conn.close()

    def _one(self, sql: str, params: tuple[Any, ...] = ()) -> dict[str, Any] | None:
        with self._lock:
            with self._conn.cursor() as cur:
                cur.execute(sql, params)
                row = cur.fetchone()
            self._conn.commit()
        return dict(row) if row is not None else None

    def _all(self, sql: str, params: tuple[Any, ...] = ()) -> list[dict[str, Any]]:
        with self._lock:
            with self._conn.cursor() as cur:
                cur.execute(sql, params)
                rows = cur.fetchall()
            self._conn.commit()
        return [dict(r) for r in rows]

    def _exec(self, sql: str, params: tuple[Any, ...] = ()) -> None:
        with self._lock:
            with self._conn.cursor() as cur:
                cur.execute(sql, params)
            self._conn.commit()

    @staticmethod
    def _normalize(row: dict[str, Any] | None) -> dict[str, Any] | None:
        if row is None:
            return None
        out = dict(row)
        if isinstance(out.get("renditions"), str):
            try:
                out["renditions"] = json.loads(out["renditions"])
            except ValueError:
                out["renditions"] = []
        if out.get("duration_seconds") is not None:
            out["duration_seconds"] = float(out["duration_seconds"])
        return out

    def ping(self) -> None:
        self._one("SELECT 1 AS ok")

    def insert_video(self, row: dict[str, Any]) -> None:
        self._exec(
            "INSERT INTO vid (id, org_id, school_id, class_id, subject_id, teacher_id, subdomain, "
            "title, description, original_filename, source_mime, source_key, status, error_message, "
            "duration_seconds, width, height, size_bytes, hls_prefix, thumbnail_key, renditions, "
            "segments_count, segment_seconds, processing_ms, created_at, updated_at) "
            "VALUES (%s::uuid,%s::uuid,%s::uuid,%s::uuid,NULLIF(%s,'')::uuid,NULLIF(%s,'')::uuid,%s,"
            "%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s::jsonb,%s,%s,%s,%s,%s)",
            (
                row["id"], row["org_id"], row["school_id"], row["class_id"], row.get("subject_id") or "",
                row.get("teacher_id") or "", row.get("subdomain") or "demo", row["title"],
                row.get("description"), row.get("original_filename"), row.get("source_mime"),
                row["source_key"], row.get("status") or "processing", row.get("error_message"),
                row.get("duration_seconds"), row.get("width"), row.get("height"),
                int(row.get("size_bytes") or 0), row.get("hls_prefix"), row.get("thumbnail_key"),
                json.dumps(row.get("renditions") or []), int(row.get("segments_count") or 0),
                int(row.get("segment_seconds") or 6), row.get("processing_ms"),
                row.get("created_at") or datetime.now(), row.get("updated_at") or datetime.now(),
            ),
        )

    def get_video(self, org_id: str, video_id: str) -> dict[str, Any] | None:
        row = self._one(
            f"SELECT {VIDEO_COLS} FROM vid WHERE id=%s::uuid AND org_id=%s::uuid",
            (video_id, org_id),
        )
        return self._normalize(row)

    def get_public_video(self, subdomain: str, video_id: str) -> dict[str, Any] | None:
        row = self._one(
            f"SELECT {VIDEO_COLS} FROM vid WHERE id=%s::uuid AND (subdomain=%s OR %s='')",
            (video_id, subdomain, subdomain),
        )
        return self._normalize(row)

    def list_videos(self, org_id: str, class_id: str | None = None) -> list[dict[str, Any]]:
        rows = self._all(
            f"SELECT {VIDEO_COLS} FROM vid WHERE org_id=%s::uuid AND (%s='' OR class_id::text=%s) "
            "ORDER BY created_at DESC, id DESC LIMIT 100",
            (org_id, class_id or "", class_id or ""),
        )
        return [self._normalize(r) for r in rows if r is not None]  # type: ignore[misc]

    def update_status(self, video_id: str, status: str, error_message: str | None = None) -> None:
        self._exec(
            "UPDATE vid SET status=%s, error_message=%s, updated_at=now() WHERE id=%s::uuid",
            (status, error_message, video_id),
        )

    def update_ready(self, video_id: str, manifest: dict[str, Any]) -> None:
        self._exec(
            "UPDATE vid SET status='ready', error_message=NULL, duration_seconds=%s, width=%s, "
            "height=%s, renditions=%s::jsonb, segments_count=%s, segment_seconds=%s, "
            "hls_prefix=%s, thumbnail_key=%s, processing_ms=%s, updated_at=now() WHERE id=%s::uuid",
            (
                manifest.get("duration_seconds"), manifest.get("width"), manifest.get("height"),
                json.dumps(manifest.get("renditions") or []), int(manifest.get("segments_count") or 0),
                int(manifest.get("segment_seconds") or 6), manifest.get("hls_prefix"),
                manifest.get("thumbnail_key"), manifest.get("processing_ms"), video_id,
            ),
        )

    def update_meta(self, org_id: str, video_id: str, title: str | None,
                    description: str | None) -> dict[str, Any] | None:
        row = self._one(
            "UPDATE vid SET title=COALESCE(%s, title), description=COALESCE(%s, description), "
            "updated_at=now() WHERE id=%s::uuid AND org_id=%s::uuid RETURNING "
            + VIDEO_COLS,
            (title, description, video_id, org_id),
        )
        return self._normalize(row)

    def delete_video(self, org_id: str, video_id: str) -> bool:
        with self._lock:
            with self._conn.cursor() as cur:
                cur.execute(
                    "DELETE FROM vid WHERE id=%s::uuid AND org_id=%s::uuid RETURNING id",
                    (video_id, org_id),
                )
                deleted = cur.fetchone()
            self._conn.commit()
        return deleted is not None
