"""Unit test logika murni periode pembelajaran + seed kurikulum (tanpa DB)."""
from datetime import date

import pytest

from app.features.academics.period_service import (
    CURRICULUM_SEED,
    semester_bounds,
    shifted_periods,
    validate_period,
    year_name,
)


def test_juli2025_juni2026_auto_tahun_berikutnya():
    periods = shifted_periods(date(2025, 7, 1), date(2026, 6, 30), 3)
    assert periods == [
        ("2025/2026", date(2025, 7, 1), date(2026, 6, 30)),
        ("2026/2027", date(2026, 7, 1), date(2027, 6, 30)),
        ("2027/2028", date(2027, 7, 1), date(2028, 6, 30)),
    ]


def test_semester_ganjil_genap_membagi_rentang():
    g, e = semester_bounds(date(2025, 7, 1), date(2026, 6, 30))
    assert g[0] == "Ganjil" and g[1] == date(2025, 7, 1)
    assert e[0] == "Genap" and e[2] == date(2026, 6, 30)
    assert (e[1] - g[2]).days == 1  # tidak ada hari bolong / tumpang-tindih


@pytest.mark.parametrize("s,e", [
    (date(2026, 6, 30), date(2025, 7, 1)),   # end sebelum start
    (date(2025, 7, 1), date(2025, 7, 20)),   # terlalu pendek
    (date(2025, 1, 1), date(2027, 1, 1)),    # terlalu panjang
])
def test_periode_abnormal_ditolak(s, e):
    with pytest.raises(ValueError):
        validate_period(s, e)


def test_auto_years_di_luar_batas_ditolak():
    with pytest.raises(ValueError):
        shifted_periods(date(2025, 7, 1), date(2026, 6, 30), 0)
    with pytest.raises(ValueError):
        shifted_periods(date(2025, 7, 1), date(2026, 6, 30), 11)


def test_nama_tahun_turunan_tanggal():
    assert year_name(date(2025, 7, 1), date(2026, 6, 30)) == "2025/2026"


def test_seed_k13_merdeka_per_jenjang():
    codes = {r["code"] for r in CURRICULUM_SEED}
    assert codes == {f"{k}-{j}" for k in ("K13", "MERDEKA") for j in ("SD", "SMP", "SMA", "SMK")}
    assert len(CURRICULUM_SEED) == 8
