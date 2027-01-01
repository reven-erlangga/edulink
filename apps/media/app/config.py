from __future__ import annotations

import os
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

import yaml


@dataclass
class Config:
    host: str = "0.0.0.0"
    port: int = 8110
    db_store: str = "memory"
    database_url: str = "postgresql://media:media@127.0.0.1:5443/edulink_media"
    jwt_secret: str = "dev-only-media-jwt-secret-change-me"
    jwt_issuer: str = "edulink"
    jwt_audience: str = ""
    jwt_leeway_seconds: int = 0
    auth_introspection_url: str = ""
    auth_introspection_client_id: str = ""
    auth_introspection_client_secret: str = ""
    auth_introspection_timeout_seconds: int = 3

    # External service URLs (optional; media runs with injected fakes in tests).
    academic_url: str = ""
    platform_url: str = ""
    gateway_timeout_seconds: int = 5

    # Storage.
    storage_driver: str = "memory"  # memory | fs | s3
    storage_dir: str = ""
    s3_endpoint: str = "http://127.0.0.1:9500"
    s3_access_key: str = "minioadmin"
    s3_secret_key: str = "minioadmin"
    s3_region: str = "us-east-1"
    s3_bucket: str = "edulink-media"
    public_base_url: str = ""
    frontend_url: str = "http://localhost:4321"
    subdomain: str = "demo"

    # Upload limits/thresholds.
    http_max_body_mb: int = 512
    avatar_max_bytes: int = 1_500_000
    chat_max_bytes: int = 5 * 1024 * 1024
    attendance_max_bytes: int = 5 * 1024 * 1024
    material_max_upload_mb: int = 25

    # Video processing/HLS.
    video_max_upload_mb: int = 512
    video_hls_segment_seconds: int = 6
    video_rendition_heights: str = "360,720,1080"
    ffmpeg_bin: str = "ffmpeg"
    ffprobe_bin: str = "ffprobe"

    # Speech-to-text defaults (platform config may override attendance voice keys).
    stt_provider: str = "local"  # local | stub
    stt_model: str = "small"
    stt_device: str = "cpu"
    stt_compute_type: str = "int8"
    stt_model_dir: str = ""
    stt_timeout_seconds: int = 45
    stt_stub_text: str = "semua hadir"
    stt_max_audio_seconds: int = 30

    # Attendance voice fallback config.
    voice_enabled: bool = False
    voice_max_audio_mb: int = 5
    voice_max_audio_seconds: int = 30
    voice_rate_per_minute: int = 10
    voice_require_consent: bool = False
    voice_match_min_score: float = 0.72
    voice_ambiguous_margin: float = 0.08
    voice_status_lexicon: dict[str, list[str]] | None = None

    @classmethod
    def load(cls, path: str | None = None) -> "Config":
        raw: dict[str, Any] = {}
        config_path = path or os.getenv("MEDIA_CONFIG_PATH", "configs/config.yaml")
        if config_path and Path(config_path).is_file():
            raw = yaml.safe_load(Path(config_path).read_text()) or {}
        cfg = cls()
        server = raw.get("server") or {}
        if server.get("host"):
            cfg.host = str(server["host"])
        if server.get("port") is not None:
            cfg.port = int(server["port"])
        db = raw.get("database") or {}
        if db.get("store"):
            cfg.db_store = str(db["store"]).lower()
        if db.get("url"):
            cfg.database_url = str(db["url"])
        auth = raw.get("auth") or {}
        if auth.get("jwt_secret"):
            cfg.jwt_secret = str(auth["jwt_secret"])
        if auth.get("jwt_issuer"):
            cfg.jwt_issuer = str(auth["jwt_issuer"])
        if auth.get("jwt_audience") is not None:
            cfg.jwt_audience = str(auth["jwt_audience"])
        if auth.get("jwt_leeway_seconds") is not None:
            cfg.jwt_leeway_seconds = int(auth["jwt_leeway_seconds"])
        if auth.get("introspection_url") is not None:
            cfg.auth_introspection_url = str(auth["introspection_url"])
        if auth.get("introspection_client_id") is not None:
            cfg.auth_introspection_client_id = str(auth["introspection_client_id"])
        if auth.get("introspection_client_secret") is not None:
            cfg.auth_introspection_client_secret = str(auth["introspection_client_secret"])
        if auth.get("introspection_timeout") is not None:
            cfg.auth_introspection_timeout_seconds = int(auth["introspection_timeout"])

        gateways = raw.get("gateways") or {}
        if gateways.get("academic_url") is not None:
            cfg.academic_url = str(gateways["academic_url"])
        if gateways.get("platform_url") is not None:
            cfg.platform_url = str(gateways["platform_url"])
        if gateways.get("timeout_seconds") is not None:
            cfg.gateway_timeout_seconds = int(gateways["timeout_seconds"])

        storage = raw.get("storage") or {}
        for key in ("driver", "dir", "endpoint", "access_key", "secret_key", "region", "bucket"):
            field_name = "storage_driver" if key == "driver" else (
                "storage_dir" if key == "dir" else f"s3_{key}"
            )
            if storage.get(key) is not None:
                setattr(cfg, field_name, str(storage[key]))
        if storage.get("public_base_url") is not None:
            cfg.public_base_url = str(storage["public_base_url"])
        if storage.get("frontend_url") is not None:
            cfg.frontend_url = str(storage["frontend_url"])
        if storage.get("subdomain") is not None:
            cfg.subdomain = str(storage["subdomain"])

        uploads = raw.get("uploads") or {}
        for key in ("http_max_body_mb", "avatar_max_bytes", "chat_max_bytes",
                    "attendance_max_bytes", "material_max_upload_mb"):
            if uploads.get(key) is not None:
                setattr(cfg, key, int(uploads[key]))

        video = raw.get("video") or {}
        if video.get("max_upload_mb") is not None:
            cfg.video_max_upload_mb = int(video["max_upload_mb"])
        if video.get("hls_segment_seconds") is not None:
            cfg.video_hls_segment_seconds = int(video["hls_segment_seconds"])
        if video.get("rendition_heights") is not None:
            cfg.video_rendition_heights = str(video["rendition_heights"])
        if video.get("ffmpeg_bin") is not None:
            cfg.ffmpeg_bin = str(video["ffmpeg_bin"])
        if video.get("ffprobe_bin") is not None:
            cfg.ffprobe_bin = str(video["ffprobe_bin"])

        stt = raw.get("stt") or {}
        for key in ("provider", "model", "device", "compute_type", "model_dir", "stub_text"):
            if stt.get(key) is not None:
                setattr(cfg, f"stt_{key}", str(stt[key]))
        if stt.get("timeout_seconds") is not None:
            cfg.stt_timeout_seconds = int(stt["timeout_seconds"])
        if stt.get("max_audio_seconds") is not None:
            cfg.stt_max_audio_seconds = int(stt["max_audio_seconds"])

        voice = raw.get("voice") or {}
        if voice.get("enabled") is not None:
            cfg.voice_enabled = bool(voice["enabled"])
        if voice.get("require_consent") is not None:
            cfg.voice_require_consent = bool(voice["require_consent"])
        for key in ("max_audio_mb", "max_audio_seconds", "rate_per_minute"):
            if voice.get(key) is not None:
                setattr(cfg, f"voice_{key}", int(voice[key]))
        for key in ("match_min_score", "ambiguous_margin"):
            if voice.get(key) is not None:
                setattr(cfg, f"voice_{key}", float(voice[key]))
        if isinstance(voice.get("status_lexicon"), dict):
            cfg.voice_status_lexicon = {
                str(k): [str(x) for x in (v if isinstance(v, list) else [v])]
                for k, v in voice["status_lexicon"].items()
            }

        # Environment overrides (MEDIA_*).
        env_str = lambda key: os.getenv(key)  # noqa: E731
        if env_str("MEDIA_HTTP_HOST"):
            cfg.host = os.environ["MEDIA_HTTP_HOST"]
        if env_str("MEDIA_HTTP_PORT"):
            cfg.port = int(os.environ["MEDIA_HTTP_PORT"])
        if env_str("MEDIA_DB_STORE"):
            cfg.db_store = os.environ["MEDIA_DB_STORE"].lower()
        if env_str("MEDIA_DATABASE_URL"):
            cfg.database_url = os.environ["MEDIA_DATABASE_URL"]
        if env_str("MEDIA_JWT_SECRET"):
            cfg.jwt_secret = os.environ["MEDIA_JWT_SECRET"]
        if env_str("MEDIA_JWT_ISSUER"):
            cfg.jwt_issuer = os.environ["MEDIA_JWT_ISSUER"]
        if "MEDIA_JWT_AUDIENCE" in os.environ:
            cfg.jwt_audience = os.environ["MEDIA_JWT_AUDIENCE"]
        if env_str("MEDIA_JWT_LEEWAY_SECONDS"):
            cfg.jwt_leeway_seconds = int(os.environ["MEDIA_JWT_LEEWAY_SECONDS"])
        if "MEDIA_AUTH_INTROSPECTION_URL" in os.environ:
            cfg.auth_introspection_url = os.environ["MEDIA_AUTH_INTROSPECTION_URL"]
        if env_str("MEDIA_AUTH_INTROSPECTION_CLIENT_ID"):
            cfg.auth_introspection_client_id = os.environ["MEDIA_AUTH_INTROSPECTION_CLIENT_ID"]
        if env_str("MEDIA_AUTH_INTROSPECTION_CLIENT_SECRET"):
            cfg.auth_introspection_client_secret = os.environ["MEDIA_AUTH_INTROSPECTION_CLIENT_SECRET"]
        if env_str("MEDIA_AUTH_INTROSPECTION_TIMEOUT_SECONDS"):
            cfg.auth_introspection_timeout_seconds = int(os.environ["MEDIA_AUTH_INTROSPECTION_TIMEOUT_SECONDS"])
        if "MEDIA_ACADEMIC_URL" in os.environ:
            cfg.academic_url = os.environ["MEDIA_ACADEMIC_URL"]
        if "MEDIA_PLATFORM_URL" in os.environ:
            cfg.platform_url = os.environ["MEDIA_PLATFORM_URL"]
        if env_str("MEDIA_GATEWAY_TIMEOUT_SECONDS"):
            cfg.gateway_timeout_seconds = int(os.environ["MEDIA_GATEWAY_TIMEOUT_SECONDS"])
        if env_str("MEDIA_STORAGE_DRIVER"):
            cfg.storage_driver = os.environ["MEDIA_STORAGE_DRIVER"].lower()
        if env_str("MEDIA_STORAGE_DIR"):
            cfg.storage_dir = os.environ["MEDIA_STORAGE_DIR"]
        if env_str("MEDIA_S3_ENDPOINT"):
            cfg.s3_endpoint = os.environ["MEDIA_S3_ENDPOINT"]
        if env_str("MEDIA_S3_ACCESS_KEY"):
            cfg.s3_access_key = os.environ["MEDIA_S3_ACCESS_KEY"]
        if env_str("MEDIA_S3_SECRET_KEY"):
            cfg.s3_secret_key = os.environ["MEDIA_S3_SECRET_KEY"]
        if env_str("MEDIA_S3_REGION"):
            cfg.s3_region = os.environ["MEDIA_S3_REGION"]
        if env_str("MEDIA_S3_BUCKET"):
            cfg.s3_bucket = os.environ["MEDIA_S3_BUCKET"]
        if "MEDIA_PUBLIC_BASE_URL" in os.environ:
            cfg.public_base_url = os.environ["MEDIA_PUBLIC_BASE_URL"]
        if env_str("MEDIA_FRONTEND_URL"):
            cfg.frontend_url = os.environ["MEDIA_FRONTEND_URL"]
        if env_str("MEDIA_SUBDOMAIN"):
            cfg.subdomain = os.environ["MEDIA_SUBDOMAIN"]
        for env_key, attr in (
            ("MEDIA_HTTP_MAX_BODY_MB", "http_max_body_mb"),
            ("MEDIA_AVATAR_MAX_BYTES", "avatar_max_bytes"),
            ("MEDIA_CHAT_MAX_BYTES", "chat_max_bytes"),
            ("MEDIA_ATTENDANCE_MAX_BYTES", "attendance_max_bytes"),
            ("MEDIA_MATERIAL_MAX_UPLOAD_MB", "material_max_upload_mb"),
            ("MEDIA_VIDEO_MAX_UPLOAD_MB", "video_max_upload_mb"),
            ("MEDIA_VIDEO_HLS_SEGMENT_SECONDS", "video_hls_segment_seconds"),
            ("MEDIA_STT_TIMEOUT_SECONDS", "stt_timeout_seconds"),
            ("MEDIA_STT_MAX_AUDIO_SECONDS", "stt_max_audio_seconds"),
            ("MEDIA_VOICE_MAX_AUDIO_MB", "voice_max_audio_mb"),
            ("MEDIA_VOICE_MAX_AUDIO_SECONDS", "voice_max_audio_seconds"),
            ("MEDIA_VOICE_RATE_PER_MINUTE", "voice_rate_per_minute"),
        ):
            if env_str(env_key):
                setattr(cfg, attr, int(os.environ[env_key]))
        if env_str("MEDIA_VIDEO_RENDITION_HEIGHTS"):
            cfg.video_rendition_heights = os.environ["MEDIA_VIDEO_RENDITION_HEIGHTS"]
        if env_str("MEDIA_FFMPEG_BIN"):
            cfg.ffmpeg_bin = os.environ["MEDIA_FFMPEG_BIN"]
        if env_str("MEDIA_FFPROBE_BIN"):
            cfg.ffprobe_bin = os.environ["MEDIA_FFPROBE_BIN"]
        if env_str("MEDIA_STT_PROVIDER"):
            cfg.stt_provider = os.environ["MEDIA_STT_PROVIDER"].lower()
        if env_str("MEDIA_STT_MODEL"):
            cfg.stt_model = os.environ["MEDIA_STT_MODEL"]
        if env_str("MEDIA_STT_DEVICE"):
            cfg.stt_device = os.environ["MEDIA_STT_DEVICE"]
        if env_str("MEDIA_STT_COMPUTE_TYPE"):
            cfg.stt_compute_type = os.environ["MEDIA_STT_COMPUTE_TYPE"]
        if env_str("MEDIA_STT_MODEL_DIR"):
            cfg.stt_model_dir = os.environ["MEDIA_STT_MODEL_DIR"]
        if env_str("MEDIA_STT_STUB_TEXT"):
            cfg.stt_stub_text = os.environ["MEDIA_STT_STUB_TEXT"]
        for env_key, attr in (
            ("MEDIA_VOICE_ENABLED", "voice_enabled"),
            ("MEDIA_VOICE_REQUIRE_CONSENT", "voice_require_consent"),
        ):
            if os.getenv(env_key):
                setattr(cfg, attr, os.environ[env_key].strip().lower() in {"1", "true", "yes", "on"})
        if env_str("MEDIA_VOICE_MATCH_MIN_SCORE"):
            cfg.voice_match_min_score = float(os.environ["MEDIA_VOICE_MATCH_MIN_SCORE"])
        if env_str("MEDIA_VOICE_AMBIGUOUS_MARGIN"):
            cfg.voice_ambiguous_margin = float(os.environ["MEDIA_VOICE_AMBIGUOUS_MARGIN"])
        cfg.validate()
        return cfg

    def validate(self) -> None:
        if not self.jwt_secret.strip():
            raise ValueError("auth.jwt_secret is required")
        if self.db_store not in {"memory", "postgres"}:
            raise ValueError("database.store must be memory or postgres")
        if self.db_store == "postgres" and not self.database_url.strip():
            raise ValueError("database.url is required for postgres store")
        if self.port < 1 or self.port > 65535:
            raise ValueError("server.port must be between 1 and 65535")
        if self.jwt_leeway_seconds < 0:
            raise ValueError("auth.jwt_leeway_seconds must not be negative")
        if self.auth_introspection_url and not self.auth_introspection_url.startswith(("http://", "https://")):
            raise ValueError("auth.introspection_url must start with http:// or https://")
        if self.auth_introspection_timeout_seconds <= 0:
            raise ValueError("auth.introspection_timeout_seconds must be positive")
        if self.storage_driver not in {"memory", "fs", "s3"}:
            raise ValueError("storage.driver must be memory, fs or s3")
        if self.storage_driver == "fs" and not self.storage_dir.strip():
            raise ValueError("storage.dir is required for fs storage")
        if self.stt_provider not in {"local", "stub"}:
            raise ValueError("stt.provider must be local or stub")
        if self.stt_timeout_seconds <= 0 or self.stt_max_audio_seconds < 5:
            raise ValueError("invalid stt timeout/max audio seconds")
        for name in (
            "avatar_max_bytes", "chat_max_bytes", "attendance_max_bytes",
            "material_max_upload_mb", "video_max_upload_mb", "video_hls_segment_seconds",
            "voice_max_audio_mb", "voice_max_audio_seconds", "voice_rate_per_minute",
        ):
            if int(getattr(self, name)) <= 0:
                raise ValueError(f"{name} must be positive")
        if not (0.0 <= self.voice_match_min_score <= 1.0) or not (0.0 <= self.voice_ambiguous_margin <= 1.0):
            raise ValueError("voice score thresholds must be between 0 and 1")
        if self.gateway_timeout_seconds <= 0:
            raise ValueError("gateways.timeout_seconds must be positive")
