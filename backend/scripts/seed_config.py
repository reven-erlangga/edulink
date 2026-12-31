"""Seed config_registry + plans (idempotent).

Jalankan: make seed-config   (setelah make migrate)
Registry keys mengikuti plans/17 §17.3 (core, ditambah bila fitur dibangun),
RBAC delegasi dari plans/21 §21.3. Angka bisnis HIDUP DI DB — bukan di kode.
"""
from __future__ import annotations

import asyncio
import uuid

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import create_async_engine

from app.core.config import settings
from app.services.config_repo import seed_registry

REGISTRY_KEYS: list[dict] = [
    # --- org governance (plans/08 §8.4 configurable) ---
    {"key": "org.teacher_multi_school", "value_type": "bool", "default": True,
     "label": "Guru boleh ajar di >1 sekolah", "group": "Organisasi"},
    {"key": "org.parent_multi_school", "value_type": "bool", "default": True,
     "label": "Orang tua boleh dengan 2 anak beda sekolah", "group": "Organisasi"},
    {"key": "org.admin_multi_school", "value_type": "bool", "default": False,
     "label": "Admin sekolah selalu 1 sekolah", "group": "Organisasi"},
    {"key": "org.teacher_single_subject_across_levels", "value_type": "bool", "default": True,
     "label": "1 guru 1 mapel yang sama di 2 jenjang", "group": "Organisasi"},
    {"key": "org.cross_school_consolidated_reports", "value_type": "bool", "default": True,
     "label": "Laporan gabungan lintas sekolah (owner/admin)", "group": "Organisasi"},
    {"key": "org.branding_scope", "value_type": "enum", "default": "organization",
     "allowed_values": ["organization", "school"], "label": "Branding milik yayasan/sekolah",
     "group": "Organisasi"},
    {"key": "org.student_transfer_allowed", "value_type": "bool", "default": True,
     "label": "Transfer siswa antar sekolah dalam yayasan", "group": "Organisasi"},

    # --- akademik (plans/07 §7.2) ---
    {"key": "assessment.default_passing_grade", "value_type": "float", "default": 70.0,
     "label": "Default passing grade (KKM, overridable per class/subject)", "group": "Academic"},
    {"key": "assessment.autosave_grades", "value_type": "bool", "default": True,
     "label": "Autosave grades on input", "group": "Academic",
     "description": "Decision from `09` §9.11 D3"},
    {"key": "assessment.weight_daily", "value_type": "float", "default": 0.4,
     "label": "Report weight: daily assessments", "group": "Academic"},
    {"key": "assessment.weight_midterm", "value_type": "float", "default": 0.3,
     "label": "Report weight: midterm", "group": "Academic"},
    {"key": "assessment.weight_final", "value_type": "float", "default": 0.3,
     "label": "Report weight: final", "group": "Academic"},
    {"key": "assessment.completeness_min", "value_type": "float", "default": 0.5,
     "label": "Min grade completeness to publish report (0-1)", "group": "Academic",
     "description": "US-23 AC2: below this, final grade is null and the report is blocked"},
    {"key": "assessment.max_remedial_per_subject", "value_type": "int", "default": 2,
     "label": "Max remedials per subject (above needs admin)", "group": "Academic",
     "description": "US-24: max 1 per assessment, max N per subject"},
    {"key": "attendance.allow_empty_submit", "value_type": "bool", "default": True,
     "label": "Allow submitting attendance with no changes", "group": "Attendance",
     "description": "Decision from `09` §9.11 D2"},
    {"key": "attendance.edit_window_hours", "value_type": "int", "default": 24,
     "label": "Attendance edit window after submit (hours)", "group": "Attendance",
     "description": "US-20: re-submit allowed within window, locked after (admin override)"},

    # --- keuangan (plans/07 §7.5) ---
    {"key": "billing.allow_prorate", "value_type": "bool", "default": True,
     "label": "Prorate bills for mid-month enrollment", "group": "Finance"},
    {"key": "billing.allow_overpayment_credit", "value_type": "bool", "default": True,
     "label": "Overpayment becomes credit (07 §7.5.4)", "group": "Finance"},
    {"key": "billing.allow_backdated_bills", "value_type": "bool", "default": True,
     "label": "Allow generating bills for past periods (with confirmation)", "group": "Finance",
     "description": "Decision from `09` §9.11 D8"},

    # --- RBAC delegasi `it` (plans/21 §21.3) — pindahkan dari konstanta iline default ---
    {"key": "school.it_assignable_roles", "value_type": "enum", "default": "teacher,staff,librarian,finance",
     "label": "Role yang boleh ditugaskan `it` (dipisah koma)", "group": "Keamanan",
     "description": "dibaca engine rbac.py dari config (bukan konstanta)"},
    {"key": "school.it_can_manage_admins", "value_type": "bool", "default": False,
     "label": "`it` boleh menugaskan `admin`?", "group": "Keamanan"},
    {"key": "school.rbac_audit_retention_days", "value_type": "int", "default": 90,
     "label": "Retensi log perubahan akses (hari)", "group": "Keamanan"},

    # --- platform-level read-only (tenant lihat saja) ---
    {"key": "platform.trial_days", "value_type": "int", "default": 14,
     "label": "Hari trial default", "group": "Platform"},
    {"key": "platform.max_upload_mb", "value_type": "int", "default": 25,
     "label": "Ukuran max upload per file (MB)", "group": "Platform",
     "description": "dari `14` NFR; yapı sebelum provider berjalan mengetahui jumlah upload tersisa"},

    # --- storage & video pembelajaran (MinIO + HLS tersegmentasi) ---
    {"key": "storage.material_max_upload_mb", "value_type": "int", "default": 25,
     "scope": ["organization", "school"], "label": "Ukuran maksimal lampiran materi (MB)",
     "group": "Storage"},
    {"key": "storage.video_max_upload_mb", "value_type": "int", "default": 512,
     "scope": ["organization", "school"], "label": "Ukuran maksimal upload video pembelajaran (MB)",
     "group": "Storage"},
    {"key": "video.hls_segment_seconds", "value_type": "int", "default": 6,
     "scope": ["organization", "school"], "label": "Durasi tiap part/segmen HLS (detik)",
     "description": "Video dipecah menjadi part pendek agar awal/seek cepat (seperti YouTube)",
     "group": "Video"},
    {"key": "video.rendition_heights", "value_type": "string", "default": "360,720,1080",
     "scope": ["organization", "school"], "label": "Resolusi HLS yang tersedia (p, dipisah koma)",
     "group": "Video"},

    # --- auth & keamanan akun (US-01..07, plans/10 §10.8) ---
    {"key": "auth.max_failed_attempts", "value_type": "int", "default": 5,
     "label": "Batas gagal login sebelum dikunci", "group": "Keamanan"},
    {"key": "auth.lock_minutes", "value_type": "int", "default": 15,
     "label": "Lama kunci akun (menit)", "group": "Keamanan"},
    {"key": "auth.ip_max_attempts", "value_type": "int", "default": 5,
     "label": "Batas gagal per IP+identifier", "group": "Keamanan"},
    {"key": "auth.ip_window_minutes", "value_type": "int", "default": 15,
     "label": "Jendela rate-limit IP (menit)", "group": "Keamanan"},
    {"key": "auth.password_min_length", "value_type": "int", "default": 8,
     "label": "Panjang minimal password", "group": "Keamanan"},
    {"key": "auth.reset_ttl_hours", "value_type": "int", "default": 24,
     "label": "Masa berlaku link reset password (jam)", "group": "Keamanan"},
    {"key": "auth.invitation_ttl_days", "value_type": "int", "default": 7,
     "label": "Masa berlaku undangan (hari)", "group": "Keamanan"},
    {"key": "auth.activation_ttl_days", "value_type": "int", "default": 7,
     "label": "Masa berlaku kode aktivasi siswa/ortu (hari)", "group": "Keamanan"},
    {"key": "security.revoke_other_sessions_on_reset", "value_type": "bool", "default": False,
     "label": "Reset password mencabut sesi lain langsung?", "group": "Keamanan",
     "description": "US-07: default false — sesi lain dicabut saat refresh berikutnya"},
    {"key": "integrations.default_channel", "value_type": "enum", "default": "wa",
     "allowed_values": ["wa", "sms", "print"], "label": "Kanal undangan wali default",
     "group": "Integrasi", "description": "US-05 AC4: WA → SMS → print"},

    # --- presensi otomatis (plans/31 §5.3) ---
    {"key": "attendance.auto_open_from_schedule", "value_type": "bool", "default": True,
     "scope": ["organization", "school"], "label": "Auto-fokus kelas dari jadwal",
     "description": "Saat guru membuka presensi, pilih kelas sesuai slot jadwal yang sedang berlangsung",
     "group": "Attendance"},
    {"key": "attendance.default_status", "value_type": "enum", "default": "hadir",
     "allowed_values": ["hadir", "terlambat", "sakit", "izin", "alpa"],
     "scope": ["organization", "school"], "label": "Status default grid presensi",
     "group": "Attendance"},
    {"key": "attendance.checkin_enabled", "value_type": "bool", "default": False,
     "scope": ["plan", "organization", "school"], "label": "Aktifkan check-in siswa (QR/push)",
     "group": "Attendance"},
    {"key": "attendance.qr_rotation_seconds", "value_type": "int", "default": 20,
     "min_value": 10, "max_value": 60, "scope": ["organization", "school"],
     "label": "Interval rotasi token QR (detik)", "group": "Attendance"},
    {"key": "attendance.qr_ttl_grace_buckets", "value_type": "int", "default": 1,
     "min_value": 0, "max_value": 2, "scope": ["organization", "school"],
     "label": "Toleransi bucket token QR", "group": "Attendance"},
    {"key": "attendance.checkin_window_minutes", "value_type": "int", "default": 30,
     "min_value": 1, "max_value": 240, "scope": ["organization", "school"],
     "label": "Jendela check-in setelah dibuka (menit)", "group": "Attendance"},
    {"key": "attendance.checkin_before_minutes", "value_type": "int", "default": 10,
     "min_value": 0, "max_value": 120, "scope": ["organization", "school"],
     "label": "Check-in lebih awal sebelum sesi (menit)", "group": "Attendance"},
    {"key": "attendance.late_after_minutes", "value_type": "int", "default": 10,
     "min_value": 0, "max_value": 180, "scope": ["organization", "school"],
     "label": "Batas terlambat setelah sesi dibuka (menit)", "group": "Attendance"},
    {"key": "attendance.geofence_enabled", "value_type": "bool", "default": True,
     "scope": ["organization", "school"], "label": "Aktifkan verifikasi geofence",
     "group": "Attendance"},
    {"key": "attendance.geofence_radius_m", "value_type": "int", "default": 100,
     "min_value": 10, "max_value": 5000, "scope": ["organization", "school"],
     "label": "Radius geofence default (meter)", "group": "Attendance"},
    {"key": "attendance.geofence_required_for_checkin", "value_type": "bool", "default": True,
     "scope": ["organization", "school"], "label": "Lokasi wajib saat check-in",
     "group": "Attendance"},
    {"key": "attendance.geofence_max_accuracy_m", "value_type": "int", "default": 100,
     "min_value": 10, "max_value": 1000, "scope": ["organization", "school"],
     "label": "Akurasi GPS maksimal untuk check-in (meter)", "group": "Attendance"},
    {"key": "attendance.push_checkin_enabled", "value_type": "bool", "default": False,
     "scope": ["plan", "organization", "school"], "label": "Aktifkan push check-in siswa",
     "group": "Attendance"},
    {"key": "attendance.voice_enabled", "value_type": "bool", "default": False,
     "scope": ["plan", "organization", "school"], "label": "Aktifkan input presensi suara guru",
     "group": "Attendance"},
    {"key": "attendance.voice_max_audio_seconds", "value_type": "int", "default": 30,
     "min_value": 5, "max_value": 120, "scope": ["organization", "school"],
     "label": "Durasi maksimal rekaman suara (detik)", "group": "Attendance"},
    {"key": "attendance.voice_max_audio_mb", "value_type": "int", "default": 5,
     "min_value": 1, "max_value": 25, "scope": ["organization", "school"],
     "label": "Ukuran maksimal audio suara (MB)", "group": "Attendance"},
    {"key": "attendance.voice_match_min_score", "value_type": "float", "default": 0.72,
     "min_value": 0, "max_value": 1, "scope": ["organization", "school"],
     "label": "Ambang kemiripan nama voice", "group": "Attendance"},
    {"key": "attendance.voice_ambiguous_margin", "value_type": "float", "default": 0.08,
     "min_value": 0, "max_value": 1, "scope": ["organization", "school"],
     "label": "Margin ambiguitas nama voice", "group": "Attendance"},
    {"key": "attendance.voice_status_lexicon", "value_type": "jsonb", "default": {
        "sakit": ["sakit", "demam", "flu", "masuk angin"],
        "izin": ["izin", "permisi", "dispensasi"],
        "alpa": ["alpa", "tidak hadir", "tidak masuk", "bolos"],
        "terlambat": ["terlambat", "telat"],
        "hadir": ["hadir", "masuk", "datang"],
     }, "scope": ["organization", "school"], "label": "Leksikon status suara presensi",
     "group": "Attendance"},
    {"key": "attendance.voice_rate_per_minute", "value_type": "int", "default": 10,
     "min_value": 1, "max_value": 60, "scope": ["organization", "school"],
     "label": "Batas permintaan suara per menit per guru", "group": "Attendance"},
    {"key": "attendance.voice_require_consent", "value_type": "bool", "default": False,
     "scope": ["organization", "school"],
     "label": "Wajib persetujuan sekolah sebelum input suara", "group": "Attendance",
     "description": "Bila aktif, admin sekolah harus mencatat persetujuan kebijakan suara (attendance_voice_policy)"},
    # ── dashboard guru: pelajaran berikutnya (time-aware, dinamis) ──
    {"key": "dashboard.next_lesson_lookahead_days", "value_type": "int", "default": 7,
     "min_value": 1, "max_value": 30, "scope": ["organization", "school"],
     "label": "Jangkauan pencarian pelajaran berikutnya (hari)", "group": "Dashboard",
     "description": "Batas hari ke depan saat menghitung pelajaran berikutnya dari jadwal"},
    {"key": "dashboard.next_lesson_refresh_seconds", "value_type": "int", "default": 60,
     "min_value": 15, "max_value": 900, "scope": ["organization", "school"],
     "label": "Interval penyegaran kartu pelajaran berikutnya (detik)", "group": "Dashboard"},
    {"key": "dashboard.lesson_lead_minutes", "value_type": "int", "default": 5,
     "min_value": 0, "max_value": 120, "scope": ["organization", "school"],
     "label": "Menit sebelum pelajaran untuk status segera dimulai", "group": "Dashboard"},
    # ── CBT / Ujian daring + proctoring browser (plans/32) ──
    {"key": "exam.proctoring_enabled", "value_type": "bool", "default": True,
     "scope": ["plan", "organization", "school"],
     "label": "Aktifkan pengawasan browser saat ujian", "group": "CBT"},
    {"key": "exam.tab_switch_detection", "value_type": "bool", "default": True,
     "scope": ["organization", "school"],
     "label": "Deteksi pindah tab / minimize / jendela kehilangan fokus", "group": "CBT"},
    {"key": "exam.require_fullscreen", "value_type": "bool", "default": False,
     "scope": ["organization", "school"],
     "label": "Wajib layar penuh (fullscreen) selama ujian", "group": "CBT"},
    {"key": "exam.block_copy_paste", "value_type": "bool", "default": True,
     "scope": ["organization", "school"],
     "label": "Blokir & catat copy/paste saat ujian", "group": "CBT"},
    {"key": "exam.max_violations", "value_type": "int", "default": 3,
     "min_value": 0, "max_value": 20, "scope": ["organization", "school"],
     "label": "Batas pelanggaran sebelum ujian dikumpulkan otomatis (0 = catat saja)", "group": "CBT"},
    {"key": "exam.event_debounce_seconds", "value_type": "int", "default": 3,
     "min_value": 0, "max_value": 30, "scope": ["organization", "school"],
     "label": "Jendela penggabungan event proctoring (detik)", "group": "CBT"},
    {"key": "exam.proctor_arm_delay_ms", "value_type": "int", "default": 1200,
     "min_value": 0, "max_value": 10000, "scope": ["organization", "school"],
     "label": "Jeda aktivasi detektor setelah ujian dimulai (ms)", "group": "CBT"},
    {"key": "exam.heartbeat_seconds", "value_type": "int", "default": 15,
     "min_value": 5, "max_value": 60, "scope": ["organization", "school"],
     "label": "Interval sinkronisasi status ujian siswa (detik)", "group": "CBT"},
    {"key": "exam.submit_grace_seconds", "value_type": "int", "default": 20,
     "min_value": 0, "max_value": 300, "scope": ["organization", "school"],
     "label": "Toleransi keterlambatan kirim jawaban setelah waktu habis (detik)", "group": "CBT"},
    {"key": "exam.counted_events", "value_type": "jsonb", "default": [
        "tab_hidden", "window_blur", "fullscreen_exit", "copy", "cut", "paste"
     ], "scope": ["organization", "school"],
     "label": "Jenis event yang dihitung sebagai pelanggaran", "group": "CBT"},
]

