# 15 · Metrik Produk, Analytics & Event Tracking

`06-implementation-plan.md` punya "exit criteria" yang bersifat engineering (test hijau,
coverage ≥70%). Itu **bukan** metrik bisnis — tidak ada cara tahu apakah MVP ini
**disukai sekolah** atau tidak.

Dokumen ini mendefinisikan: north star metric, funnel aktivasi, definisi retention,
event tracking, dan cara mengukurnya.

---

## 15.1 North Star Metric

> **Weekly Active School (WAS)**
> Jumlah organization yang pada 7 hari terakhir **menyulfill minimal 1 aksi inti**:
> absensi tercatat ATAU nilai diinput ATAU tagihan dibuat ATAU tugas diberikan.

Kenapa ini north star:
- Mengukur **sekolah yang benar-benar dipakai**, bukan sekolah yang daftar.
- Tidak bisa di-ratchet hanya dengan traffic — harus ada interaksi nyata.
- Organization dengan aktivitas → ada revenue.

Bukan north star: jumlah signup, jumlah unduhan app, jumlah user login. Semuanya vanity.

---

## 15.2 Metrik Utama

| Kategori | Metrik | Definisi | Target awal |
|---|---|---|---|
| **Aktivasi** | Tenant aktif | Selesai wizard onboarding (wajib step 3–7) dalam 14 hari sejak create | 70% |
| **Adopsi modul** | % organization pakai absensi mingguan | Organization dengan ≥1 `attendance.submit` per minggu | 80% (dari aktif) |
| **Adopsi guru** | % guru aktif mingguan | Guru dengan ≥1 aksi (absensi/nilai/tugas) per minggu | 60% |
| **Retensi organization** | Organization aktif bulan ke-3 | Organization yang masih WAS di bulan ke-3 | 50% |
| **Kelas guru** | % guru yang input ≥80% absensi | Kepatuhan absensi per guru | 70% |
| **Revenue** | MRR | Total invoice verified bulanan | — |
| **Conversion** | Trial → paid | % organization yang jadi berbayar | 50% |
| **Churn** | Tenant churn bulanan | Tenant yang berhenti jadi WAS | < 5%/bulan |
| **TTFV** | Time to First Value | Create organization → aksi pertama (absensi/nilai) | < 1 hari kerja |
| **Support load** | Tiket per organization aktif | Rasio support | < 0,5 |

---

## 15.3 Funnel Aktivasi (14 hari sejak organization dibuat)

```
createOrganization
    │
    ▼
Wizard: tahun ajaran + kelas + mapel + guru + siswa    ← "data master ready"
    │                                                     (step wajib)
    ▼
Aksi pertama: absensi / nilai / tagihan / tugas           ← TTFV
    │
    ▼
Aksi rutin: 3+ hari dalam seminggu (retention awal)
    │
    ▼
Modul kedua dipakai: keuangan ATAU tugas ATAU PPDB
    │
    ▼
Ortu aktif: ≥1 orang tua login
    │
    ▼
Bayar: trial → paid
```

Setiap step **diinstrumentasi**. Kalau funnel mentok di "data master ready", masalahnya
onboarding wizard / import Excel. Kalau mentok di "modul kedua", masalahnya fr.

---

## 15.4 Retensi Definisi

| Segmen | Definisi retention |
|---|---|
| **OrganizationRetention (mingguan)** | WAS di week N ÷ organization yang aktif di week 1 |
| **Cohort bulanan** | Cohort organization berdasarkan bulan create → % masih WAS di bulan+1, +2, +3 |
| **GuruRetention** | Guru yang masih punya ≥1 aksi di bulan ke-2 |
| **Siswa/OrtuRetention** | Minimal opens app 4 dari 8 minggu pertama |

Penting: **retention dihng per cohort bulan create**, bukan rata-rata. Rata-rata
menyembunyikan cohort buruk.

---

## 15.5 Event Tracking

### Fungsi `track()`
Semua event dikirim **server-side** (dari API, bukan browser) — lebih reliable, tidak
bisa di-block adblocker, dan tidak bisa dipalsukan oleh pihak lain.

```python
# dipanggil dari service layer, bukan resolver
tracker.track(
    user_id=...,
    tenant_id=...,
    event="attendance_submitted",
    properties={ "class_id":..., "records_count": 28, "is_offline_sync": False },
    timestamp=utcnow(),
)
```

