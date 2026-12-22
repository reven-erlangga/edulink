"""Teks DPA kanonik + hash dokumen (Fase 1A #11).

Hash inilah yang terikat pada bukti penerimaan (`dpa_acceptances`): bila
teks DPA berubah, versi wajib naik agar penerimaan lama tidak otomatis
berlaku untuk teks baru. Teks ringkas di sini harus selaras dengan
`docs/legal/dpa-template.md`.
"""
from __future__ import annotations

import hashlib

DPA_VERSION = "1.0"

DPA_TEXT = """Data Processing Agreement (DPA) EduLink v1.0
1. EduLink memproses data pribadi siswa, orang tua/wali, dan pendidik
   sebagai processor atas instruksi yayasan/sekolah (controller) sesuai
   UU No. 27 Tahun 2022 tentang Pelindungan Data Pribadi.
2. Data yang diproses: identitas siswa/wali/guru, data akademik, presensi
   (termasuk suara bila fitur presensi suara diaktifkan sekolah dengan
   consent yang tercatat), dan data keuangan SPP.
3. EduLink menjaga isolasi tenant (RLS per organisasi), masking PII pada
   log, retensi & purge terjadwal, dan hanya memakai sub-processor
   sebagaimana tercantum dalam daftar sub-processor yang dipublikasikan.
4. Insiden keamanan yang memengaruhi sekolah akan diberitahukan
   selambat-lambatnya 3x24 jam sejak diketahui.
5. Di akhir layanan, seluruh data tenant diekspor ke sekolah lalu dihapus
   dari sistem aktif sesuai jadwal retensi.
Penerimaan elektronik oleh pejabat berwenang yayasan dianggap setara
tanda tangan untuk perjanjian ini sampai ditandatangani versi cetak.
"""


def dpa_document_hash() -> str:
    return hashlib.sha256(DPA_TEXT.encode()).hexdigest()


def get_active_dpa() -> tuple[str, str, str]:
    """Versi DPA aktif dari DB platform (dikelola portal); fallback konstanta v1.0.

    Mengembalikan (version, body, sha256(body)).
    """
    try:
        from sqlalchemy import create_engine
        from sqlalchemy import text as sa_text

        from app.core.config import settings

        engine = create_engine(settings().migration_url_platform)
        try:
            with engine.connect() as conn:
                row = conn.execute(
                    sa_text(
                        "SELECT version, body FROM dpa_versions WHERE status = 'active' "
                        "AND (effective_at IS NULL OR effective_at <= now()) "
                        "ORDER BY effective_at DESC NULLS LAST, created_at DESC LIMIT 1"
                    )
                ).mappings().first()
        finally:
            engine.dispose()
        if row is not None:
            body = str(row["body"])
            return str(row["version"]), body, hashlib.sha256(body.encode()).hexdigest()
    except Exception:  # noqa: BLE001 — DB platform tak terjangkau: pakai konstanta bawaan
        pass
    return DPA_VERSION, DPA_TEXT, dpa_document_hash()
