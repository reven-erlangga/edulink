"""Konteks akademik reusable (sekolah → tahun ajaran → semester) + next-lesson murni.

Modul ini adalah bagian shared kernel: dipakai lintas fitur (akademik, dashboard
guru/siswa, ke depan fitur lain) tanpa saling impor antar-feature. Semua SQL di
sini read-only dan tetap berjalan di bawah `pinned_session` (RLS aktif).

Prinsip:
- Tidak ada default bisnis yang ditanam di kode: sekolah/tahun/semester
  di-resolve dari DB; zona waktu dari `schools.timezone` fallback
  `organization_settings.timezone`; ambang next-lesson datang dari config engine.
- Filter memakai kolom ber-index (lihat migrasi 0034_academic_context):
  `timetable_slots(school_id, semester_id)`, `classes(school_id, academic_year_id)`,
  `academic_years(school_id, is_active)`, `semesters(academic_year_id, is_active)`.
- Perhitungan waktu memakai zona waktu sekolah (bukan hardcode Asia/Jakarta).
"""
from __future__ import annotations

from dataclasses import dataclass
from datetime import date, datetime, time, timedelta, timezone
from typing import Any
from uuid import UUID
from zoneinfo import ZoneInfo, ZoneInfoNotFoundError

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection


class AcademicContextError(Exception):
    """Konteks tidak valid / di luar cakupan; `code` mengikuti ext code GraphQL."""

    def __init__(self, message: str, code: str = "BAD_REQUEST") -> None:
        super().__init__(message)
        self.code = code


@dataclass(frozen=True)
class LessonSlot:
    """Slot jadwal yang sudah di-join dengan kelas & mapel (input murni)."""

    slot_id: str
    class_id: str
    class_name: str
    subject_id: str | None
    subject_name: str | None
    room: str | None
    day_of_week: int
    start_time: str
    end_time: str
    semester_id: str | None = None


def parse_hhmm(value: Any) -> int | None:
    """'07:00' / '07:00:00' / time → menit sejak 00:00; None bila tak valid."""
    if value is None:
        return None
    if isinstance(value, time):
        return value.hour * 60 + value.minute
    parts = str(value).strip().split(":")
    if len(parts) < 2:
        return None
    try:
        hour = int(parts[0])
        minute = int(parts[1])
    except ValueError:
        return None
    if hour < 0 or hour > 23 or minute < 0 or minute > 59:
        return None
    return hour * 60 + minute


def normalize_hhmm(value: Any) -> str:
    """Normalisasi string jam ke HH:MM untuk payload UI."""
    minutes = parse_hhmm(value)
    if minutes is None:
        return str(value or "")
    return f"{minutes // 60:02d}:{minutes % 60:02d}"


def _iso(value: Any) -> str | None:
    if value is None:
        return None
    if isinstance(value, (datetime, date)):
        return value.isoformat()
    return str(value)


def _as_date(value: Any) -> date | None:
    if value is None:
        return None
    if isinstance(value, datetime):
        return value.date()
    if isinstance(value, date):
        return value
    try:
        return date.fromisoformat(str(value)[:10])
    except ValueError:
        return None


def _resolve_zone(tz_name: str | None) -> ZoneInfo:
    if tz_name:
        try:
            return ZoneInfo(tz_name)
        except (ZoneInfoNotFoundError, ValueError):
            pass
    return ZoneInfo("UTC")


