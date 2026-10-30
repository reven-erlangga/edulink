# 14 · Non-Functional Requirements, SLO & Operational Limits

`03-architecture.md` §3.8 baru membahas observability. Dokumen ini mengubahnya menjadi
**requirement** yang bisa diuji: SLO, batas, kebijakan retensi, dan prosedur pemulihan.

---

## 14.1 SLO

Target SLO yang bisa diukur. Error budget habis → feature work melambat, prioritize fix.

| Metric | Target (beta) | Target (v1 stabil) |
|---|---|---|
| Availability (bulanan) | 99,5% | 99,9% |
| API p95 latency (read, query biasa) | < 800 ms | < 500 ms |
| API p95 latency (write, non-heavy) | < 700 ms | < 400 ms |
| Dashboard load p95 (SSR) | < 1,5 s | < 1 s |
| **Absensi submit p95** (mulai saat klik → selesai) | **< 3 s** | < 1,5 s |
| Time-to-interactive (mobile, 4G) | < 4 s | < 2,5 s |
| Import 10.000 baris | < 5 menit | < 2 menit |
| Upload file 5 MB | < 10 s | < 5 s |

**Job berat** (generate rapor PDF semua kelas, export besar, import, blast) **tidak**
dihitung di SLO ini — itu async job  SLO sendiri (lihat §14.6).

---

## 14.2 Limit

### Request & Query
| Limit | Nilai | Catatan |
|---|---|---|
| GraphQL query depth | 10 | Cegah N+1 via nesting |
| GraphQL query cost | 1.000 poin | Cegah query berat (list besar + nested) |
| `first` (page size) maks | 100 | Pagination wajib |
| Introspection | **on** di dev, **off** di prod | `03` §3.7 |
| Rate limit API | 300 req/menit per user | Redis token bucket |
| Rate limit login | 5 percobaan / 15 menit per IP+email | `security.login_max_attempts` (`09` US-01) |
| Rate limit absensi submit | 60/menit per user | generously |
| Rate limit WA blast | 10.000 pesan/menit per organization | Batas provider |

### Upload & File
| Limit | Nilai |
|---|---|
| Upload file tunggal maks | `storage.max_file_size_mb` (default **25 MB**, bisa dikurangi paket kecil) |
| Upload foto siswa maks | `students.photo_max_size_mb` (default **5 MB**, auto-resize ke 800 px) |
| Berkas per import maks | **10 MB** |
| Baris per import maks | `students.max_import_rows` (default **10.000**, maks 20.000) |
| Berkas per PPDB maks | 5 berkas × 5 MB |
| MIME yang diizinkan | pdf, jpg, jpeg, png, docx, xlsx, pptx, zip (scan antivirus) |
| Retensi file (tugas/materi) | Permanen (kecuali dihapus manual) |
| Retensi file (temp/export) | 7 hari (signed URL), lalu auto-delete |

### Email & WA
| Limit | Nilai |
|---|---|
| Email blast maks | 5.000 penerima / batch |
| WA blast maks | 5.000 penerima / batch |
| WA blast maks | 10.000 pesan / menit per organization |

---

## 14.3 Retention Policy (Singkat)

Detail lengkap di `11-privacy-compliance.md` §11.5. Ringkas operasional:

> **Retention per organization juga configurable.** Tabel di bawah adalah **default platform**
> (config key `retention.<entitas>`). Sekolah dengan kewajiban hukum lebih ketat bisa
> memilih lebih pendek; platform tidak mengizinkan lebih panjang dari batas maksimum
> (`retention.max_days`). Daftar key: `17` §17.3.

