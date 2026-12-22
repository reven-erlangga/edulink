"""Unit test import dry-run engine — Fase 2 D2 (plans/06 US-12, plans/20 B4/I5).

Pure, tanpa DB. Verifikasi: parse CSV ID, mapping kolom, validasi baris,
duplikat, dan report dry-run.

Jalankan: `python -m pytest tests/test_import_engine.py -q`
"""
from __future__ import annotations

from datetime import date

from app.domains.tenant.services import import_engine as eng

# --- strip_bom / detect_delimiter / split_rows ----------------------------


def test_strip_bom():
    assert eng.strip_bom("\ufeffNIS;Nama") == "NIS;Nama"


def test_detect_delimiter_semicolon_default():
    assert eng.detect_delimiter("NIS;Nama\n1;Budi") == ";"


def test_detect_delimiter_comma_when_dominant():
    assert eng.detect_delimiter("NIS,Nama\n1,Budi") == ","


def test_split_rows_skips_blank_lines():
    rows = eng.split_rows("NIS;Nama\n\n1;Budi\n\n")
    assert rows == [["NIS", "Nama"], ["1", "Budi"]]


def test_split_rows_quoted_delimiter_inside():
    rows = eng.split_rows('NIS;Nama\n1;"Budi; Santoso"')
    assert rows[1] == ["1", "Budi; Santoso"]


def test_split_rows_empty_text():
    assert eng.split_rows("   \n  ") == []


# --- map_columns ----------------------------------------------------------


def test_map_columns_aliases():
    mapping, unmapped = eng.map_columns(
        ["NIS", "Nama Lengkap", "Jenis Kelamin", "Tanggal Lahir", "Kelas", "HP Ortu"]
    )
    assert mapping == {0: "nis", 1: "full_name", 2: "gender", 3: "birth_date", 4: "class_name", 5: "guardian_phone"}
    assert unmapped == []


def test_map_columns_case_and_dots():
    mapping, unmapped = eng.map_columns(["No. Induk", "TGL Lahir", "NAMA"])
    assert mapping == {0: "nis", 1: "birth_date", 2: "full_name"}
    assert unmapped == []


def test_map_columns_unknown_reported():
    mapping, unmapped = eng.map_columns(["NIS", "Nama", "Hobi"])
    assert mapping == {0: "nis", 1: "full_name"}
    assert unmapped == ["Hobi"]


def test_map_columns_duplicate_keeps_first():
    mapping, _ = eng.map_columns(["NIS", "No Induk"])
    assert mapping == {0: "nis"}


# --- parse_birth_date / normalize_gender ----------------------------------


def test_parse_birth_date_valid():
    assert eng.parse_birth_date("17/08/2015") == date(2015, 8, 17)


def test_parse_birth_date_wrong_format():
    for bad in ["2015-08-17", "17-08-2015", "17/08/15", "tujuh belas", ""]:
        try:
            eng.parse_birth_date(bad)
        except ValueError:
            continue
        raise AssertionError(f"harus ditolak: {bad!r}")


def test_parse_birth_date_impossible():
    try:
        eng.parse_birth_date("31/02/2020")
    except ValueError:
        return
    raise AssertionError("31/02/2020 harus ditolak")


def test_normalize_gender_variants():
    assert eng.normalize_gender("L") == "L"
    assert eng.normalize_gender("laki-laki") == "L"
    assert eng.normalize_gender(" Perempuan ") == "P"
    assert eng.normalize_gender("p") == "P"


def test_normalize_gender_invalid():
    try:
        eng.normalize_gender("X")
    except ValueError:
        return
    raise AssertionError("gender X harus ditolak")


# --- validate_row ---------------------------------------------------------


def test_validate_row_valid_minimal():
    assert eng.validate_row({"nis": "1001", "full_name": "Budi"}, set()) == []


def test_validate_row_required():
    reasons = eng.validate_row({"nis": "", "full_name": ""}, set())
    assert "NIS wajib diisi" in reasons
    assert "nama lengkap wajib diisi" in reasons


def test_validate_row_duplicate_in_file():
    reasons = eng.validate_row({"nis": "1001", "full_name": "B"}, {"1001"})
    assert any("duplikat" in r for r in reasons)


def test_validate_row_duplicate_case_insensitive():
    reasons = eng.validate_row({"nis": "s1001", "full_name": "B"}, {"S1001"})
    assert any("duplikat" in r for r in reasons)