### Event Inti

| Event | Trigger | Properti penting |
|---|---|---|
| `organization_created` | Super admin create | plan, trial_days, created_by |
| `onboarding_step_completed` | Wizard step | step, school_id NULL untuk Wizard A |
| `onboarding_completed` | Wizard selesai | total_duration |
| `student_imported` | Import commit | row_count, error_count, school_id, is_first_import |
| `teacher_invited` | Invite guru | count, role |
| `attendance_submitted` | Submit absensi | class_id, records_count, is_offline_sync |
| `attendance_conflict` | Sync conflict | conflict_count, users_involved |
| `grades_bulk_submitted` | Bulk grades | assessment_id, student_count |
| `report_card_published` | Publish rapor | student_count, class_id |
| `bill_generated` | Generate tagihan | count, total_amount, period |
| `payment_verified` | Verifikasi bayar | amount, method, days_overdue |
| `assignment_created` | Guru buat tugas | class_id, due_days |
| `assignment_submitted` | Siswa kumpul | is_late, assignment_id |
| `announcement_published` | Publish pengumuman | audience, reach |
| `notification_sent` | Notifikasi | channel, type, delivered |
| `wa_blast_sent` | Blast WA | reach, template_id |
| `user_invited` | Invite user | role, channel |
| `user_activated` | Aktivasi akun | role, method (email/code) |
| `parent_first_login` | Wali login pertama | student_count |
| `student_first_login` | Siswa login pertama | — |
| `data_exported` | Export | entity_count, total_rows |
| `search_performed` | Search | query_length, result_count |
| `support_requested` | Kontak support | severity, module |

### Prinsip Tracking

1. **Server-side, bukan client** — reliable, tidak bisa di-block.
2. **Konsisten dengan Atomic** — track di service yang sama dengan operasi DB (dalam 1 transaction).
3. **Jarang & bermakna** — jangan track setiap klik. Track **aksi** (nilai, absensi, tagihan), bukan navigasi.
4. **Anonymized & compliant** — tidak ada PII dalam properti event. Hanya `organization_id`, `user_id`, `role`.
5. **Aggregate by default** — laporan hanya menampilkan data agregat, tidak individual (`11` §11.1).

---

## 15.6 Analytics Stack

| Lapisan | Tool |
|---|---|
| Event collection | Tabel `product_events` di Postgres (P0), nanti diekspor ke analytics terpisah (P1) |
| Dashboard internal | Metabase / Grafana (P0, self-hosted) |
| Funnel/cohort | Query SQL + Metabase (P0). Amplitude/Mixpanel (P2) |
| Error | Sentry (P0) |
| Ops | Grafana (P0) |

> **P0 pragmatic**: Simpan event di `product_events` (tabel Postgres), query dengan SQL untuk dashboard.
> Tidak perlu tool analytics eksternal untuk MVP. Ambil yang cukup dulu.

### Skema `product_events`
```sql
CREATE TABLE product_events (
  id           BIGSERIAL PRIMARY KEY,
  event        TEXT NOT NULL,
  organization_id UUID NULL,      -- NULL untuk platform-level events
  user_id      UUID NULL,
  actor_role   TEXT NULL,
  properties   JSONB NOT NULL DEFAULT '{}',
  occurred_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ON product_events (event, occurred_at);
CREATE INDEX ON product_events (tenant_id, occurred_at);
CREATE INDEX ON product_events (user_id, occurred_at);
```

Retensi `product_events`: **24 bulan** (agregat), lalu di-rollup ke tabel harian.

---

## 15.7 North Star Query (SQL)

```sql
-- Weekly Active School: organization dengan minimal 1 aksi inti dalam 7 hari
WITH active_tenants AS (
  SELECT DISTINCT tenant_id
  FROM product_events
  WHERE event IN ('attendance_submitted','grades_bulk_submitted',
                  'bill_generated','assignment_created','report_card_published')
    AND occurred_at >= now() - interval '7 days'
    AND tenant_id IS NOT NULL
)
SELECT
  COUNT(*) AS weekly_active_schools,
  -- konversi ke paid
  COUNT(*) FILTER (WHERE EXISTS (
    SELECT 1 FROM subscriptions s
    WHERE s.tenant_id = a.tenant_id AND s.status = 'active'
  )) AS paid_from_active
FROM active_tenants a;
```