| Data | Retensi | Auto-purge? |
|---|---|---|
| Data siswa & guru | Kelulusan + 5 tahun | Anonymize |
| Nilai & rapor | Selamanya (arsip) | ❌ tidak dihapus |
| Absensi | 5 tahun | Anonymize |
| Tagihan & pembayaran | 10 tahun | Anonymize |
| Foto siswa | Sampai consent dicabut | Delete file |
| **Session** | 30 hari | ✓ auto-delete |
| **Refresh token** | 30 hari (rotating) | ✓ auto-delete |
| **Notifikasi** | 90 hari | ✓ auto-delete |
| **Audit log** | 2 tahun (platform 5) | ✓ auto-delete |
| **Access log** | 1 tahun | ✓ auto-delete |
| **Consent record** | **Selamanya** | ❌ **tidak dihapus** (batas minimum, tidak bisa diubah) |
| **Tenant (terminated)** | 90 hari | ✓ purge |
| Data PPDB (ditolak) | 1 tahun | ✓ delete |

> Consent record **tidak pernah** dihapus — itu bukti kepatuhan (`11` §11.5).

---

## 14.4 Soft Delete Policy

Detail di `07-business-rules.md` §7.8.3.

| Tabel | Soft delete | Restore | Purge |
|---|---|---|---|
| `students`, `teachers`, `users`, `subjects`, `classes`, `assignments`, `materials` | ✓ | 30 hari | ✓ setelah 30 hari |
| `grades`, `attendance_records`, `payments`, `student_bills`, `enrollments` | ❌ | — | ❌ (arsip permanen) |

Purge job: **harian**, pukul 02:00 UTC (= 09:00 WIB).

---

## 14.5 Backup & Recovery

| Aspek | Target |
|---|---|
| Backup database | **WAL archive** kontinu + **full dump** harian |
| Retensi backup | 30 hari harian, 12 bulan bulanan |
| **RPO** (data hilang max) | **≤ 15 menit** |
| **RTO** (lama down max) | **≤ 2 jam** |
| Backup file (S3) | versioning + cross-region |
| Enkripsi backup | Ya (KMS) |
| **Test restore** | **Bulanan** (wajib — backup yang tidak pernah dites = tidak ada backup) |

### Failover & Redundancy
| Komponen | Strategi |
|---|---|
| Postgres | Primary + **read replica** (P2). Failover manual dulu (P0) |
| Redis | Replikasi + persistence (AOF) |
| Object storage | S3 (3-AZ) |
| API | 2 instance (P1). Auto-scale saat load |
| CDN | Cloudflare / CloudFront (cache asset & app shell) |

---

## 14.6 Observability & Alerting

Sudah ada di `03` §3.8 (`Sentry`, OTel, structlog). Ditambah:

| Signal | Alert kalau |
|---|---|
| Error rate 5xx | > 1% dari total request selama 5 menit |
| p95 latency | > 2× SLO selama 10 menit |
| Absensi submit failure | > 5% selama 15 menit (indikasi RLS/masalah auth) |
| Job queue backlog | > 1.000 item, atau job tertua > 30 menit |
| Disk DB | > 80% |
| Connection pool DB | > 90% terpakai |
| Redis memory | > 80% |
| **Organization down** (usage → 0 mendadak) | Ada organization aktif yang usage 0 selama 24 jam (indikasi outage atau adopsi mati) |

Alert route: Sentry → Slack/Discord → on-call. Fatal (DB down, semua organization down) → **telepon**.

---

## 14.7 Matriks Notifikasi (Trigger → Channel → Penerima)

Gap di plan lama: G2/G4 ada tapi matriks trigger belum pernah ditulis.

