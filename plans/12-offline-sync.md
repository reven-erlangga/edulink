# 12 · Offline-First & Sinkronisasi

Ada **konflik prioritas** di plan lama:

- `01-product-overview.md` §1.2 menyebut "komunikasi orang tua lewat grup WA yang berantakan" &
  absensi manual sebagai masalah utama.
- §1.5 menaruh **offline-friendly** sebagai "(future)".
- `02-features.md` L4 (PWA) = **P2**.

Masalahnya: absensi-taking input kelas dilakukan pagi hari, sering di lokasi dengan sinyal
lemah. Kalau absensi tidak bisa diisi tanpa internet, **fitur inti P0 gagal di dipakai**.
Ini bukan fitur P2 — ini kondisi nyata usage.

Dokumen ini menegaskan putting **offline absensi (P0)**, dan menurunkan fitting offline
untuk modul lain ke P2.

---

## 12.1 Keputusan Prioritas

| Modul | Offline? | Prioritas | Alasan |
|---|---|---|---|
| **Absensi** | ✅ ya (write + read cache) | **P0** | Pain point utama, sering sinyal buruk di lapangan |
| Jadwal | ✅ read-only cache | P0 | Guru butuh jadwal offline |
| Daftar siswa kelas | ✅ read-only cache | P0 | Input absensi butuh daftar siswa |
| **Nilai** | ⚠️ **buffer only** (nilai belum terkirim) | P0 (buffer) | Input nilai biasanya saat guru di ruang dengan koneksi cukup — tetap boleh di-buffer |
| Tugas / materi | ❌ online only | P1 | Guru di sekolah, koneksi ada |
| Tagihan / pembayaran | ❌ online only | P0 | Butuh real-time, tidak boleh offline |
| Dashboard | ❌ online only | P0 | Angka basi lebih buruk dari tidak ada |
| **PPDB** | ❌ online only | P1 | Pendaftar mengisi sendiri dari HP |

> **Prinsip: data offline tidak boleh "diam-diam hilang".** Setiap queued write harus
> punya status visible ("menunggu kirim", "terkirim", "gagal") sampai terkonfirmasi server.

---

## 12.2 Arsitektur Offline

```
┌─────────────────────────────────────────────┐
│  Browser (Astro island)                     │
│  ┌────────────────────────────────────────┐  │
│  │ Service Worker                          │  │  cache app shell + static
│  ├────────────────────────────────────────┤  │
│  │ IndexedDB                               │  │
│  │  • roster_cache   (siswa kelas, 7 hari)│  │
│  │  • timetable_cache(7 hari)              │  │
│  │  • attendance_queue (pending writes)   │  │
│  │  • grade_queue      (pending writes)   │  │
│  └────────────────────────────────────────┘  │
└───────────────┬─────────────────────────────┘
                │ background sync (retry + backoff)
                ▼
        GraphQL mutations dengan idempotencyKey
                │
                ▼
            API (server, selalu sumber kebenaran)
```

### Precache saat online
Saat guru membuka app dalam kondisi online:
1. Cache roster kelas yang diajar untuk **7 hari** ke depan.
2. Cache jadwal untuk **seminggu** ke depan.
3. Roster di-cache **per kelas per hari** — jangan cache semua siswa sekolah (boros storage).

### IndexedDB schema (ringkas)
```
attendance_queue: {
  id (uuid v4 = idempotencyKey),
  session_id,             // client-generated UUID, bukan server-generated
  class_id, date, type,
  records: [{ student_id, status, reason, note }],
  submitted_at,           // waktu INPUT (bukan waktu sync)
  device_id,
  status: pending|syncing|synced|failed,
  attempts, last_error
}
```

---

## 12.3 Resolusi Konflik (paling penting, paling sering di-skip)

Konflik terjadi saat 2 guru atau 1 guru di 2 device mengisi absensi kelas yang sama.

