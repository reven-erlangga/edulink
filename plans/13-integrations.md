# 13 · Integrasi Eksternal

Plan lama hanya menyebut Midtrans/Xendit, WhatsApp, dan email. Untuk sekolah Indonesia,
**Dapodikdas** dan **WA** jauh lebih menentukan adopsi daripada payment gateway.

---

## 13.1 Prinsip

1. **Abstraksi Provider.** Setiap integrasi punya interface + adapter. Ganti provider
   (mis. WA → SMS) tanpa mengubah business logic.
2. **Graceful degrade.** Provider mati → fitur terkait **non-fatal**, tetap jalan dengan
   fallback. Absensi tidak boleh gagal gara-gara WA down.
3. **Async by default.** Semua outbound lewat queue (Arq). Tidak ada request user yang
   menunggu provider eksternal.
4. **Idempotent.** Semua webhook & callback wajib idempotent (retry provider pasti terjadi).
5. **Sebut di privacy policy** setiap kali ada data yang masuk ke pihak ketiga
   (`11-privacy-compliance.md` §11.5).
6. **Semua outbound logged** di `integration_logs` (untuk support & debug).

---

## 13.2 Peta Integrasi

### P0 — wajib untuk beta

| Integrasi | Gunanya | Provider abstraction |
|---|---|---|
| **Object storage** (S3/MinIO) | Foto siswa, tugas, rapor, import file | `StorageProvider` (S3, MinIO) |
| **Transactional email** | Aktivasi akun, reset password, notifikasi invoice | `EmailProvider` (SMTP, SES, Resend) |
| **Pencatatan pembayaran manual** | Pembayaran tunai/transfer dicatat staff | internal, tanpa provider |

> **Apakah WA & Dapodik masuk P0?** Untuk beta, WA blast sering menjadi blocker operasional.
> Tapi WA Business API resmi butuh akun bisnis yang belum tentu disetujui Meta.
> Usulan: **P0 = WA send-only via third-party provider**, P1 = blast & template manager.
> Confirm?

### P1 — penting setelah beta

| Integrasi | Gunanya |
|---|---|
| **Dapodikdas export** | Data siswa & guru diformat sesuai template Dapodikdas (CSV/XLSX). Wajib untuk operasional sekolah |
| **WA send-only** | Notifikasi ke wali (absensi alpa, tagihan, pengumuman) via provider (Fonnte / Wablas / Meta Cloud API) |
| **SMS fallback** | Kalau WA tidak tersedia / wali tidak opted-in |
| **Google Workspace** | Sync email sekolah, Google Classroom link (P2) |
| **Excel export advanced** | Format Dapodikdas, format rapor custom |

### P2 — setelah core

| Integrasi | Gunanya |
|---|---|
| **Midtrans / Xendit** | Payment gateway untuk SPP online (F5, D2) |
| **WA Business API (official)** | Blast resmi, template pesan |
| **Dapodikdas API (sync)** | Submit langsung ke Dapodikdas (kompleks, butuh kerja sama dengan DG) |
| **Google Classroom** | Integrasi tugas |
| **Custom API organization** | Webhook ke sistem sekolah lain |
| **Z-API / WA unofficial** | ⚠️ **Tidak direkomendasikan** — melanggar ToS WhatsApp |

---

## 13.3 Integrasi Indonesia Khas

### Dapodikdas (P1, penting)
- Sekolah **wajib** melaporkan data siswa ke Dapodikdas (Kementerian Pendidikan).
- Format template berubah **rutin** tiap tahun.
- Nilai: kalau EduLink bisa **ekspor format Dapodikdas siap-unggah**, sekolah jauh lebih cepat.
- Syarat: data siswa lengkap (NISN **wajib**), nilai, absensi.
- Rekomendasi: mulai dari **export** dulu (bukan sync API — sync API punya bureaucratic process).

### WhatsApp (P1)
- **WA Blast** ke wali adalah fitur paling dinanti sekolah (menggantikan grup WA yang berantakan).
- Tapi: WA API resmi butuh **approved business account** + template message yang dietujui Meta.
- Rekomendasi: gunakan **third-party WA gateway** (Fonnte, Wablas) di awal (P1), lalu migrasi ke WA official saat volume naik (P2).
- **Privacy**: WA Blast hanya ke nomor yang **opted-in** (lihat `11` §11.4). Persetujuan channel-specific.

### Payment Gateway (P2)
- SPP online via VA / QRIS / e-wallet.
- Midtrans / Xendit → menghasilkan **VA number** atau QRIS string.
- **Privacy**: kirim **nominal + nama**, Jangan kirim NIK/alamat lengkap (lihat `11` §11.2).

### Google Workspace (P1)
- Banyak sekolah sudah pakai Google Workspace / Classroom.
- Sync minimal: **email** (untuk akun guru yang pakai email sekolah).
- Google Classroom (P2): link classroom di mapel, sinkron tugas.

---

## 13.4 Abstraksi Provider

```python
# api/app/services/integrations/

class StorageProvider(Protocol):
    async def upload(self, key: str, data: bytes, mime: str) -> str: ...
    async def signed_url(self, key: str, ttl: int = 3600) -> str: ...

class EmailProvider(Protocol):
    async def send(self, to: str, subject: str, body: str, attachments: list) -> str: ...

class WhatsAppProvider(Protocol):
    async def send_text(self, phone: str, message: str) -> str: ...
    async def send_template(self, phone: str, template: str, params: dict) -> str: ...

class SMSProvider(Protocol):
    async def send(self, phone: str, message: str) -> str: ...

class PaymentGateway(Protocol):
    async def create_va(self, amount: int, bill_ref: str) -> dict: ...
    async def check_status(self, ref: str) -> str: ...
```

