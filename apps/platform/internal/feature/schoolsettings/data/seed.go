package data

import "encoding/json"

// RegistrySeed mirrors backend/scripts/seed_config.py REGISTRY_KEYS for the
// in-memory test/dev repository (PostgreSQL is seeded by migration 0003).
type RegistrySeed struct {
	Key           string
	ValueType     string
	DefaultValue  json.RawMessage
	Label         string
	Description   string
	Group         string
	SortOrder     int
	IsSensitive   bool
	Scopes        []string
	AllowedValues []string
	MinValue      *float64
	MaxValue      *float64
}

func SeedRegistry() []RegistrySeed {
	return []RegistrySeed{
		{
			Key: "org.teacher_multi_school", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Guru boleh ajar di >1 sekolah", Description: "", Group: "Organisasi", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "org.parent_multi_school", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Orang tua boleh dengan 2 anak beda sekolah", Description: "", Group: "Organisasi", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "org.admin_multi_school", ValueType: "bool", DefaultValue: json.RawMessage("false"),
			Label: "Admin sekolah selalu 1 sekolah", Description: "", Group: "Organisasi", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "org.teacher_single_subject_across_levels", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "1 guru 1 mapel yang sama di 2 jenjang", Description: "", Group: "Organisasi", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "org.cross_school_consolidated_reports", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Laporan gabungan lintas sekolah (owner/admin)", Description: "", Group: "Organisasi", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "org.branding_scope", ValueType: "enum", DefaultValue: json.RawMessage("\"organization\""),
			Label: "Branding milik yayasan/sekolah", Description: "", Group: "Organisasi", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: []string{"organization", "school"},
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "org.student_transfer_allowed", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Transfer siswa antar sekolah dalam yayasan", Description: "", Group: "Organisasi", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "assessment.default_passing_grade", ValueType: "float", DefaultValue: json.RawMessage("70.0"),
			Label: "Default passing grade (KKM, overridable per class/subject)", Description: "", Group: "Academic", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "assessment.autosave_grades", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Autosave grades on input", Description: "Decision from `09` §9.11 D3", Group: "Academic", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "assessment.weight_daily", ValueType: "float", DefaultValue: json.RawMessage("0.4"),
			Label: "Report weight: daily assessments", Description: "", Group: "Academic", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "assessment.weight_midterm", ValueType: "float", DefaultValue: json.RawMessage("0.3"),
			Label: "Report weight: midterm", Description: "", Group: "Academic", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "assessment.weight_final", ValueType: "float", DefaultValue: json.RawMessage("0.3"),
			Label: "Report weight: final", Description: "", Group: "Academic", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "assessment.completeness_min", ValueType: "float", DefaultValue: json.RawMessage("0.5"),
			Label: "Min grade completeness to publish report (0-1)", Description: "US-23 AC2: below this, final grade is null and the report is blocked", Group: "Academic", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "assessment.max_remedial_per_subject", ValueType: "int", DefaultValue: json.RawMessage("2"),
			Label: "Max remedials per subject (above needs admin)", Description: "US-24: max 1 per assessment, max N per subject", Group: "Academic", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "attendance.allow_empty_submit", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Allow submitting attendance with no changes", Description: "Decision from `09` §9.11 D2", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "attendance.edit_window_hours", ValueType: "int", DefaultValue: json.RawMessage("24"),
			Label: "Attendance edit window after submit (hours)", Description: "US-20: re-submit allowed within window, locked after (admin override)", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "billing.allow_prorate", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Prorate bills for mid-month enrollment", Description: "", Group: "Finance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "billing.allow_overpayment_credit", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Overpayment becomes credit (07 §7.5.4)", Description: "", Group: "Finance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "billing.allow_backdated_bills", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Allow generating bills for past periods (with confirmation)", Description: "Decision from `09` §9.11 D8", Group: "Finance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "school.it_assignable_roles", ValueType: "enum", DefaultValue: json.RawMessage("\"teacher,staff,librarian,finance\""),
			Label: "Role yang boleh ditugaskan `it` (dipisah koma)", Description: "dibaca engine rbac.py dari config (bukan konstanta)", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "school.it_can_manage_admins", ValueType: "bool", DefaultValue: json.RawMessage("false"),
			Label: "`it` boleh menugaskan `admin`?", Description: "", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "school.rbac_audit_retention_days", ValueType: "int", DefaultValue: json.RawMessage("90"),
			Label: "Retensi log perubahan akses (hari)", Description: "", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "platform.trial_days", ValueType: "int", DefaultValue: json.RawMessage("14"),
			Label: "Hari trial default", Description: "", Group: "Platform", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "platform.max_upload_mb", ValueType: "int", DefaultValue: json.RawMessage("25"),
			Label: "Ukuran max upload per file (MB)", Description: "dari `14` NFR; yapı sebelum provider berjalan mengetahui jumlah upload tersisa", Group: "Platform", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "storage.material_max_upload_mb", ValueType: "int", DefaultValue: json.RawMessage("25"),
			Label: "Ukuran maksimal lampiran materi (MB)", Description: "", Group: "Storage", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "storage.video_max_upload_mb", ValueType: "int", DefaultValue: json.RawMessage("512"),
			Label: "Ukuran maksimal upload video pembelajaran (MB)", Description: "", Group: "Storage", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "video.hls_segment_seconds", ValueType: "int", DefaultValue: json.RawMessage("6"),
			Label: "Durasi tiap part/segmen HLS (detik)", Description: "Video dipecah menjadi part pendek agar awal/seek cepat (seperti YouTube)", Group: "Video", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "video.rendition_heights", ValueType: "string", DefaultValue: json.RawMessage("\"360,720,1080\""),
			Label: "Resolusi HLS yang tersedia (p, dipisah koma)", Description: "", Group: "Video", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "auth.max_failed_attempts", ValueType: "int", DefaultValue: json.RawMessage("5"),
			Label: "Batas gagal login sebelum dikunci", Description: "Resolved by the auth service through the platform config engine", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(50),
		},
		{
			Key: "auth.lock_minutes", ValueType: "int", DefaultValue: json.RawMessage("15"),
			Label: "Lama kunci akun (menit)", Description: "Resolved by the auth service through the platform config engine", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(1440),
		},
		{
			Key: "auth.ip_max_attempts", ValueType: "int", DefaultValue: json.RawMessage("5"),
			Label: "Batas gagal per IP+identifier", Description: "Resolved by the auth service through the platform config engine", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(100),
		},
		{
			Key: "auth.ip_window_minutes", ValueType: "int", DefaultValue: json.RawMessage("15"),
			Label: "Jendela rate-limit IP (menit)", Description: "Resolved by the auth service through the platform config engine", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(1440),
		},
		{
			Key: "auth.password_min_length", ValueType: "int", DefaultValue: json.RawMessage("8"),
			Label: "Panjang minimal password", Description: "Must not exceed auth.password_max_length in the same context", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(8), MaxValue: ptr(128),
		},
		{
			Key: "auth.password_max_length", ValueType: "int", DefaultValue: json.RawMessage("128"),
			Label: "Panjang maksimal password", Description: "Must not be below auth.password_min_length in the same context", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(8), MaxValue: ptr(256),
		},
		{
			Key: "auth.password_require_uppercase", ValueType: "bool", DefaultValue: json.RawMessage("false"),
			Label: "Password wajib huruf besar", Description: "", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "auth.password_require_lowercase", ValueType: "bool", DefaultValue: json.RawMessage("false"),
			Label: "Password wajib huruf kecil", Description: "", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "auth.password_require_digit", ValueType: "bool", DefaultValue: json.RawMessage("false"),
			Label: "Password wajib angka", Description: "", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "auth.password_require_symbol", ValueType: "bool", DefaultValue: json.RawMessage("false"),
			Label: "Password wajib simbol", Description: "", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "auth.reset_ttl_hours", ValueType: "int", DefaultValue: json.RawMessage("24"),
			Label: "Masa berlaku link reset password (jam)", Description: "Platform default; auth local fallback remains 30m when platform is unavailable", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(720),
		},
		{
			Key: "auth.reset_cooldown_seconds", ValueType: "int", DefaultValue: json.RawMessage("60"),
			Label: "Jeda minimum antar permintaan reset password (detik)", Description: "", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(3600),
		},
		{
			Key: "auth.reset_ip_max_requests", ValueType: "int", DefaultValue: json.RawMessage("20"),
			Label: "Batas permintaan reset password per IP", Description: "", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(1000),
		},
		{
			Key: "auth.reset_account_max_requests", ValueType: "int", DefaultValue: json.RawMessage("5"),
			Label: "Batas permintaan reset password per akun", Description: "", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(100),
		},
		{
			Key: "auth.reset_rate_window_minutes", ValueType: "int", DefaultValue: json.RawMessage("15"),
			Label: "Jendela rate-limit reset password (menit)", Description: "", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(1440),
		},
		{
			Key: "auth.invitation_ttl_days", ValueType: "int", DefaultValue: json.RawMessage("7"),
			Label: "Masa berlaku undangan (hari)", Description: "", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(365),
		},
		{
			Key: "auth.activation_ttl_days", ValueType: "int", DefaultValue: json.RawMessage("7"),
			Label: "Masa berlaku kode aktivasi siswa/ortu (hari)", Description: "", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(365),
		},
		{
			Key: "auth.session_ttl_hours", ValueType: "int", DefaultValue: json.RawMessage("720"),
			Label: "Masa berlaku sesi login (jam)", Description: "", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(8760),
		},
		{
			Key: "auth.introspection_cache_seconds", ValueType: "int", DefaultValue: json.RawMessage("30"),
			Label: "TTL cache introspeksi token (detik)", Description: "", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(3600),
		},
		{
			Key: "security.revoke_other_sessions_on_reset", ValueType: "bool", DefaultValue: json.RawMessage("false"),
			Label: "Reset password mencabut sesi lain langsung?", Description: "US-07: default false — sesi lain dicabut saat refresh berikutnya", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "auth.mfa_enabled", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "MFA dua langkah aktif?", Description: "Resolved by the auth service through the platform config engine", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "auth.mfa_required_roles", ValueType: "string", DefaultValue: json.RawMessage("\"\""),
			Label: "Role wajib MFA (pisah koma)", Description: "Contoh: owner,admin — kosong berarti tidak ada role yang diwajibkan", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "auth.mfa_pending_ttl_minutes", ValueType: "int", DefaultValue: json.RawMessage("10"),
			Label: "Masa berlaku tantangan MFA login (menit)", Description: "Resolved by the auth service through the platform config engine", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(60),
		},
		{
			Key: "auth.mfa_totp_period_seconds", ValueType: "int", DefaultValue: json.RawMessage("30"),
			Label: "Periode kode TOTP (detik)", Description: "Standar aplikasi autentikator adalah 30 detik", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(15), MaxValue: ptr(120),
		},
		{
			Key: "auth.mfa_totp_digits", ValueType: "int", DefaultValue: json.RawMessage("6"),
			Label: "Jumlah digit kode TOTP", Description: "6-8 digit", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(6), MaxValue: ptr(8),
		},
		{
			Key: "auth.mfa_max_attempts", ValueType: "int", DefaultValue: json.RawMessage("5"),
			Label: "Maksimal percobaan kode MFA per tantangan", Description: "Tantangan hangus setelah batas tercapai; login harus diulang", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(20),
		},
		{
			Key: "auth.email_verification_ttl_minutes", ValueType: "int", DefaultValue: json.RawMessage("15"),
			Label: "Masa berlaku kode verifikasi email (menit)", Description: "Resolved by the auth service through the platform config engine", Group: "Keamanan", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(1440),
		},
		{
			Key: "integrations.default_channel", ValueType: "enum", DefaultValue: json.RawMessage("\"wa\""),
			Label: "Kanal undangan wali default", Description: "US-05 AC4: WA → SMS → print", Group: "Integrasi", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization"}, AllowedValues: []string{"wa", "sms", "print"},
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "attendance.auto_open_from_schedule", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Auto-fokus kelas dari jadwal", Description: "Saat guru membuka presensi, pilih kelas sesuai slot jadwal yang sedang berlangsung", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "attendance.default_status", ValueType: "enum", DefaultValue: json.RawMessage("\"hadir\""),
			Label: "Status default grid presensi", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: []string{"hadir", "terlambat", "sakit", "izin", "alpa"},
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "attendance.checkin_enabled", ValueType: "bool", DefaultValue: json.RawMessage("false"),
			Label: "Aktifkan check-in siswa (QR/push)", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"plan", "organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "attendance.qr_rotation_seconds", ValueType: "int", DefaultValue: json.RawMessage("20"),
			Label: "Interval rotasi token QR (detik)", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(10), MaxValue: ptr(60),
		},
		{
			Key: "attendance.qr_ttl_grace_buckets", ValueType: "int", DefaultValue: json.RawMessage("1"),
			Label: "Toleransi bucket token QR", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(0), MaxValue: ptr(2),
		},
		{
			Key: "attendance.checkin_window_minutes", ValueType: "int", DefaultValue: json.RawMessage("30"),
			Label: "Jendela check-in setelah dibuka (menit)", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(240),
		},
		{
			Key: "attendance.checkin_before_minutes", ValueType: "int", DefaultValue: json.RawMessage("10"),
			Label: "Check-in lebih awal sebelum sesi (menit)", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(0), MaxValue: ptr(120),
		},
		{
			Key: "attendance.late_after_minutes", ValueType: "int", DefaultValue: json.RawMessage("10"),
			Label: "Batas terlambat setelah sesi dibuka (menit)", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(0), MaxValue: ptr(180),
		},
		{
			Key: "attendance.geofence_enabled", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Aktifkan verifikasi geofence", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "attendance.geofence_radius_m", ValueType: "int", DefaultValue: json.RawMessage("100"),
			Label: "Radius geofence default (meter)", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(10), MaxValue: ptr(5000),
		},
		{
			Key: "attendance.geofence_required_for_checkin", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Lokasi wajib saat check-in", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "attendance.geofence_max_accuracy_m", ValueType: "int", DefaultValue: json.RawMessage("100"),
			Label: "Akurasi GPS maksimal untuk check-in (meter)", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(10), MaxValue: ptr(1000),
		},
		{
			Key: "attendance.push_checkin_enabled", ValueType: "bool", DefaultValue: json.RawMessage("false"),
			Label: "Aktifkan push check-in siswa", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"plan", "organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "attendance.voice_enabled", ValueType: "bool", DefaultValue: json.RawMessage("false"),
			Label: "Aktifkan input presensi suara guru", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"plan", "organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "attendance.voice_max_audio_seconds", ValueType: "int", DefaultValue: json.RawMessage("30"),
			Label: "Durasi maksimal rekaman suara (detik)", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(5), MaxValue: ptr(120),
		},
		{
			Key: "attendance.voice_max_audio_mb", ValueType: "int", DefaultValue: json.RawMessage("5"),
			Label: "Ukuran maksimal audio suara (MB)", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(25),
		},
		{
			Key: "attendance.voice_match_min_score", ValueType: "float", DefaultValue: json.RawMessage("0.72"),
			Label: "Ambang kemiripan nama voice", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(0), MaxValue: ptr(1),
		},
		{
			Key: "attendance.voice_ambiguous_margin", ValueType: "float", DefaultValue: json.RawMessage("0.08"),
			Label: "Margin ambiguitas nama voice", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(0), MaxValue: ptr(1),
		},
		{
			Key: "attendance.voice_status_lexicon", ValueType: "jsonb", DefaultValue: json.RawMessage("{\"sakit\": [\"sakit\", \"demam\", \"flu\", \"masuk angin\"], \"izin\": [\"izin\", \"permisi\", \"dispensasi\"], \"alpa\": [\"alpa\", \"tidak hadir\", \"tidak masuk\", \"bolos\"], \"terlambat\": [\"terlambat\", \"telat\"], \"hadir\": [\"hadir\", \"masuk\", \"datang\"]}"),
			Label: "Leksikon status suara presensi", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "attendance.voice_rate_per_minute", ValueType: "int", DefaultValue: json.RawMessage("10"),
			Label: "Batas permintaan suara per menit per guru", Description: "", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(60),
		},
		{
			Key: "attendance.voice_require_consent", ValueType: "bool", DefaultValue: json.RawMessage("false"),
			Label: "Wajib persetujuan sekolah sebelum input suara", Description: "Bila aktif, admin sekolah harus mencatat persetujuan kebijakan suara (attendance_voice_policy)", Group: "Attendance", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "dashboard.next_lesson_lookahead_days", ValueType: "int", DefaultValue: json.RawMessage("7"),
			Label: "Jangkauan pencarian pelajaran berikutnya (hari)", Description: "Batas hari ke depan saat menghitung pelajaran berikutnya dari jadwal", Group: "Dashboard", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(1), MaxValue: ptr(30),
		},
		{
			Key: "dashboard.next_lesson_refresh_seconds", ValueType: "int", DefaultValue: json.RawMessage("60"),
			Label: "Interval penyegaran kartu pelajaran berikutnya (detik)", Description: "", Group: "Dashboard", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(15), MaxValue: ptr(900),
		},
		{
			Key: "dashboard.lesson_lead_minutes", ValueType: "int", DefaultValue: json.RawMessage("5"),
			Label: "Menit sebelum pelajaran untuk status segera dimulai", Description: "", Group: "Dashboard", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(0), MaxValue: ptr(120),
		},
		{
			Key: "exam.proctoring_enabled", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Aktifkan pengawasan browser saat ujian", Description: "", Group: "CBT", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"plan", "organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "exam.tab_switch_detection", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Deteksi pindah tab / minimize / jendela kehilangan fokus", Description: "", Group: "CBT", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "exam.require_fullscreen", ValueType: "bool", DefaultValue: json.RawMessage("false"),
			Label: "Wajib layar penuh (fullscreen) selama ujian", Description: "", Group: "CBT", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "exam.block_copy_paste", ValueType: "bool", DefaultValue: json.RawMessage("true"),
			Label: "Blokir & catat copy/paste saat ujian", Description: "", Group: "CBT", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
		{
			Key: "exam.max_violations", ValueType: "int", DefaultValue: json.RawMessage("3"),
			Label: "Batas pelanggaran sebelum ujian dikumpulkan otomatis (0 = catat saja)", Description: "", Group: "CBT", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(0), MaxValue: ptr(20),
		},
		{
			Key: "exam.event_debounce_seconds", ValueType: "int", DefaultValue: json.RawMessage("3"),
			Label: "Jendela penggabungan event proctoring (detik)", Description: "", Group: "CBT", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(0), MaxValue: ptr(30),
		},
		{
			Key: "exam.proctor_arm_delay_ms", ValueType: "int", DefaultValue: json.RawMessage("1200"),
			Label: "Jeda aktivasi detektor setelah ujian dimulai (ms)", Description: "", Group: "CBT", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(0), MaxValue: ptr(10000),
		},
		{
			Key: "exam.heartbeat_seconds", ValueType: "int", DefaultValue: json.RawMessage("15"),
			Label: "Interval sinkronisasi status ujian siswa (detik)", Description: "", Group: "CBT", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(5), MaxValue: ptr(60),
		},
		{
			Key: "exam.submit_grace_seconds", ValueType: "int", DefaultValue: json.RawMessage("20"),
			Label: "Toleransi keterlambatan kirim jawaban setelah waktu habis (detik)", Description: "", Group: "CBT", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: ptr(0), MaxValue: ptr(300),
		},
		{
			Key: "exam.counted_events", ValueType: "jsonb", DefaultValue: json.RawMessage("[\"tab_hidden\", \"window_blur\", \"fullscreen_exit\", \"copy\", \"cut\", \"paste\"]"),
			Label: "Jenis event yang dihitung sebagai pelanggaran", Description: "", Group: "CBT", SortOrder: 0, IsSensitive: false,
			Scopes: []string{"organization", "school"}, AllowedValues: nil,
			MinValue: nil, MaxValue: nil,
		},
	}
}

func ptr(v float64) *float64 { return &v }