| # | Skenario | Strategi | UX |
|---|---|---|---|
| K1 | 1 guru, 1 device, 1x submit | Normal | ✅ |
| K2 | **Guru A & Guru B** isi kelas yang sama, submit hampir bersamaan | **server-wins per record**: record yang arrived duluan jadi installed; yang kedua dapat **diff warning** | Guru kedua melihat: "3 siswa sudah diisi Guru B (nama saya). Data Anda tersimpan, tapi 3 data ini tidak menimpa." |
| K3 | **Guru A sync terlambat**, lalu B sudah submit | server-wins + diff warning | forcing Guru A untuk review |
| K4 | Guru A offline 2 hari, lalu sync | Diterima dalam **7 hari** ke belakang (`attendance.edit_window_hours` reset). Lebih dari 7 hari → butuh `attendance.override` | Sync punya partial reject |
| K5 | **Konflik device yang sama** (guru 2 HP, submit 2× offline, sync 2×) | **Idempotency key** — 2nd sync ignored | Aman, tidak duplikat |
| K6 | Nilai conflict (guru A & B input assessment yang sama) | **last-write-wins + audit log**, plus **conflict_warning** di UI | Guru diberi tahu "Nilai ini diubah Guru lain 5 menit lalu" |

Aturan umum:
- **Idempotency key = client UUID**, bukan timestamp. Ini menjamin tidak ada duplikat meskipun sync 2×.
- **Server authoritative**: offline bukan berarti server boleh kosong.
- Konflik **tidak** diblokir secara silent — selalu ada notifikasi ke user.
- Resolusi konflik harus **diaudit** di `audit_logs` dengan `action=conflict_merged`.

---

## 12.4 Aturan Main Absensi Offline

1. **Sesi dibuat lokal.** Client generate `session_id` (UUID) saat guru buka absensi offline. Saat sync, `openAttendanceSession` dibuat server dengan ID yang sama.
2. **Timezone.** `date` dikirim dalam **local date** (tanggal sekolah, bukan UTC — lihat `07` §7.1). Kalau guru submit untuk "hari ini" lalu sync besok, tetap masuk ke tanggal yang benar.
3. **Edit window** tetap berlaku: > 7 hari (offline case) → butuh `attendance.override`.
4. **Siswa yang tidak ada di roster** di-flag (siswa baru masuk / pindah). Those record **ditolak** dengan pesan jelas, bukan silent-drop.
5. **Sync partial success** diperbolehkan: sebagian record masuk, sebagian konflik. Guru melihat ringkasan: "X berhasil, Y perlu ditinjau, Z ditolak".
6. **Never lose input.** Kalau sync gagal N kali (N=5), record tetap di IndexedDB + UI menampilkan "gagal sync — ada N item menunggu" sebagai banner permanen. Guru harus punya cara **retry manual** dan **download log** untuk support.

---

## 12.5 UI Absensi Offline

```
┌─────────────────────────────────────────┐
│ ⚠️ Mode offline — 3 perubahan belum     │ ← banner sticky, selalu tampil
│    terkirim. Tenang, akan dikirim       │
│    otomatis saat online.                │
├─────────────────────────────────────────┤
│ Kelas 7A — Kamis, 24 Okt 2026           │
│                                         │
│  [ ✓ ] Andi          hadir               │
│  [ ✓ ] Budi          hadir               │
│  [ S ] Citra         sakit  [+ alasan]  │
│  [ A ] Dimas         alpa   [+ alasan]  │
│  …                                      │
├─────────────────────────────────────────┤
│  [ Simpan & Tandai Selesai ]            │ ← tombol tetap aktif offline!
└─────────────────────────────────────────┘
```

Kraft penting:
- Tombol submit **tidak** disabled saat offline — justru harus bisa dipakai.
Setelah submit offline: "Tersimpan di perangkat. Akan terkirim saat online." + **nomor antrean**.
- Ada **indikator per-item**: "⏳ menunggu" / "✓ terkirim" / "⚠ perlu ditinjau".
-_sync status terpusat_ di Settings → "Sinkronisasi".

---