Config per organization: `organizations.settings.integrations = { whatsapp: 'fonnte', sms: 'smsku', payment: 'midtrans', email: 'ses' }` — **bisa ganti tanpa deploy**.

---

## 13.5 Webhook & Callback

| Endpoint | Provider | Wajib |
|---|---|---|
| `POST /webhooks/midtrans` | Midtrans | Idempotent, signature validation |
| `POST /webhooks/xendit` | Xendit | Idempotent, signature validation |
| `POST /webhooks/fonnte/status` | Fonnte | Update delivery status |

Aturan webhook:
1. **Verifikasi signature** sebelum proses.
2. **Idempotent** (payment callback pasti di-retry).
3. **Acknowledge cepat** (< 1 detik), proses async.
4. **Simpan payload** untuk audit & dipute.
5. **Reject** unknown organization ref.

---

## 13.6 Template Message (P0)

Template pesan harus **dietujui Meta** (untuk WA official) — artinya perlu di Meta review.
Template tetap perlu diusun lebih awal:

| Template | Kanal | Isi |
|---|---|---|
| Aktivasi akun | Email + WA | "Akun EduLink untuk [nama] siap. Kode: [kode]" |
| Reset password | Email | Link reset |
| Invoice jatuh tempo | Email + WA | "Tagihan SPP [bulan] Rp [amount]. Jatuh tempo [tanggal]." |
| Absensi alpa | WA (ke wali) | "[Siswa] tidak hadir tanggal [tanggal] dengan alasan [alpa]." |
| Pengumuman sekolah | WA (broadcast) | Pesan dari admin sekolah |
| Tagihan baru | WA (ke wali) | "Tagihan SPP [bulan] sebesar Rp [amount] sudah tersedia. Rincian: [link]." |

> ⚠️ **Penting**: WA blast ke banyak wali **harus punya persetujuan channel** (lihat `11` §11.4).
> Tanpa itu, risiko PDP + komplain.

---

## 13.7 Graceful Degradation

| Provider down | Dampak ke fitur | Fallback |
|---|---|---|
| WA | Notifikasi ke wali, blast | App in-app tetap jalan; pakai SMS; queue & retry |
| Email | Aktivasi, reset password | Tampilkan kode aktivasi di UI (kalau organization punya WA); fallback: link shown manual |
| Storage | Upload file, download rapor | Tolak upload dengan pesan jelas (jangan crash); file lama (signed URL) mungkin masih OK |
| Payment gateway | SPP online | Record manual (cash/transfer) tetap jalan |
| **Absensi** | **Inti** | **Tidak bergantung provider — harus tetap jalan** (offline sync) |

**Prinsip**: absensi & penilaian **tidak boleh** bergantung pada provider eksternal.

---

## 13.8 Provider Selection (Rekomendasi Awal)

| Kanal | Provider Pilot | Alasan |
|---|---|---|
| Storage | AWS S3 (atau R2) | Murah, reliable, signed URL mudah |
| Email | AWS SES (atau Resend) | Murah, deliverability baik |
| WA | Fonnte / Wablas (third-party) | Cepat setup, tidak butuh approval Meta |
| SMS | Twilio / SMSku | Murah, backup |
| Payment | Midtrans | Standar de-facto di Indonesia, VA & QRIS |

---

## 13.9 Test Integrasi

| # | Skenario | Ekspektasi |
|---|---|---|
| I1 | WA provider timeout | Notifikasi in-app tetap masuk; queue retry |
| I2 | WA provider 429 (rate limit) | Exponential backoff, tidak crash |
| I3 | Payment webhook duplikat | Idempotent — 1 payment, bukan 2 |
| I4 | Payment webhook signature invalid | `400`, tidak diproses |
| I5 | Storage down saat upload | `503` friendly, file lama (signed URL) mungkin masih OK |
| I6 | Email provider down, aktivasi akun | Kode ditampilkan di UI (fallback) |
| I7 | Payment gateway down, SPP manual | Record manual tetap jalan |
| I8 | Absensi saat semua provider down | Tetap jalan (offline / local-first) |
| I9 | Tenant ganti provider WA | Tidak perlu deploy, langsung config |
| I10 | Blast ke 5.000 nomor | Async, batch, progress visible, tidak timeout |

---

## 13.10 Keputusan Tertunda (⚠️)

| # | Item | Rekomendasi |
|---|---|---|
| I-1 | Provider WA pilot | Fonnte / Wablas (P1). WA official saat P2 |
| I-2 | Payment gateway | Midtrans (standar). QRIS + VA |
| I-3 | Email | SES atau Resend |
| I-4 | Storage | AWS S3 (atau R2 untuk hemat biaya) |
| I-5 | WA blast ke semua wali | **Opt-in** (channel consent), bukan default |
| I-6 | Dapodikdas | Export dulu (P1), sync API (P2) |
| I-7 | Google Classroom | P2 — P1 hanya sync email |

---

> **Ringkasan actionable**:
> 1. **WA Blast** adalah pembeda utama vs kompetitor & paling dinanti sekolah — tapi butuh
>    **channel consent** & **provider pilot** yang cepat.
> 2. **Export Dapodikdas** murah & bernilai tinggi (format siap-unggah).
> 3. **Absensi & nilai** harus **tidak bergantung** pada provider eksternal — local-first.
> 4. Semua integrasi lewat **abstraksi provider** + **graceful degrade** + **async**.
> 5. **Privacy**: setiap provider third-party wajib diebut di privacy policy & punya persetujuan.