<!DOCTYPE html>
<html lang="id">
<head>
    <meta charset="UTF-8">
    <title>Katalog Paket & Proposal Langganan Edulink</title>
    <style>
        @page {
            margin: 20mm 15mm 20mm 15mm;
            size: A4 portrait;
        }

        body {
            font-family: 'Helvetica Neue', Helvetica, Arial, sans-serif;
            color: #1e293b;
            font-size: 11px;
            line-height: 1.45;
            margin: 0;
            padding: 0;
        }

        /* Header / Kop Surat */
        .header-table {
            width: 100%;
            border-bottom: 2.5px solid #2563eb;
            padding-bottom: 12px;
            margin-bottom: 18px;
        }

        .header-logo {
            font-size: 24px;
            font-weight: 800;
            color: #1e3a8a;
            letter-spacing: -0.5px;
        }

        .header-logo span {
            color: #2563eb;
        }

        .header-subtitle {
            font-size: 10px;
            color: #64748b;
            margin-top: 2px;
        }

        .header-meta {
            text-align: right;
            font-size: 9.5px;
            color: #64748b;
        }

        .header-meta strong {
            color: #0f172a;
            font-size: 10px;
        }

        /* Title section */
        .doc-title-box {
            background-color: #f8fafc;
            border: 1px solid #e2e8f0;
            border-left: 4px solid #2563eb;
            padding: 10px 14px;
            border-radius: 4px;
            margin-bottom: 18px;
        }

        .doc-title {
            font-size: 14px;
            font-weight: 700;
            color: #0f172a;
            margin: 0 0 4px 0;
            text-transform: uppercase;
            letter-spacing: 0.5px;
        }

        .doc-desc {
            font-size: 10px;
            color: #475569;
            margin: 0;
        }

        /* Section Headings */
        .section-heading {
            font-size: 12px;
            font-weight: 700;
            color: #1e3a8a;
            border-bottom: 1.5px solid #cbd5e1;
            padding-bottom: 4px;
            margin: 18px 0 10px 0;
            text-transform: uppercase;
            letter-spacing: 0.4px;
        }

        /* Tables */
        table.data-table {
            width: 100%;
            border-collapse: collapse;
            margin-bottom: 15px;
        }

        table.data-table th {
            background-color: #f1f5f9;
            color: #0f172a;
            font-weight: 700;
            font-size: 10px;
            text-align: left;
            padding: 8px 10px;
            border: 1px solid #cbd5e1;
        }

        table.data-table td {
            padding: 7px 10px;
            border: 1px solid #e2e8f0;
            font-size: 10px;
            vertical-align: middle;
        }

        table.data-table tr:nth-child(even) {
            background-color: #fafafa;
        }

        .text-center { text-align: center; }
        .text-right { text-align: right; }
        .font-bold { font-weight: 700; }
        .text-primary { color: #2563eb; font-weight: 700; }
        .text-muted { color: #64748b; }

        /* Badges */
        .badge {
            display: inline-block;
            padding: 2px 6px;
            border-radius: 3px;
            font-size: 9px;
            font-weight: 700;
            line-height: 1;
        }

        .badge-core { background-color: #dcfce7; color: #15803d; }
        .badge-standard { background-color: #e0f2fe; color: #0369a1; }
        .badge-premium { background-color: #f3e8ff; color: #7e22ce; }
        .badge-enterprise { background-color: #fee2e2; color: #b91c1c; }

        .check-yes {
            color: #16a34a;
            font-weight: bold;
            font-size: 13px;
        }

        .check-no {
            color: #cbd5e1;
            font-size: 12px;
        }

        /* Card Highlights */
        .highlight-box {
            background-color: #eff6ff;
            border: 1px solid #bfdbfe;
            border-radius: 6px;
            padding: 12px 14px;
            margin-top: 15px;
        }

        .highlight-title {
            font-weight: 700;
            color: #1e40af;
            font-size: 11px;
            margin-bottom: 5px;
        }

        .highlight-list {
            margin: 0;
            padding-left: 18px;
            color: #334155;
            font-size: 9.5px;
        }

        .highlight-list li {
            margin-bottom: 3px;
        }

        /* Footer */
        .footer-table {
            width: 100%;
            margin-top: 25px;
            border-top: 1px solid #e2e8f0;
            padding-top: 10px;
            font-size: 9px;
            color: #64748b;
        }
    </style>
</head>
<body>

    {{-- Kop Surat Header --}}
    <table class="header-table">
        <tr>
            <td style="vertical-align: middle;">
                <div class="header-logo">EDULINK<span>.ID</span></div>
                <div class="header-subtitle">Platform Sistem Informasi & Manajemen Sekolah Terpadu (Multi-Tenant SaaS)</div>
            </td>
            <td class="header-meta" style="vertical-align: middle;">
                <strong>PROPOSAL RESMI & DAFTAR TARIF</strong><br>
                Tanggal Dokumen: {{ date('d F Y') }}<br>
                Ref: EDU-RATE-{{ date('Ym') }}
            </td>
        </tr>
    </table>

    {{-- Title Box --}}
    <div class="doc-title-box">
        <div class="doc-title">Katalog Paket Langganan & Fasilitas Sistem</div>
        <p class="doc-desc">
            Informasi resmi skema paket, batas kuota unit sekolah, dan matriks modul fitur untuk Yayasan Pendidikan dan Lembaga Sekolah.
        </p>
    </div>

    {{-- 1. Tabel Ringkasan & Kuota --}}
    <div class="section-heading">1. Skema Tarif & Batasan Kuota Kapasitas</div>
    <table class="data-table">
        <thead>
            <tr>
                <th style="width: 22%;">Nama Paket</th>
                <th style="width: 18%;" class="text-center">Batas Sekolah</th>
                <th style="width: 18%;" class="text-center">Batas Siswa</th>
                <th style="width: 22%;" class="text-right">Tarif Bulanan</th>
                <th style="width: 20%;" class="text-center">Masa Uji Coba</th>
            </tr>
        </thead>
        <tbody>
            @foreach ($plans as $plan)
                <tr>
                    <td>
                        <strong style="font-size: 11px; color: #0f172a;">{{ $plan->name }}</strong>
                        @if ($plan->description)
                            <div style="font-size: 8.5px; color: #64748b; margin-top: 2px;">{{ Str::limit($plan->description, 60) }}</div>
                        @endif
                    </td>
                    <td class="text-center font-bold">
                        {{ $plan->max_schools ? $plan->max_schools . ' Unit Sekolah' : 'Unlimited' }}
                    </td>
                    <td class="text-center">
                        {{ $plan->max_students ? number_format($plan->max_students, 0, ',', '.') . ' Siswa' : 'Unlimited' }}
                    </td>
                    <td class="text-right text-primary font-bold">
                        {{ $plan->price_monthly ? 'Rp ' . number_format($plan->price_monthly, 0, ',', '.') : 'Hubungi Tim' }}
                        <span style="font-size: 8px; font-weight: normal; color: #64748b;">/bln</span>
                    </td>
                    <td class="text-center">
                        <span class="badge badge-core">{{ $plan->trial_days }} Hari Gratis</span>
                    </td>
                </tr>
            @endforeach
        </tbody>
    </table>

    {{-- 2. Matriks Modul & Fitur --}}
    <div class="section-heading">2. Matriks Ketersediaan Fitur & Modul</div>
    <table class="data-table">
        <thead>
            <tr>
                <th style="width: 32%;">Modul Fitur</th>
                <th style="width: 13%;" class="text-center">Kategori</th>
                @foreach ($plans as $plan)
                    <th class="text-center" style="width: {{ 55 / count($plans) }}%;">
                        {{ $plan->name }}
                    </th>
                @endforeach
            </tr>
        </thead>
        <tbody>
            @foreach ($modules as $modKey => $modInfo)
                <tr>
                    <td>
                        <strong>{{ $modInfo['label'] }}</strong>
                        <div style="font-size: 8.5px; color: #64748b;">{{ $modInfo['description'] }}</div>
                    </td>
                    <td class="text-center">
                        @php
                            $badgeClass = match($modInfo['badge']) {
                                'Core' => 'badge-core',
                                'Standard+' => 'badge-standard',
                                'Premium+' => 'badge-premium',
                                'Enterprise' => 'badge-enterprise',
                                default => 'badge-standard'
                            };
                        @endphp
                        <span class="badge {{ $badgeClass }}">{{ $modInfo['badge'] }}</span>
                    </td>
                    @foreach ($plans as $plan)
                        @php
                            $features = $plan->features ?? [];
                            $isEnabled = !empty($features[$modKey]);
                        @endphp
                        <td class="text-center">
                            @if ($isEnabled)
                                <span class="check-yes">&#10003;</span>
                            @else
                                <span class="check-no">&mdash;</span>
                            @endif
                        </td>
                    @endforeach
                </tr>
            @endforeach
        </tbody>
    </table>

    {{-- 3. Keunggulan Arsitektur & Jaminan --}}
    <div class="highlight-box">
        <div class="highlight-title">&#128737; Keunggulan Arsitektur & Keamanan Edulink Platform:</div>
        <ul class="highlight-list">
            <li><strong>Database Terisolasi Mandiri:</strong> Setiap yayasan/sekolah mendapatkan database tersendiri (Multi-Database Isolation). Data siswa, rapor, dan transaksi keuangan tidak bercampur dengan instansi lain.</li>
            <li><strong>Uji Coba Penuh 14 Hari Tanpa Risiko:</strong> Seluruh fitur pada paket dapat langsung dicoba dan dievaluasi bersama dewan guru sebelum memutuskan berlangganan.</li>
            <li><strong>Pendampingan & Onboarding:</strong> Tim teknis Edulink siap membantu migrasi data siswa awal dan pelatihan operator sekolah.</li>
        </ul>
    </div>

    {{-- Footer Kontak --}}
    <table class="footer-table">
        <tr>
            <td style="width: 60%;">
                <strong>PT Edulink Teknologi Indonesia</strong><br>
                Website: https://edulink.id &bull; Email: sales@edulink.id &bull; WhatsApp: +62 812-3456-7890
            </td>
            <td style="width: 40%; text-align: right; vertical-align: top;">
                Dokumen ini digenerate secara otomatis oleh sistem.<br>
                Hak Cipta &copy; {{ date('Y') }} Edulink Platform. Seluruh hak dilindungi.
            </td>
        </tr>
    </table>

</body>
</html>