async def resolve_academic_context(
    conn: AsyncConnection,
    *,
    organization_id: str,
    accessible_schools: set[UUID],
    school_id: str | None = None,
    academic_year_id: str | None = None,
    semester_id: str | None = None,
    now: datetime | None = None,
) -> dict[str, Any]:
    """Resolve konteks akademik efektif (sekolah/tahun/semester + waktu lokal).

    Defaults:
    - sekolah: yang diminta (harus dalam `accessible_schools`), atau sekolah
      pertama yang dapat diakses (urut nama) bila tidak diminta.
    - tahun ajaran: yang diminta (validasi milik sekolah), atau tahun aktif
      sekolah; fallback tahun terbaru (`start_date DESC`).
    - semester: yang diminta (validasi milik tahun), atau semester aktif;
      fallback semester pertama pada tahun tsb.
    """
    requested_school: UUID | None = None
    if school_id:
        try:
            requested_school = UUID(str(school_id))
        except ValueError as exc:
            raise AcademicContextError("schoolId tidak valid", "BAD_REQUEST") from exc
        if requested_school not in accessible_schools:
            raise AcademicContextError("sekolah tidak ditemukan/out-of-scope", "NOT_FOUND")

    school_rows = (
        await conn.execute(
            sa_text(
                "SELECT id, name, timezone FROM schools WHERE is_active ORDER BY name"
            )
        )
    ).mappings().all()
    schools = [
        dict(r)
        for r in school_rows
        if UUID(str(r["id"])) in accessible_schools
        and (requested_school is None or UUID(str(r["id"])) == requested_school)
    ]
    if not schools:
        raise AcademicContextError("sekolah tidak ditemukan/out-of-scope", "NOT_FOUND")
    school = schools[0]

    org_tz: str | None = None
    try:
        row = (
            await conn.execute(
                sa_text(
                    "SELECT timezone FROM organization_settings WHERE organization_id = :o LIMIT 1"
                ),
                {"o": str(organization_id)},
            )
        ).first()
        if row and row[0]:
            org_tz = str(row[0])
    except Exception:
        # Tabel settings mungkin belum terisi; fallback ke zona sekolah.
        org_tz = None
    tz_name = str(school.get("timezone") or org_tz or "UTC")
    tzinfo = _resolve_zone(tz_name)
    now_utc = now or datetime.now(timezone.utc)
    if now_utc.tzinfo is None:
        now_utc = now_utc.replace(tzinfo=timezone.utc)
    local_now = now_utc.astimezone(tzinfo)
    today = local_now.date()

    ay_row: dict[str, Any] | None = None
    if academic_year_id:
        try:
            ay_uuid = UUID(str(academic_year_id))
        except ValueError as exc:
            raise AcademicContextError("academicYearId tidak valid", "BAD_REQUEST") from exc
        r = (
            await conn.execute(
                sa_text(
                    "SELECT id, school_id, name, start_date, end_date, is_active "
                    "FROM academic_years WHERE id = :a AND school_id = :s"
                ),
                {"a": str(ay_uuid), "s": str(school["id"])},
            )
        ).mappings().first()
        if r is None:
            raise AcademicContextError("tahun ajaran tidak ditemukan/out-of-scope", "NOT_FOUND")
        ay_row = dict(r)
    else:
        r = (
            await conn.execute(
                sa_text(
                    "SELECT id, school_id, name, start_date, end_date, is_active "
                    "FROM academic_years WHERE school_id = :s "
                    "ORDER BY is_active DESC, start_date DESC NULLS LAST, name DESC LIMIT 1"
                ),
                {"s": str(school["id"])},
            )
        ).mappings().first()
        ay_row = dict(r) if r is not None else None

    sem_row: dict[str, Any] | None = None
    if ay_row is not None:
        if semester_id:
            try:
                sem_uuid = UUID(str(semester_id))
            except ValueError as exc:
                raise AcademicContextError("semesterId tidak valid", "BAD_REQUEST") from exc
            r = (
                await conn.execute(
                    sa_text(
                        "SELECT id, academic_year_id, name, start_date, end_date, is_active "
                        "FROM semesters WHERE id = :m AND academic_year_id = :a"
                    ),
                    {"m": str(sem_uuid), "a": str(ay_row["id"])},
                )
            ).mappings().first()
            if r is None:
                raise AcademicContextError("semester tidak ditemukan/out-of-scope", "NOT_FOUND")
            sem_row = dict(r)
        else:
            r = (
                await conn.execute(
                    sa_text(
                        "SELECT id, academic_year_id, name, start_date, end_date, is_active "
                        "FROM semesters WHERE academic_year_id = :a "
                        "ORDER BY (start_date IS NOT NULL AND end_date IS NOT NULL "
                        "AND CAST(:today AS date) BETWEEN start_date AND end_date) DESC, "
                        "is_active DESC, start_date ASC NULLS LAST, name LIMIT 1"
                    ),
                    {"a": str(ay_row["id"]), "today": today},
                )
            ).mappings().first()
            sem_row = dict(r) if r is not None else None
    elif semester_id:
        raise AcademicContextError("semesterId butuh academicYearId yang valid", "BAD_REQUEST")

    return {
        "school_id": str(school["id"]),
        "school_name": str(school["name"]),
        "timezone": tz_name,
        "academic_year_id": str(ay_row["id"]) if ay_row else None,
        "academic_year_name": str(ay_row["name"]) if ay_row else None,
        "academic_year_start": _iso(ay_row.get("start_date")) if ay_row else None,
        "academic_year_end": _iso(ay_row.get("end_date")) if ay_row else None,
        "academic_year_is_active": bool(ay_row.get("is_active")) if ay_row else False,
        "semester_id": str(sem_row["id"]) if sem_row else None,
        "semester_name": str(sem_row["name"]) if sem_row else None,
        "semester_start": _iso(sem_row.get("start_date")) if sem_row else None,
        "semester_end": _iso(sem_row.get("end_date")) if sem_row else None,
        "semester_is_active": bool(sem_row.get("is_active")) if sem_row else False,
        "today": today.isoformat(),
        "local_time": local_now.isoformat(),
        "now_minutes": local_now.hour * 60 + local_now.minute,
        "weekday": today.weekday(),
        "tzinfo": tzinfo,
    }


