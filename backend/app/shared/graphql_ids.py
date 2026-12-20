"""Konversi nilai DB (str/UUID) → strawberry.ID untuk konstruksi tipe GraphQL.

`strawberry.ID` adalah `NewType("ID", str)` — mypy menolak `str` polos.
Helper ini satu-satunya jembatan yang diizinkan di layer API feature.
"""
from __future__ import annotations

import strawberry


def gid(value: object) -> strawberry.ID:
    """Nilai wajib → ID (str(value), termasuk UUID)."""
    return strawberry.ID(str(value))


def gid_opt(value: object) -> strawberry.ID | None:
    """Nilai opsional → ID | None (None tetap None)."""
    if value is None:
        return None
    return strawberry.ID(str(value))