| Event | In-app | Email | WA | Penerima |
|---|---|---|---|---|
| Aktivasi akun | ✅ | ✅ | ✅ | User baru |
| Reset password | ✅ | ✅ | — | User |
| Tagihan baru dibuat | ✅ | — | — | Siswa, wali |
| Pengingat tagihan (H-3, H+1, H+7) | ✅ | — | ✅ (H+7) | Siswa, wali |
| Pembayaran terverifikasi | ✅ | ✅ | ✅ | Finance, siswa, wali |
| Payment rejected | ✅ | — | — | Finance |
| **Rapor dipublikasikan** | ✅ | — | ✅ | Siswa, wali |
| **Nilai baru diinput** | — | — | — | (tidak) — guru yang input, siswa lihat lewat rapor |
| Tugas baru dibuat | ✅ | — | — | Siswa |
| **Siswa alpa** | ✅ | — | ✅ | Wali, wali kelas |
| **Siswa izin/sakit** | ✅ | — | ✅ | Wali |
| Absensi terkunci | ✅ | — | — | Guru |
| Pengumuman sekolah | ✅ | ✅ | ✅ (jika diaktifkan) | Sesuai audiens |
| PPDB: registrasi baru | ✅ | ✅ | — | Admin PPDB |
| PPDB: status berubah | ✅ | ✅ | ✅ | Pendaftar |
| Tenant: invoice jatuh tempo | ✅ (owner) | ✅ | ✅ | Owner |
| Tenant: mendekati kuota | ✅ (owner) | ✅ | — | Owner, admin platform |
| Tenant: suspended | ❌ | ✅ | ✅ | Owner |
| **Impersonation** | — | ✅ | ✅ | **Owner yayasan** (wajib) |
| **Export data** | ✅ | ✅ | — | Admin yang export |
| Admin: user baru invitations | ✅ | ✅ | — | User |

---

## 14.8 Backup & DR Test (Wajib)

- [ ] Restore full backup di environment terisolasi (bulanan)
- [ ] Verify data integrity setelah restore (jumlah baris, checksum)
- [ ] Failover Postgres (manual, tiap 3 bulan)
- [ ] Test "organization down" scenario: satu organization down ≠ semua down
- [ ] Test rate limit & abuse (Redis)

---

## 14.9 Keamanan NFR

Detail di `03` §3.7 dan `11` §11.7. Tambahan:

| Aspek | Requirement |
|---|---|
| Secret rotation | Semua credential di vault, rotasi **90 hari** ( sesuai provider) |
| Dependency scanning | Dependabot / Trivy aktif, **high severity** → block merge |
| SAST | CodeQL / ruff-security aktif di CI |
| Penetration test | **Sebelum v1 stabil**, min 1× per tahun |
| **OWASP Top 10** | Reviewed tiap release |
| **IDOR test** | `08` §8.9 — **blocker untuk beta** |
| **Tenant isolation test** | `06` Fase 7 — **blocker untuk beta** |

---

## 14.10 ⚠️ Keputusan Tertunda

| # | Item | Rekomendasi |
|---|---|---|
| N1 | SLO 99,5% (beta) → 99,9% (v1)? | Ya, realistis untuk 1 dev |
| N2 | RPO 15 menit & RTO 2 jam? | Realistis untuk Postgres WAL + dump. Confirm |
| N3 | Retensi 30 hari file export | 7 hari signed URL sudah cukup |
| N9 | Limit mana yang per-organization vs per-plan? | Upload & import per-organization; rate limit & quota per-plan |
| N4 | Upload maks 25 MB | Cukup untuk tugas & rapor. Video = tidak didukung (P2) |
| N5 | Rate limit 300 req/menit per user | Generous; naikkan jika ada user  banyak tab |
| N6 | Introspection off di prod | Ya (standar) |
| N7 | Test restore bulanan | **Wajib** — budget waktu 1 jam/bulan |

---

> **Ringkasan actionable**:
> 1. **SLO & rate limit harus jadi config di kode**, bukan asumsi.
> 2. **Retensi & soft delete** harus diimplementasikan sebagai **job terjadwal**.
> 3. **Test restore bulanan** — non-negotiable.
> 4. **Matriks notifikasi** (`14.7`) harus diimplementasikan persis — jangan over-notify
>    (pengguna akan mute, notifikasi jadi tidak berguna).
> 5. **IDOR & isolation test = blocker beta** (`08` §8.9, `10` §10.10, `06` Fase 7).