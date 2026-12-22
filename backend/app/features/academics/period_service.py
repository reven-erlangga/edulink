"""Logika murni periode pembelajaran (tanpa DB) — mudah diuji unit.

Aturan (Pengaturan Akademik):
- Satu periode = satu tahun ajaran: nama turunan `YYYY/YYYY+1` dari start_date.
- Dua semester otomatis: Ganjil (paruh pertama) + Genap (paruh kedua),
  batas di titik tengah rentang tanggal.
- `auto_years` = berapa tahun ke depan dibuat sekaligus (pola tanggal +1 tahun).
- Rentang abnormal ditolak di sini: end <= start, durasi di luar 60–400 hari
  (periode sekolah Indonesia ±12 bulan; nilai di luar itu nyaris pasti salah input).
"""
from __future__ import annotations

from datetime import date, timedelta

MIN_DAYS, MAX_DAYS = 60, 400


def validate_period(start: date, end: date) -> None:
    if end <= start:
        raise ValueError("tanggal selesai harus setelah tanggal mulai")
    days = (end - start).days
    if days < MIN_DAYS or days > MAX_DAYS:
        raise ValueError(f"durasi periode {days} hari di luar kewajaran ({MIN_DAYS}–{MAX_DAYS} hari)")


def year_name(start: date, end: date) -> str:
    return f"{start.year}/{end.year}" if end.year != start.year else f"{start.year}/{start.year + 1}"


def semester_bounds(start: date, end: date) -> list[tuple[str, date, date]]:
    mid = start + timedelta(days=(end - start).days // 2)
    return [("Ganjil", start, mid), ("Genap", mid + timedelta(days=1), end)]


def _plus_one_year(d: date) -> date:
    try:
        return d.replace(year=d.year + 1)
    except ValueError:  # 29 Feb → 28 Feb tahun berikut
        return d.replace(year=d.year + 1, day=28)


def shifted_periods(start: date, end: date, count: int) -> list[tuple[str, date, date]]:
    """`count` periode berurutan mulai dari (start,end), tiap tahun +1 tahun kalender."""
    validate_period(start, end)
    if count < 1 or count > 10:
        raise ValueError("jumlah tahun otomatis harus 1–10")
    out: list[tuple[str, date, date]] = []
    s, e = start, end
    for _ in range(count):
        out.append((year_name(s, e), s, e))
        s, e = _plus_one_year(s), _plus_one_year(e)
    return out


# Seed kurikulum per jenjang (owner seed). Kode stabil = identitas lintas DB.
CURRICULUM_SEED: tuple[dict[str, str], ...] = (
    {"code": "K13-SD", "name": "Kurikulum 2013 — SD/MI", "description": "K13 jenjang SD/MI (kelas 1–6)."},
    {"code": "K13-SMP", "name": "Kurikulum 2013 — SMP/MTs", "description": "K13 jenjang SMP/MTs (kelas 7–9)."},
    {"code": "K13-SMA", "name": "Kurikulum 2013 — SMA/MA", "description": "K13 jenjang SMA/MA (kelas 10–12)."},
    {"code": "K13-SMK", "name": "Kurikulum 2013 — SMK/MAK", "description": "K13 jenjang SMK/MAK (kelas 10–12 + kejuruan)."},
    {"code": "MERDEKA-SD", "name": "Kurikulum Merdeka — SD/MI", "description": "Merdeka jenjang SD/MI (Fase A–C)."},
    {"code": "MERDEKA-SMP", "name": "Kurikulum Merdeka — SMP/MTs", "description": "Merdeka jenjang SMP/MTs (Fase D)."},
    {"code": "MERDEKA-SMA", "name": "Kurikulum Merdeka — SMA/MA", "description": "Merdeka jenjang SMA/MA (Fase E–F)."},
    {"code": "MERDEKA-SMK", "name": "Kurikulum Merdeka — SMK/MAK", "description": "Merdeka jenjang SMK/MAK (Fase E–F + kejuruan)."},
)
