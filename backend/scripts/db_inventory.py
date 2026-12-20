"""Inventaris database untuk cleanup plan 33 §8.6 (read-only).

Usage:
  python scripts/db_inventory.py [nama_database]

Menggunakan migration URL tenant (owner) dan hanya membaca pg_catalog.
Output: ringkasan tabel/kolom/index, duplikat & redundansi kandidat,
FK tanpa index pembuka, index invalid, dan kolom generik yang perlu diaudit.
"""
from __future__ import annotations

import sys
from collections import defaultdict

from sqlalchemy import create_engine, text

from app.core.config import settings


def _engine_for(db_name: str):
    base = settings().migration_url_tenant
    url = base.rsplit("/", 1)[0] + f"/{db_name}"
    return create_engine(url)


def main() -> int:
    db_name = sys.argv[1] if len(sys.argv) > 1 else "edulink_tenant"
    engine = _engine_for(db_name)
    with engine.connect() as conn:
        tables = conn.execute(text(
            "SELECT count(*) FROM pg_tables WHERE schemaname='public'"
        )).scalar()
        columns_count = conn.execute(text(
            "SELECT count(*) FROM information_schema.columns WHERE table_schema='public'"
        )).scalar()
        indexes = conn.execute(text(
            """
            SELECT tablename, indexname, indexdef
            FROM pg_indexes
            WHERE schemaname='public'
            ORDER BY tablename, indexname
            """
        )).mappings().all()
        invalid = conn.execute(text(
            """
            SELECT indexrelid::regclass::text AS index_name
            FROM pg_index
            WHERE NOT indisvalid
            """
        )).scalars().all()
        generic = conn.execute(text(
            """
            SELECT table_name, column_name, data_type
            FROM information_schema.columns
            WHERE table_schema='public'
              AND column_name IN ('key','value','group','extra','data','settings','metadata','scope','value_type','state','flag','notes','note')
            ORDER BY table_name, column_name
            """
        )).mappings().all()
        fk_rows = conn.execute(text(
            """
            SELECT con.conname, rel.relname AS table_name,
                   att.attname AS column_name, k.ord
            FROM pg_constraint con
            JOIN pg_class rel ON rel.oid = con.conrelid
            JOIN LATERAL unnest(con.conkey) WITH ORDINALITY AS k(attnum, ord) ON true
            JOIN pg_attribute att ON att.attrelid = con.conrelid AND att.attnum = k.attnum
            WHERE con.contype='f' AND rel.relnamespace='public'::regnamespace
            ORDER BY rel.relname, con.conname, k.ord
            """
        )).mappings().all()
        index_cols = conn.execute(text(
            """
            SELECT idx.relname AS index_name, tab.relname AS table_name,
                   a.attname AS column_name, ix.indisunique, ix.indnatts, array_position(ix.indkey, a.attnum) AS pos
            FROM pg_index ix
            JOIN pg_class idx ON idx.oid = ix.indexrelid
            JOIN pg_class tab ON tab.oid = ix.indrelid
            JOIN pg_attribute a ON a.attrelid = tab.oid
             AND a.attnum = ANY(ix.indkey::int2[])
            WHERE tab.relnamespace='public'::regnamespace
            ORDER BY tab.relname, idx.relname, pos
            """
        )).mappings().all()

    print(f"database={db_name}")
    print(f"tables={tables} columns={columns_count} indexes={len(indexes)} invalid_indexes={len(invalid)}")
    if invalid:
        print("INVALID:", ", ".join(invalid))

    # Exact duplicates after removing index name (unique-ness retained in def).
    by_def: dict[tuple[str, str], list[str]] = defaultdict(list)
    for r in indexes:
        import re

        normalized = re.sub(r"^CREATE (UNIQUE )?INDEX [^ ]+ ", r"CREATE \1INDEX ", r["indexdef"])
        by_def[(r["tablename"], normalized)].append(r["indexname"])
    duplicates = {k: v for k, v in by_def.items() if len(v) > 1}
    print(f"exact_duplicate_groups={len(duplicates)}")
    for (table, definition), names in sorted(duplicates.items()):
        print(f"  DUPLICATE {table}: {', '.join(names)} :: {definition}")

    cols_by_index: dict[str, list[str]] = defaultdict(list)
    unique_by_index: dict[str, bool] = {}
    table_by_index: dict[str, str] = {}
    for r in index_cols:
        cols_by_index[r["index_name"]].append(r["column_name"])
        unique_by_index[r["index_name"]] = bool(r["indisunique"])
        table_by_index[r["index_name"]] = r["table_name"]

    redundant: list[str] = []
    names = sorted(cols_by_index)
    for a in names:
        for b in names:
            if a == b or table_by_index[a] != table_by_index[b]:
                continue
            ca, cb = cols_by_index[a], cols_by_index[b]
            if len(ca) < len(cb) and cb[: len(ca)] == ca and unique_by_index.get(b):
                redundant.append(
                    f"{table_by_index[a]}.{a}({','.join(ca)}) prefix-of {b}({','.join(cb)})"
                )
    print(f"prefix_redundant_candidates={len(redundant)}")
    for item in redundant[:50]:
        print(f"  REDUNDANT? {item}")

    first_cols_by_table: dict[str, set[str]] = defaultdict(set)
    for idx, cols in cols_by_index.items():
        if cols:
            first_cols_by_table[table_by_index[idx]].add(cols[0])
    fk_missing = []
    seen_fk: set[tuple[str, str]] = set()
    for r in fk_rows:
        key = (r["table_name"], r["column_name"])
        # hanya kolom pertama FK komposit yang wajib menjadi pembuka index
        if int(r["ord"]) != 1:
            continue
        if key in seen_fk:
            continue
        seen_fk.add(key)
        if r["column_name"] not in first_cols_by_table.get(r["table_name"], set()):
            fk_missing.append(f"{r['table_name']}.{r['column_name']} ({r['conname']})")
    print(f"fk_without_leading_index={len(fk_missing)}")
    for item in fk_missing[:80]:
        print(f"  FK-NO-LEADING-INDEX {item}")

    print(f"generic_columns={len(generic)}")
    for r in generic:
        print(f"  GENERIC {r['table_name']}.{r['column_name']} ({r['data_type']})")
    engine.dispose()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