## 12.6 API untuk Sync

```graphql
mutation SyncAttendance($items: [OfflineAttendanceInput!]!) {
  syncAttendance(items: $items) {
    results {                 # satu hasil per item
      idempotencyKey
      status                   # SYNCED | CONFLICT | REJECTED | EXPIRED
      sessionId
      acceptedRecords
      conflicts { studentId, existingBy, existingAt, existingStatus }
      rejected  { studentId, reason }   # mis. siswa tidak ada di kelas
      message                   # human-readable Bahasa Indonesia
    }
  }
}
```

Aturan server:
- `syncAttendance` **idempotent** per `idempotencyKey` (sudah diproses → return hasil lama).
- Batas batch: **100 item** per request (lihat `14-nfr-slo.md`).
- Selalu return **hasil per item**, tidak all-or-nothing (supaya 1 konflik tidak memblokir 97 record).

---

## 12.7 Prioritas & Non-Tujuan

**P0 (MVP):**
- PWA shell + service worker (app shell cacheable).
- IndexedDB roster & timetable cache (7 hari).
- attendance_queue dengan idempotencyKey.
- syncAttendance mutation + UI status.
- conflict detection & diff warning.
- Offline banner yang jelas.

**P1 (post-MVP):**
- grade_queue (buffered offline).
- Background sync otomatis (saat tab dibuka).
- Roster cache lebih dari 7 hari.

**P2 / tidak:**
- Offline penuh untuk semua modul.
- Edit offline complex (nilai lengkap per kelas) — ⚠️ reconcile conflict sangat sulit; jangan.
- Full CRDT / CRDT-style collaboration.

> ⚠️ **Rekomendasi jujur**: Full CRDT-style sync (CRDT/operational transform) terlalu berat
> untuk v1. Last-write-wins + idempotency + conflict UI sudah menutup 95% kasus nyata.
> CRDT hanya perlu jika nanti ada **kolaborasi real-time** (mis. mengoreksi nilai
> bersama). Itu bukan use case v1.

---

## 12.8 Dampak ke Requirement Plan Lama

| Plan lama | Perubahan |
|---|---|
| `02` L4 PWA (P2) | **Naikkan ke P0** — minimal app shell + absensi queue |
| `01` §1.5 offline "(future)" | Diganti: offline absensi = P0 |
| `06` Fase 0 | Tambah: PWA setup, service worker, IndexedDB wrapper |
| `06` Fase 3 | Tambah: sync endpoint + conflict handling + offline UI |

---

## 12.9 Test Offline

| # | Skenario | Ekspektasi |
|---|---|---|
| O1 | Guru isi absensi offline, submit, sync → 1 record | `SYNCED`, `attendance_sessions` dibuat |
| O2 | Sync request **diulang** (retry) | Tidak ada duplikat (idempotent) |
| O3 | 2 device guru sama, submit 2× (offline), sync | 1 sesi, 1 hasil |
| O4 | Guru A & B submit kelas yang sama | 1 archived, 1 `CONFLICT` dengan diff |
| O5 | Guru offline 8 hari lalu sync | `EXPIRED`, perlu `attendance.override` |
| O6 | Sync sebagian gagal (3 ok, 1 konflik, 1 rejected) | Hasil **per item** dikembalikan, tidak all-or-nothing |
| O7 | Roster cache 7 hari, guru buka kelas lama (>7 hari) | "Data roster perlu update" (blocking, bukan data salah) |
| O8 | Timezone: input "24 Okt" sync "26 Okt" | Masuk ke sesi **24 Okt** (tanggal lokal) |
| O9 | Net drop saat sync (mid-request) | Retry exponential backoff, tidak double-create |
| O10 | Guru input siswa yang sudah pindah kelas | `REJECTED` dengan "siswa tidak ada di kelas ini" |
| O11 | Queue > 100 item | Client auto-batch (tidak error) |
| O12 | Offline > 5 gagal sync | Banner permanen "N item gagal", ada tombol retry + download log |