PLANS: list[dict] = [
    {"code": "basic", "name": "Basic", "price_monthly": 1_500_000, "price_yearly": 7_500_000,
     "trial_days": 14, "max_schools": 1, "max_students": 300, "max_teacher_users": 50},
    {"code": "standard", "name": "Standard", "price_monthly": 3_500_000, "price_yearly": 17_500_000,
     "trial_days": 14, "max_schools": 2, "max_students": 800, "max_teacher_users": 120},
    {"code": "premium", "name": "Premium", "price_monthly": 7_500_000, "price_yearly": 37_500_000,
     "trial_days": 14, "max_schools": 3, "max_students": None, "max_teacher_users": None},
    {"code": "enterprise", "name": "Enterprise", "price_monthly": None, "price_yearly": None,
     "trial_days": 14, "max_schools": None, "max_students": None, "max_teacher_users": None,
     "retention_days_after_terminate": 90},
]


async def seed_tenant() -> int:
    engine = create_async_engine(settings().migration_url_tenant.replace("+psycopg", "+asyncpg"))
    try:
        async with engine.begin() as conn:
            inserted = await seed_registry(conn, REGISTRY_KEYS)
        return inserted
    finally:
        await engine.dispose()


async def seed_platform() -> int:
    engine = create_async_engine(settings().migration_url_platform.replace("+psycopg", "+asyncpg"))
    try:
        async with engine.begin() as conn:
            n = 0
            for p in PLANS:
                res = await conn.execute(
                    sa_text(
                        "INSERT INTO plans (id, code, name, description, price_monthly, "
                        "price_yearly, trial_days, max_schools, max_students, max_teacher_users) "
                        "VALUES (:id, :code, :name, :dsc, :pm, :py, :td, :ms, :mi, :mt) "
                        "ON CONFLICT (code) DO UPDATE SET "
                        "  name = EXCLUDED.name, price_monthly = EXCLUDED.price_monthly, "
                        "  price_yearly = EXCLUDED.price_yearly, trial_days = EXCLUDED.trial_days, "
                        "  max_schools = EXCLUDED.max_schools, max_students = EXCLUDED.max_students, "
                        "  max_teacher_users = EXCLUDED.max_teacher_users"
                    ),
                    {
                        "id": uuid.uuid4(), **{k: v for k, v in p.items()},
                        "dsc": f"Paket {p['name']} — {p['price_monthly'] or 'custom'}",
                        "pm": p["price_monthly"], "py": p["price_yearly"],
                        "td": p["trial_days"], "ms": p["max_schools"],
                        "mi": p["max_students"], "mt": p["max_teacher_users"],
                    },
                )
                n += res.rowcount or 0
        return n
    finally:
        await engine.dispose()


async def main() -> None:
    r_i = await seed_tenant()
    p_i = await seed_platform()
    print(f"seed-config ok — registry:{r_i} keys, plans:{p_i} rows")


if __name__ == "__main__":
    asyncio.run(main())
