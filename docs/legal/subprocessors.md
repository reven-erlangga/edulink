# Daftar Sub-Processor — EduLink (Fase 1A)

Diperbarui: 2026-12-22 · Pemilik: Tim Platform

| Sub-processor | Tujuan | Data yang diproses | Lokasi |
|---|---|---|---|
| PostgreSQL (terkelola/self-hosted) | Database tenant + platform (RLS) | Seluruh data aplikasi | Region deployment sekolah |
| Redis | Cache & rate-limit | Token sesi (hash), counter | Region deployment |
| MinIO / S3-compatible storage | Penyimpanan avatar, logo, lampiran, media CBT | File yang diunggah pengguna | Region deployment |
| Ory Hydra | SSO/OIDC (bila diaktifkan per environment) | Kredensial & token | Region deployment |
| OpenTelemetry collector | Observability (log terstruktur tanpa PII) | Log aplikasi ter-masking | Region deployment |
| SMTP (Mailpit di dev) | Email onboarding & dunning | Alamat email penerima | Dev: lokal; Prod: konfigurasi per-deployment |

Perubahan sub-processor diumumkan ≥30 hari sebelum berlaku; sekolah dapat
keberatan melalui kontak DPO. Daftar ini adalah sumber kebenaran untuk
klausul sub-processor pada DPA.