def context_period_bounds(context: dict[str, Any]) -> tuple[date | None, date | None]:
    """Batas periode efektif: semester bila ada, lalu tahun ajaran."""
    for prefix in ("semester", "academic_year"):
        start = _as_date(context.get(f"{prefix}_start"))
        end = _as_date(context.get(f"{prefix}_end"))
        if start is not None and end is not None:
            return start, end
    return None, None


def attendance_href(
    class_id: str,
    date_iso: str,
    session_id: str | None = None,
    slot_id: str | None = None,
) -> str:
    """Tautan tindak lanjut kartu pelajaran → halaman presensi kelas."""
    q = f"classId={class_id}&date={date_iso}"
    if session_id:
        q += f"&sessionId={session_id}"
    if slot_id:
        q += f"&slotId={slot_id}"
    return f"/attendance?{q}"


def compute_next_lesson(
    slots: list[LessonSlot],
    *,
    today: date,
    weekday: int,
    now_minutes: int,
    lookahead_days: int,
    lead_minutes: int,
    period_start: date | None = None,
    period_end: date | None = None,
    session_ids: dict[tuple[str, str], str] | None = None,
) -> dict[str, Any] | None:
    """Pilih pelajaran terdekat yang belum selesai (time-aware, zona sekolah).

    - State `ongoing` bila `start <= sekarang < end` (diprioritaskan).
    - State `upcoming` untuk slot hari ini yang belum mulai, lalu hari-hari
      berikutnya dalam `lookahead_days` (dibatasi batas periode akademik).
    - Slot yang sudah berakhir (`end <= sekarang`) dilewati, memakai `end_time`
      asli dari jadwal (bukan asumsi durasi tetap).
    - `starting_soon` = upcoming dan sisa menit ≤ `lead_minutes` (dari config).
    """
    sessions = session_ids or {}
    lead = max(0, int(lead_minutes))
    window = max(0, int(lookahead_days))

    # Di luar periode akademik (mis. memilih semester yang sudah berakhir) →
    # tidak ada pelajaran berikutnya; jangan menampilkan slot basi.
    if period_end is not None and today > period_end:
        return None
    today_in_period = period_start is None or today >= period_start

    def _make(slot: LessonSlot, target: date, day_offset: int, state: str) -> dict[str, Any] | None:
        start_min = parse_hhmm(slot.start_time)
        end_min = parse_hhmm(slot.end_time)
        if start_min is None or end_min is None or end_min <= start_min:
            return None
        minutes_until = day_offset * 1440 + start_min - now_minutes
        minutes_left = max(0, end_min - now_minutes) if state == "ongoing" else max(0, end_min - start_min)
        date_iso = target.isoformat()
        session_id = sessions.get((slot.class_id, date_iso))
        return {
            "state": state,
            "slot_id": slot.slot_id,
            "class_id": slot.class_id,
            "class_name": slot.class_name,
            "subject_id": slot.subject_id,
            "subject_name": slot.subject_name,
            "room": slot.room,
            "day_of_week": int(slot.day_of_week),
            "date": date_iso,
            "day_offset": day_offset,
            "start": normalize_hhmm(slot.start_time),
            "end": normalize_hhmm(slot.end_time),
            "minutes_until": minutes_until,
            "minutes_left": minutes_left,
            "starting_soon": state == "upcoming" and 0 <= minutes_until <= lead,
            "lead_minutes": lead,
            "session_id": session_id,
            "href": attendance_href(slot.class_id, date_iso, session_id, slot.slot_id),
        }

    # 1) Hari ini: ongoing dulu, lalu upcoming terdekat.
    if today_in_period:
        todays = [s for s in slots if int(s.day_of_week) == weekday]
        ongoing: list[tuple[int, LessonSlot]] = []
        upcoming_today: list[tuple[int, LessonSlot]] = []
        for s in todays:
            start_min = parse_hhmm(s.start_time)
            end_min = parse_hhmm(s.end_time)
            if start_min is None or end_min is None or end_min <= start_min:
                continue
            if start_min <= now_minutes < end_min:
                ongoing.append((start_min, s))
            elif start_min > now_minutes:
                upcoming_today.append((start_min, s))
        if ongoing:
            ongoing.sort(key=lambda x: x[0])
            result = _make(ongoing[0][1], today, 0, "ongoing")
            if result is not None:
                return result
        if upcoming_today:
            upcoming_today.sort(key=lambda x: x[0])
            result = _make(upcoming_today[0][1], today, 0, "upcoming")
            if result is not None:
                return result

    # 2) Hari berikutnya dalam lookahead (dibatasi periode akademik).
    for offset in range(1, window + 1):
        target = today + timedelta(days=offset)
        if period_end is not None and target > period_end:
            break
        if period_start is not None and target < period_start:
            continue
        dow = target.weekday()
        candidates: list[tuple[int, LessonSlot]] = []
        for s in slots:
            if int(s.day_of_week) != dow:
                continue
            start_min = parse_hhmm(s.start_time)
            end_min = parse_hhmm(s.end_time)
            if start_min is None or end_min is None or end_min <= start_min:
                continue
            candidates.append((start_min, s))
        if candidates:
            candidates.sort(key=lambda x: x[0])
            result = _make(candidates[0][1], target, offset, "upcoming")
            if result is not None:
                return result
    return None


def slot_row_to_lesson(row: dict[str, Any]) -> LessonSlot:
    """Konversi row repository dashboard → LessonSlot."""
    return LessonSlot(
        slot_id=str(row["id"]),
        class_id=str(row["class_id"]),
        class_name=str(row.get("class_name") or "Kelas"),
        subject_id=str(row["subject_id"]) if row.get("subject_id") else None,
        subject_name=str(row["subject_name"]) if row.get("subject_name") else None,
        room=row.get("room"),
        day_of_week=int(row["day_of_week"]),
        start_time=str(row.get("start_time") or ""),
        end_time=str(row.get("end_time") or ""),
        semester_id=str(row["semester_id"]) if row.get("semester_id") else None,
    )
