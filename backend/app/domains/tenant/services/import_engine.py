"""Import dry-run engine — Fase 2 data master (plans/06 US-12, plans/20 B4/I5).

Pure, tanpa DB: parse CSV/Excel-sebagai-teks → mapping kolom Indonesia →
validasi per baris → report error baris. Semua ambang/batasan dilewatkan
sebagai argumen (nol angka bisnis hardcoded — plans/17).

Format file (sesuai template unduhan):
- CSV: UTF-8 (boleh dengan BOM), delimiter `;` (fallback `,` bila dominan),
  tanggal `DD/MM/YYYY`, desimal koma tidak relevan di modul siswa.
- Header: alias Indonesia (case-insensitive), kolom tak dikenal dilaporkan
  di `unmapped` dan diabaikan (tidak fatal).

Nomor baris pada error = nomor baris file (header = baris 1), agar cocok
dengan tampilan error di UI import.
"""
from __future__ import annotations

import csv
import io
import re
from collections.abc import Sequence
from dataclasses import dataclass, field
from datetime import date

CANONICAL_FIELDS: tuple[str, ...] = (
    "nis",
    "nisn",
    "full_name",
    "gender",
    "birth_date",
    "birth_place",
    "address",
    "religion",
    "entry_year",
    "class_name",
    "guardian_name",
    "guardian_phone",
    "guardian_relationship",
)

REQUIRED_FIELDS: tuple[str, ...] = ("nis", "full_name")


def _norm_header(h: str) -> str:
    v = (h or "").strip().lower().replace("_", " ")
    v = re.sub(r"\.+", "", v)
    return re.sub(r"\s+", " ", v).strip()


# alias header (sudah dinormalisasi via _norm_header) → field kanonis
HEADER_ALIASES: dict[str, str] = {
    "nis": "nis",
    "no induk": "nis",
    "no induk siswa": "nis",
    "nomor induk": "nis",
    "nomor induk siswa": "nis",
    "nisn": "nisn",
    "no induk nasional": "nisn",
    "nomor induk nasional": "nisn",
    "nama": "full_name",
    "nama lengkap": "full_name",
    "nama siswa": "full_name",
    "fullname": "full_name",
    "full name": "full_name",
    "jk": "gender",
    "l/p": "gender",
    "jenis kelamin": "gender",
    "kelamin": "gender",
    "gender": "gender",
    "tanggal lahir": "birth_date",
    "tgl lahir": "birth_date",
    "tglahir": "birth_date",
    "dob": "birth_date",
    "tempat lahir": "birth_place",
    "alamat": "address",
    "agama": "religion",
    "tahun masuk": "entry_year",
    "angkatan": "entry_year",
    "thn masuk": "entry_year",
    "kelas": "class_name",
    "nama kelas": "class_name",
    "rombel": "class_name",
    "rombongan belajar": "class_name",
    "nama ortu": "guardian_name",
    "nama orang tua": "guardian_name",
    "nama wali": "guardian_name",
    "wali": "guardian_name",
    "orang tua": "guardian_name",
    "hp ortu": "guardian_phone",
    "no hp ortu": "guardian_phone",
    "no hp wali": "guardian_phone",
    "hp wali": "guardian_phone",
    "telepon ortu": "guardian_phone",
    "telp wali": "guardian_phone",
    "hp orang tua": "guardian_phone",
    "hubungan": "guardian_relationship",
    "hubungan wali": "guardian_relationship",
    "relasi": "guardian_relationship",
}

GENDER_MAP: dict[str, str] = {
    "l": "L",
    "lk": "L",
    "laki-laki": "L",
    "lakilaki": "L",
    "p": "P",
    "pr": "P",
    "perempuan": "P",
}


@dataclass(frozen=True)
class RowError:
    row: int  # nomor baris file (header = 1)
    reasons: list[str]


@dataclass(frozen=True)
class DryRunReport:
    total: int  # baris data non-kosong
    valid: int
    errors: list[RowError] = field(default_factory=list)
    missing_columns: list[str] = field(default_factory=list)
    unmapped: list[str] = field(default_factory=list)
    valid_rows: list[dict[str, str]] = field(default_factory=list)


def strip_bom(text: str) -> str:
    """Buang UTF-8 BOM agar header pertama terbaca bersih."""
    return text.lstrip("\ufeff")


def detect_delimiter(sample: str) -> str:
    """Pilih `;` atau `,` berdasar kemunculan di baris header."""
    first_line = (sample or "").splitlines()[0] if sample else ""
    if first_line.count(";") >= first_line.count(",") and ";" in first_line:
        return ";"
    if "," in first_line:
        return ","
    return ";"


def split_rows(text: str, delimiter: str | None = None) -> list[list[str]]:
    """Pecah teks CSV menjadi baris; baris kosong dilewati."""
    clean = strip_bom(text or "")
    if not clean.strip():
        return []
    delim = delimiter or detect_delimiter(clean)
    reader = csv.reader(io.StringIO(clean), delimiter=delim)
    return [r for r in reader if any((c or "").strip() for c in r)]


def map_columns(headers: Sequence[str]) -> tuple[dict[int, str], list[str]]:
    """Petakan header → field kanonis. Balik (index→field, header tak dikenal)."""
    mapping: dict[int, str] = {}
    unmapped: list[str] = []
    for i, h in enumerate(headers):
        canon = HEADER_ALIASES.get(_norm_header(h))
        if canon is None:
            if (h or "").strip():
                unmapped.append(h.strip())
            continue
        if canon not in mapping.values():
            mapping[i] = canon
        # kolom duplikat: pakai kemunculan pertama, sisanya diabaikan
    return mapping, unmapped


