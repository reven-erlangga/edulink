<?php

namespace App\Models\Billing\Plan;

use App\Traits\Common\HasLog;
use Illuminate\Database\Eloquent\Concerns\HasUuids;
use Illuminate\Database\Eloquent\Model;

/**
 * Paket langganan — `plans` (plans/17 §17.4). Harga = BARIS DATABASE,
 * diedit superadmin lewat Filament (Plan Builder), bukan hardcode.
 */
class Plan extends Model
{
    use HasLog, HasUuids;

    protected $table = 'plans';

    protected $guarded = [];

    protected $keyType = 'string';

    public $incrementing = false;

    public const AVAILABLE_MODULES = [
        'attendance' => 'Presensi Siswa (Online & Offline)',
        'grades' => 'Penilaian, Leger & Rapor Nilai',
        'billing' => 'Keuangan Sekolah & Tagihan SPP',
        'timetable' => 'Jadwal Pelajaran (Timetable)',
        'announcements' => 'Pengumuman Sekolah',
        'assignments' => 'Tugas & Materi Pembelajaran',
        'ppdb' => 'PPDB Online (Penerimaan Siswa Baru)',
        'wa_broadcast' => 'Notifikasi WhatsApp Broadcast (WA Gateway)',
        'library' => 'Perpustakaan Digital',
        'hr' => 'Presensi Pegawai & Tenaga Pendidik (HR)',
        'cbt' => 'Computer-Based Test (Ujian Online CBT)',
        'custom_domain' => 'Kustom Domain (.sch.id / domain sendiri)',
        'org_multi_school' => 'Multi-Sekolah dalam 1 Yayasan',
    ];

    public const MODULE_DETAILS = [
        'attendance' => [
            'label' => 'Presensi Siswa',
            'description' => 'Presensi harian dan per-mapel, mendukung mode online dan offline sync.',
            'badge' => 'Core',
            'badge_color' => 'success',
        ],
        'grades' => [
            'label' => 'Penilaian & Rapor',
            'description' => 'Bobot nilai, KKM, leger nilai, dan generate rapor siswa otomatis.',
            'badge' => 'Core',
            'badge_color' => 'success',
        ],
        'billing' => [
            'label' => 'Keuangan & SPP',
            'description' => 'Manajemen tagihan massal, kwitansi, rekap tunggakan & pembayaran.',
            'badge' => 'Core',
            'badge_color' => 'success',
        ],
        'timetable' => [
            'label' => 'Jadwal Pelajaran',
            'description' => 'Penyusunan jadwal otomatis & deteksi bentrok ruangan / guru.',
            'badge' => 'Core',
            'badge_color' => 'success',
        ],
        'announcements' => [
            'label' => 'Pengumuman Sekolah',
            'description' => 'Papan informasi digital untuk guru, siswa, dan orang tua.',
            'badge' => 'Core',
            'badge_color' => 'success',
        ],
        'assignments' => [
            'label' => 'Tugas & Materi Belajar',
            'description' => 'Upload materi pelajaran, pengumpulan tugas siswa dan penilaian.',
            'badge' => 'Standard+',
            'badge_color' => 'info',
        ],
        'ppdb' => [
            'label' => 'PPDB Online',
            'description' => 'Form pendaftaran murid baru online, seleksi, dan konversi ke data siswa.',
            'badge' => 'Standard+',
            'badge_color' => 'info',
        ],
        'wa_broadcast' => [
            'label' => 'WhatsApp Gateway',
            'description' => 'Kirim broadcast notifikasi tagihan SPP & kehadiran via nomor WA resmi.',
            'badge' => 'Standard+',
            'badge_color' => 'info',
        ],
        'org_multi_school' => [
            'label' => 'Multi-Sekolah Yayasan',
            'description' => 'Akses kelola lebih dari 1 unit sekolah dalam 1 akun yayasan.',
            'badge' => 'Standard+',
            'badge_color' => 'warning',
        ],
        'library' => [
            'label' => 'Perpustakaan Digital',
            'description' => 'Katalog buku, sirkulasi peminjaman, dan pencatatan denda.',
            'badge' => 'Premium+',
            'badge_color' => 'primary',
        ],
        'hr' => [
            'label' => 'Presensi Pegawai (HR)',
            'description' => 'Presensi dan rekapitulasi kehadiran tenaga pendidik & staf sekolah.',
            'badge' => 'Premium+',
            'badge_color' => 'primary',
        ],
        'custom_domain' => [
            'label' => 'Custom Domain',
            'description' => 'Menggunakan domain sekolah sendiri (.sch.id / nama yayasan).',
            'badge' => 'Premium+',
            'badge_color' => 'primary',
        ],
        'cbt' => [
            'label' => 'Ujian Online (CBT)',
            'description' => 'Computer-based test dengan timer ujian, acak soal & analitik butir soal.',
            'badge' => 'Enterprise',
            'badge_color' => 'danger',
        ],
    ];

    protected $casts = [
        'price_monthly' => 'integer',
        'price_yearly' => 'integer',
        'trial_days' => 'integer',
        'trial_max_students' => 'integer',
        'max_schools' => 'integer',
        'max_students' => 'integer',
        'max_storage_gb' => 'integer',
        'max_admin_users' => 'integer',
        'max_teacher_users' => 'integer',
        'retention_days_after_terminate' => 'integer',
        'sort_order' => 'integer',
        'is_public' => 'boolean',
        'is_active' => 'boolean',
        'features' => 'array',
        'settings' => 'array',
    ];
}
