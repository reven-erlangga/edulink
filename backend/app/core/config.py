"""Central settings (pydantic-settings). Env prefix: EDULINK_.

2 databases: tenant (client app data, RLS) + platform (internal team data).
Migration URLs connect as the `edulink` superuser; app runtime connects as
`edulink_api` (tenant, RLS-bound) / `edulink_portal` (platform).
"""
from functools import lru_cache

from pydantic import model_validator
from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_prefix="EDULINK_", env_file=".env", extra="ignore")

    env: str = "dev"

    # DEV default → layanan EnvKit di mesin ini:
    #   postgres  127.0.0.1:5432 (container `postgres`, postgres/postgres)
    #   redis     127.0.0.1:6379
    #   mailpit   127.0.0.1:8025
    # Kalau pakai docker-compose sendiri (production ke depan), override lewat env var.
    database_url_tenant: str = "postgresql+psycopg://edulink_api:edulink-api@127.0.0.1:5432/edulink_tenant"
    database_url_platform: str = "postgresql+psycopg://edulink_portal:edulink-portal@127.0.0.1:5432/edulink_platform"

    # Migrasi jalan sebagai owner (postgres) — bypass role utk platform staff path saja
    migration_url_tenant: str = "postgresql+psycopg://postgres:postgres@127.0.0.1:5432/edulink_tenant"
    migration_url_platform: str = "postgresql+psycopg://postgres:postgres@127.0.0.1:5432/edulink_platform"

    redis_url: str = "redis://127.0.0.1:6379/0"
    jwt_secret: str = "dev-only-change-me"
    jwt_access_ttl_min: int = 15
    jwt_refresh_ttl_days: int = 30

    # Ory Hydra (SSO) — plans/30. Default mati: auth HS256 lama tetap dipakai
    # sampai cutover per environment. Verifikasi token Hydra via introspection.
    hydra_enabled: bool = False
    hydra_issuer: str = "http://localhost:4444/"
    # Hydra v26: introspection hanya di Admin API (port internal 4445)
    hydra_introspection_url: str = "http://localhost:4445/admin/oauth2/introspect"
    # Normalized introspection endpoint on apps/auth. When set it takes
    # precedence over direct Hydra introspection and returns flat claims.
    auth_introspect_url: str = ""
    hydra_client_id: str = ""
    hydra_client_secret: str = ""
    hydra_audience: str = "https://api.edulink.id"

    # CORS untuk SPA (teacher/education PWA memanggil langsung dengan Bearer)
    cors_origins: str = "http://localhost:4321,http://localhost:4323,http://localhost:4324"

    def cors_origins_list(self) -> list[str]:
        return [o.strip() for o in self.cors_origins.split(",") if o.strip()]

    # GraphQL Gateway / BFF (plans/35) — domain rollout flags + internal service URLs.
    # Empty gateway_domains keeps the legacy monolith path (safe rollback).
    gateway_domains: str = ""  # comma-separated: auth,access,platform,academic,...
    gateway_timeout_seconds: float = 10.0
    auth_service_url: str = "http://127.0.0.1:8102"
    access_service_url: str = "http://127.0.0.1:8111"
    platform_service_url: str = "http://127.0.0.1:8104"
    academic_service_url: str = "http://127.0.0.1:8105"
    communication_service_url: str = "http://127.0.0.1:8106"
    messaging_service_url: str = "http://127.0.0.1:8107"
    finance_service_url: str = "http://127.0.0.1:8108"
    cbt_service_url: str = "http://127.0.0.1:8109"
    media_service_url: str = "http://127.0.0.1:8110"
    asset_service_url: str = "http://127.0.0.1:8103"
    # Shared secret for the platform activation-completion signal bridge
    # (X-Internal-Secret). Empty disables the bridge (activation still works).
    platform_internal_secret: str = ""
    presigned_upload_ttl_seconds: int = 900

    # Mail (EnvKit Mailpit — SMTP tanpa auth, tanpa enkripsi).
    # Dibaca dari EDULINK_SMTP_* bila ada, fallback ke MAIL_* (Laravel-style)
    # agar satu file .env bisa dipakai dua app. Default = Mailpit lokal.
    smtp_host: str = "127.0.0.1"
    smtp_port: int = 1025
    smtp_username: str | None = None
    smtp_password: str | None = None
    smtp_encryption: str | None = None
    mail_from: str = "noreply@edulink.id"
    mail_from_name: str = "EduLink"
    frontend_url: str = "http://localhost:4321"

    # Web Push (PWA) — VAPID. Default = kunci dev (JANGAN dipakai produksi);
    # override lewat EDULINK_VAPID_* di deployment. Frontend memakai public key
    # yang sama lewat VITE_VAPID_PUBLIC_KEY.
    vapid_public_key: str = "BNgsPmmOzII9G838JsOTYwf0r3zzX9mU13WuXR5tf5UcCUjKm4JnH3PaNqfL2GMPSOu6E3eynveiioDVfjEwrCY"
    vapid_private_key: str = "9YfB1E8Ja9JoAU242e6ufVGXQ6glNiJp8a6KL7qMkSg"
    vapid_subject: str = "mailto:admin@edulink.id"

    # Enkripsi kredensial integrasi per tenant (Midtrans). KEK produksi WAJIB
    # dari DopBase env backend: EDULINK_INTEGRATION_KEK (base64 32 byte).
    integration_kek: str = "z+pLSAZLRJu3PT7SZSKWKe4ecLYMuiCjFRyDIxrMGZ4="
    integration_kek_id: str = "dev-v1"
    midtrans_sandbox_base: str = "https://api.sandbox.midtrans.com"
    midtrans_prod_base: str = "https://api.midtrans.com"

    # Presensi suara (plans/31 §8.4) — STT lokal ringan (faster-whisper small int8 CPU).
    # Provider: "local" (default, model ringan multilingual) atau "stub" (test/dev).
    stt_provider: str = "local"
    stt_model: str = "small"          # small = 244M params, int8 CPU ~500MB; lebih akurat utk nama Indonesia vs base
    stt_device: str = "cpu"
    stt_compute_type: str = "int8"
    stt_model_dir: str | None = None
    stt_timeout_seconds: int = 45
    stt_stub_text: str = "semua hadir"

    # Object storage (MinIO EnvKit / S3 compatible) — plans/13 §13.3, 14 §14.3.
    # DEV default: MinIO EnvKit 127.0.0.1:9500 (minioadmin/minioadmin).
    # Produksi: S3/R2 lewat env EDULINK_S3_*; bucket privat, stream lewat API.
    s3_endpoint: str = "http://127.0.0.1:9500"
    # Public endpoint used to sign browser-facing presigned URLs (plans/35 §10).
    # Empty = same as s3_endpoint. In compose: http://localhost:9501 (host port of media-minio).
    s3_public_endpoint: str = ""
    s3_access_key: str = "minioadmin"
    s3_secret_key: str = "minioadmin"
    s3_region: str = "us-east-1"
    s3_bucket: str = "edulink-media"
    # Base URL publik backend untuk URL media/embed (kosong = turunan request).
    public_base_url: str = ""

    # Video pembelajaran — HLS tersegmentasi (plans/14 §14.3; mempercepat buffering).
    # Limit & segmentasi juga dapat dioverride lewat config engine (plans/17).
    video_max_upload_mb: int = 512
    video_hls_segment_seconds: int = 6
    video_rendition_heights: str = "360,720,1080"
    material_max_upload_mb: int = 25
    ffmpeg_bin: str = "ffmpeg"
    ffprobe_bin: str = "ffprobe"

    # Baseline security plan 33: batas body HTTP umum. Endpoint upload video
    # yang memang besar dibatasi oleh config video_max_upload_mb sendiri.
    http_max_body_mb: int = 25
    log_json: bool = True
    log_level: str = "INFO"

    @model_validator(mode="after")
    def _reject_default_secrets_in_production(self) -> "Settings":
        env_name = (self.env or "").strip().lower()
        if env_name in {"prod", "production", "staging"}:
            defaults = {
                "EDULINK_JWT_SECRET": "dev-only-change-me",
                "EDULINK_VAPID_PRIVATE_KEY": "9YfB1E8Ja9JoAU242e6ufVGXQ6glNiJp8a6KL7qMkSg",
                "EDULINK_INTEGRATION_KEK": "z+pLSAZLRJu3PT7SZSKWKe4ecLYMuiCjFRyDIxrMGZ4=",
                "EDULINK_S3_SECRET_KEY": "minioadmin",
            }
            current = {
                "EDULINK_JWT_SECRET": self.jwt_secret,
                "EDULINK_VAPID_PRIVATE_KEY": self.vapid_private_key,
                "EDULINK_INTEGRATION_KEK": self.integration_kek,
                "EDULINK_S3_SECRET_KEY": self.s3_secret_key,
            }
            bad = [name for name, default in defaults.items() if not current[name] or current[name] == default]
            for field_name, default in (
                ("database_url_tenant", "edulink-api@"),
                ("database_url_platform", "edulink-portal@"),
                ("migration_url_tenant", "postgres:postgres@"),
                ("migration_url_platform", "postgres:postgres@"),
            ):
                if default in getattr(self, field_name, ""):
                    bad.append(f"EDULINK_{field_name.upper()}")
            if bad:
                raise ValueError(
                    "Secret production belum diatur / masih default dev: " + ", ".join(sorted(set(bad)))
                )
        return self


@lru_cache
def settings() -> Settings:
    return Settings()