def test_validate_row_existing_in_db():
    reasons = eng.validate_row(
        {"nis": "1001", "full_name": "B"}, set(), existing_nis={"1001"}
    )
    assert any("sudah terdaftar" in r for r in reasons)


def test_validate_row_bad_gender_date_year_phone():
    reasons = eng.validate_row(
        {
            "nis": "1002",
            "full_name": "Ani",
            "gender": "X",
            "birth_date": "40/13/2020",
            "entry_year": "24",
            "guardian_phone": "123",
        },
        set(),
        today=date(2024, 1, 1),
    )
    assert any("L atau P" in r for r in reasons)
    assert any("tanggal lahir" in r for r in reasons)
    assert any("tahun masuk" in r for r in reasons)
    assert any("HP wali" in r for r in reasons)


def test_validate_row_future_birth():
    reasons = eng.validate_row(
        {"nis": "1", "full_name": "B", "birth_date": "02/01/2024"},
        set(),
        today=date(2024, 1, 1),
    )
    assert any("masa depan" in r for r in reasons)


# --- dry_run --------------------------------------------------------------


GOOD_CSV = (
    "NIS;Nama Lengkap;Jenis Kelamin;Tanggal Lahir;Kelas\n"
    "1001;Budi Santoso;L;17/08/2015;VII-A\n"
    "1002;Ani Wijaya;P;02/01/2016;VII-A\n"
)


def test_dry_run_all_valid():
    rep = eng.dry_run(GOOD_CSV, today=date(2024, 1, 1))
    assert rep.total == 2 and rep.valid == 2 and rep.errors == []
    assert rep.missing_columns == []
    assert rep.valid_rows[0]["nis"] == "1001"


def test_dry_run_mixed_errors_with_line_numbers():
    rep = eng.dry_run(
        "NIS;Nama\n"
        "1001;Budi\n"
        ";Tanpa NIS\n"
        "1001;Duplikat\n",
        today=date(2024, 1, 1),
    )
    assert rep.total == 3 and rep.valid == 1
    assert [e.row for e in rep.errors] == [3, 4]
    assert any("NIS wajib" in r for e in rep.errors for r in e.reasons)


def test_dry_run_missing_required_column():
    rep = eng.dry_run("Nama;Kelas\nBudi;VII-A\n")
    assert rep.missing_columns == ["nis"]
    assert rep.valid == 0
    assert rep.errors and rep.errors[0].row == 2


def test_dry_run_empty_file():
    rep = eng.dry_run("  \n ")
    assert rep.total == 0 and rep.missing_columns == ["nis", "full_name"]


def test_dry_run_bom_and_comma():
    rep = eng.dry_run("\ufeffNIS,Nama\n1001,Budi\n", today=date(2024, 1, 1))
    assert rep.total == 1 and rep.valid == 1


def test_dry_run_existing_nis_from_db():
    rep = eng.dry_run(GOOD_CSV, existing_nis={"1001"}, today=date(2024, 1, 1))
    assert rep.valid == 1
    assert len(rep.errors) == 1 and rep.errors[0].row == 2


def test_validate_row_gender_variants():
    seen: set[str] = set()
    for g, ok in [("L", True), ("laki-laki", True), ("Male", False), ("P", True), ("perempuan", True), ("X", False)]:
        reasons = eng.validate_row({"nis": f"G{g}", "full_name": "Anak", "gender": g}, seen)
        assert (not reasons) == ok, (g, reasons)
        seen.add(f"G{g}".upper())


def test_validate_row_bad_birth_date_and_future():
    reasons = eng.validate_row({"nis": "B1", "full_name": "Anak", "birth_date": "32/13/2013"}, set())
    assert reasons
    reasons2 = eng.validate_row({"nis": "B2", "full_name": "Anak", "birth_date": "01/01/2999"}, set(), today=date(2024, 1, 1))
    assert reasons2


def test_validate_row_missing_required():
    reasons = eng.validate_row({"nis": "", "full_name": ""}, set())
    assert len(reasons) >= 2


def test_normalize_gender_aliases():
    assert eng.normalize_gender("laki-laki") == "L"
    assert eng.normalize_gender("Perempuan") == "P"


def test_split_rows_delimiter_detection():
    rows = eng.split_rows("NIS;Nama\n1;Budi\n")
    assert rows[0] == ["NIS", "Nama"]
    rows2 = eng.split_rows("NIS,Nama\n1,Budi\n")
    assert rows2[0] == ["NIS", "Nama"]