Retention per cohort bulan (retensi dihitung terhadap ukuran cohort, **bukan** rata-rata):

```sql
WITH cohort AS (
  SELECT id AS tenant_id,
         date_trunc('month', created_at) AS cohort_month,
         date_trunc('month', created_at) + interval '1 month' AS plus_1m,
         date_trunc('month', created_at) + interval '2 months' AS plus_2m,
         date_trunc('month', created_at) + interval '3 months' AS plus_3m
  FROM tenants
  WHERE created_at >= '2026-01-01'
),
active AS (   -- satu baris per organization per bulan
  SELECT DISTINCT tenant_id, date_trunc('month', occurred_at) AS active_month
  FROM product_events
  WHERE event IN ('attendance_submitted','grades_bulk_submitted',
                  'bill_generated','assignment_created','report_card_published')
    AND tenant_id IS NOT NULL
)
SELECT
  c.cohort_month,
  COUNT(*)                                                    AS cohort_size,
  COUNT(*) FILTER (WHERE a1.tenant_id IS NOT NULL)            AS retained_m1,
  COUNT(*) FILTER (WHERE a2.tenant_id IS NOT NULL)            AS retained_m2,
  COUNT(*) FILTER (WHERE a3.tenant_id IS NOT NULL)            AS retained_m3,
  ROUND(100.0 * COUNT(*) FILTER (WHERE a1.tenant_id IS NOT NULL) / COUNT(*), 1) AS pct_m1,
  ROUND(100.0 * COUNT(*) FILTER (WHERE a3.tenant_id IS NOT NULL) / COUNT(*), 1) AS pct_m3
FROM cohort c
LEFT JOIN active a1 ON a1.tenant_id = c.tenant_id AND a1.active_month = c.plus_1m
LEFT JOIN active a2 ON a2.tenant_id = c.tenant_id AND a2.active_month = c.plus_2m
LEFT JOIN active a3 ON a3.tenant_id = c.tenant_id AND a3.active_month = c.plus_3m
GROUP BY c.cohort_month
ORDER BY c.cohort_month;
```

---

## 15.8 Alert & Review Rhythm

| Ritme | Konten |
|---|---|
| Harian (automated) | WAS, error rate, signups, trial expiry minggu ini, organization down |
| Mingguan (team) | Funnel update, top support issues, feature flags, MRR |
| Bulanan | Cohort retention, churn analysis, pricing review, roadmap reprioritisasi |
| Kuartalan | Competitive review (`16`), positioning check, roadmap |

### North Star Review
Satu halaman dashboard: WAS, tren 30 hari, top 5 organization by growth, churn week ini,
funnel conversion rate, MRR.

---

## 15.9 ⚠️ Keputusan Tertunda

| # | Item | Rekomendasi |
|---|---|---|
| M1 | Target aktivasi 70% dalam 14 hari | Realistis untuk 1 dev? Confirm |
| M2 | Target retensi bulan ke-3 = 50% | Optimistis untuk MVP? Consider 30% |
| M3 | North Star = WAS | Confirm — alternatif: "jumlah siswa dengan rapor dipublikasikan" |
| M4 | Retention `product_events` 24 bulan | Cukup untuk analisis cohort |
| M5 | Track server-side | Ya (reliable, privacy-safe) |
| M6 | Amplitude/Mixpanel perlu? | Tidak untuk MVP. Postgres + Metabase cukup |
| M7 | Event `attendance_conflict` | Bagus untuk monitor kualitas offline sync |

---

> **Ringkasan actionable**:
> 1. **North Star = Weekly Active School** — bukan signup, bukan login.
> 2. **Instrument funnel onboarding** dari hari pertama — tanpa itu, tidak tahu di mana organization berhenti.
> 3. **Track server-side, property PII-frei** — reliable & compliant (`11`).
> 4. **Retention per cohort**, bukan rata-rata.
> 5. **Postgres + Metabase** cukup untuk MVP — jangan over-engineer analytics.
> 6. Review mingguan: funnel + churn. Ini yang menentukan arah roadmap.