def parse_birth_date(raw: str) -> date:
    """Parse `DD/MM/YYYY` ketat (plans/02 L: tanggal Indonesia)."""
    v = (raw or "").strip()
    m = re.fullmatch(r"(\d{1,2})/(\d{1,2})/(\d{4})", v)
    if not m:
        raise ValueError(f"tanggal lahir harus format DD/MM/YYYY (dapat: {v or 'kosong'})")
    d, mo, y = int(m.group(1)), int(m.group(2)), int(m.group(3))
    try:
        return date(y, mo, d)
    except ValueError as e:
        raise ValueError(f"tanggal lahir tidak valid: {v}") from e


def normalize_gender(raw: str) -> str:
    """Normalisasi varian Indonesia → `L` / `P`."""
    v = (raw or "").strip().lower().replace(" ", "").replace("-", "")
    if v in GENDER_MAP:
        return GENDER_MAP[v]
    raise ValueError("jenis kelamin harus L atau P")


def validate_row(
    row: dict[str, str],
    seen_nis: set[str],
    existing_nis: set[str] | None = None,
    today: date | None = None,
) -> list[str]:
    """Validasi satu baris siswa; balik daftar alasan (kosong = valid).

    `seen_nis` berisi NIS upper yang sudah lewat di file ini (deteksi
    duplikat dalam file). `existing_nis` opsional: NIS yang sudah ada di DB.
    """
    reasons: list[str] = []
    nis = (row.get("nis") or "").strip()
    name = (row.get("full_name") or "").strip()

    if not nis:
        reasons.append("NIS wajib diisi")
    elif len(nis) > 30:
        reasons.append("NIS maksimal 30 karakter")
    else:
        key = nis.upper()
        if key in seen_nis:
            reasons.append(f"NIS {nis} duplikat di file ini")
        elif existing_nis is not None and key in {e.upper() for e in existing_nis}:
            reasons.append(f"NIS {nis} sudah terdaftar")

    if not name:
        reasons.append("nama lengkap wajib diisi")

    gender = (row.get("gender") or "").strip()
    if gender:
        try:
            normalize_gender(gender)
        except ValueError:
            reasons.append("jenis kelamin harus L atau P")

    birth = (row.get("birth_date") or "").strip()
    if birth:
        try:
            parsed = parse_birth_date(birth)
            ref = today or date.today()
            if parsed > ref:
                reasons.append("tanggal lahir tidak boleh di masa depan")
        except ValueError as e:
            reasons.append(str(e))

    entry = (row.get("entry_year") or "").strip()
    if entry and not re.fullmatch(r"\d{4}", entry):
        reasons.append("tahun masuk harus 4 digit (mis. 2024)")

    gphone = (row.get("guardian_phone") or "").strip()
    if gphone:
        digits = re.sub(r"\D", "", gphone)
        if len(digits) < 7:
            reasons.append("no HP wali tidak valid")

    return reasons


def zip_first_spreadsheet_csv(data: bytes) -> str:
    """ZIP hasil export (berisi siswa.csv / .xlsx) → teks CSV untuk dry-run yang sama."""
    import zipfile

    with zipfile.ZipFile(io.BytesIO(data)) as zf:
        names = [n for n in zf.namelist() if n.lower().endswith((".csv", ".xlsx"))]
        if not names:
            raise ValueError("zip tidak berisi file .csv/.xlsx")
        name = sorted(names)[0]
        raw = zf.read(name)
    if name.lower().endswith(".xlsx"):
        return xlsx_to_csv_text(raw)
    return raw.decode("utf-8-sig")


def xlsx_to_csv_text(data: bytes) -> str:
    """Workbook .xlsx (sheet pertama) → teks CSV `;` agar jalur dry-run sama persis."""
    import openpyxl

    wb = openpyxl.load_workbook(io.BytesIO(data), read_only=True, data_only=True)
    try:
        ws = wb.worksheets[0]
        out = io.StringIO()
        writer = csv.writer(out, delimiter=";")
        for row in ws.iter_rows(values_only=True):
            writer.writerow(["" if c is None else str(c) for c in row])
        return out.getvalue()
    finally:
        wb.close()


def dry_run(
    text: str,
    delimiter: str | None = None,
    existing_nis: set[str] | None = None,
    today: date | None = None,
) -> DryRunReport:
    """Dry-run import siswa: parse + mapping + validasi, tanpa menyentuh DB."""
    rows = split_rows(text, delimiter=delimiter)
    if not rows:
        return DryRunReport(total=0, valid=0, missing_columns=list(REQUIRED_FIELDS))

    headers = rows[0]
    mapping, unmapped = map_columns(headers)
    present = set(mapping.values())
    missing = [f for f in REQUIRED_FIELDS if f not in present]

    seen: set[str] = set()
    errors: list[RowError] = []
    valid_rows: list[dict[str, str]] = []

    for lineno, cells in enumerate(rows[1:], start=2):
        record = {canon: (cells[i].strip() if i < len(cells) else "") for i, canon in mapping.items()}
        reasons = validate_row(record, seen, existing_nis=existing_nis, today=today)
        nis_key = (record.get("nis") or "").strip().upper()
        if nis_key:
            seen.add(nis_key)
        if reasons:
            errors.append(RowError(row=lineno, reasons=reasons))
        else:
            valid_rows.append(record)

    return DryRunReport(
        total=len(rows) - 1,
        valid=len(valid_rows),
        errors=errors,
        missing_columns=missing,
        unmapped=unmapped,
        valid_rows=valid_rows,
    )
