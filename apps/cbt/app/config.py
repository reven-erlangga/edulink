from __future__ import annotations

import os
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

import yaml


@dataclass
class Config:
    host: str = "0.0.0.0"
    port: int = 8109
    db_store: str = "memory"
    database_url: str = "postgresql://cbt:cbt@127.0.0.1:5442/edulink_cbt"
    jwt_secret: str = "dev-only-cbt-jwt-secret-change-me"
    jwt_issuer: str = "edulink"
    jwt_audience: str = ""
    jwt_leeway_seconds: int = 0
    auth_introspection_url: str = ""
    auth_introspection_client_id: str = ""
    auth_introspection_client_secret: str = ""
    auth_introspection_timeout_seconds: int = 3
    messaging_url: str = ""
    messaging_timeout_seconds: int = 3
    proctoring_enabled: bool = True
    tab_switch_detection: bool = True
    require_fullscreen: bool = False
    block_copy_paste: bool = True
    max_violations: int = 3
    event_debounce_seconds: int = 3
    proctor_arm_delay_ms: int = 1200
    heartbeat_seconds: int = 15
    submit_grace_seconds: int = 20
    counted_events: list[str] = field(default_factory=lambda: [
        "tab_hidden", "window_blur", "fullscreen_exit", "copy", "cut", "paste",
    ])

    @classmethod
    def load(cls, path: str | None = None) -> "Config":
        raw: dict[str, Any] = {}
        config_path = path or os.getenv("CBT_CONFIG_PATH", "configs/config.yaml")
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
        msg = raw.get("messaging") or {}
        if msg.get("base_url") is not None:
            cfg.messaging_url = str(msg["base_url"])
        if msg.get("timeout_seconds") is not None:
            cfg.messaging_timeout_seconds = int(msg["timeout_seconds"])
        exam = raw.get("exam") or {}
        for key in (
            "proctoring_enabled", "tab_switch_detection", "require_fullscreen",
            "block_copy_paste",
        ):
            if key in exam and exam[key] is not None:
                setattr(cfg, key, bool(exam[key]))
        for key in (
            "max_violations", "event_debounce_seconds", "proctor_arm_delay_ms",
            "heartbeat_seconds", "submit_grace_seconds",
        ):
            if key in exam and exam[key] is not None:
                setattr(cfg, key, int(exam[key]))
        if exam.get("counted_events") is not None:
            cfg.counted_events = [str(x) for x in exam["counted_events"]]

        # Environment overrides (CBT_*), short and explicit.
        if os.getenv("CBT_HTTP_HOST"):
            cfg.host = os.environ["CBT_HTTP_HOST"]
        if os.getenv("CBT_HTTP_PORT"):
            cfg.port = int(os.environ["CBT_HTTP_PORT"])
        if os.getenv("CBT_DB_STORE"):
            cfg.db_store = os.environ["CBT_DB_STORE"].lower()
        if os.getenv("CBT_DATABASE_URL"):
            cfg.database_url = os.environ["CBT_DATABASE_URL"]
        if os.getenv("CBT_JWT_SECRET"):
            cfg.jwt_secret = os.environ["CBT_JWT_SECRET"]
        if os.getenv("CBT_JWT_ISSUER"):
            cfg.jwt_issuer = os.environ["CBT_JWT_ISSUER"]
        if "CBT_JWT_AUDIENCE" in os.environ:
            cfg.jwt_audience = os.environ["CBT_JWT_AUDIENCE"]
        if os.getenv("CBT_JWT_LEEWAY_SECONDS"):
            cfg.jwt_leeway_seconds = int(os.environ["CBT_JWT_LEEWAY_SECONDS"])
        if "CBT_AUTH_INTROSPECTION_URL" in os.environ:
            cfg.auth_introspection_url = os.environ["CBT_AUTH_INTROSPECTION_URL"]
        if os.getenv("CBT_AUTH_INTROSPECTION_CLIENT_ID"):
            cfg.auth_introspection_client_id = os.environ["CBT_AUTH_INTROSPECTION_CLIENT_ID"]
        if os.getenv("CBT_AUTH_INTROSPECTION_CLIENT_SECRET"):
            cfg.auth_introspection_client_secret = os.environ["CBT_AUTH_INTROSPECTION_CLIENT_SECRET"]
        if os.getenv("CBT_AUTH_INTROSPECTION_TIMEOUT_SECONDS"):
            cfg.auth_introspection_timeout_seconds = int(os.environ["CBT_AUTH_INTROSPECTION_TIMEOUT_SECONDS"])
        if "CBT_MESSAGING_URL" in os.environ:
            cfg.messaging_url = os.environ["CBT_MESSAGING_URL"]
        if os.getenv("CBT_MESSAGING_TIMEOUT_SECONDS"):
            cfg.messaging_timeout_seconds = int(os.environ["CBT_MESSAGING_TIMEOUT_SECONDS"])
        for env_key, attr in (
            ("CBT_EXAM_PROCTORING_ENABLED", "proctoring_enabled"),
            ("CBT_EXAM_TAB_SWITCH_DETECTION", "tab_switch_detection"),
            ("CBT_EXAM_REQUIRE_FULLSCREEN", "require_fullscreen"),
            ("CBT_EXAM_BLOCK_COPY_PASTE", "block_copy_paste"),
        ):
            if os.getenv(env_key):
                setattr(cfg, attr, os.environ[env_key].strip().lower() in {"1", "true", "yes", "on"})
        for env_key, attr in (
            ("CBT_EXAM_MAX_VIOLATIONS", "max_violations"),
            ("CBT_EXAM_EVENT_DEBOUNCE_SECONDS", "event_debounce_seconds"),
            ("CBT_EXAM_PROCTOR_ARM_DELAY_MS", "proctor_arm_delay_ms"),
            ("CBT_EXAM_HEARTBEAT_SECONDS", "heartbeat_seconds"),
            ("CBT_EXAM_SUBMIT_GRACE_SECONDS", "submit_grace_seconds"),
        ):
            if os.getenv(env_key):
                setattr(cfg, attr, int(os.environ[env_key]))
        cfg.validate()
        return cfg

    def validate(self) -> None:
        if not self.jwt_secret.strip():
            raise ValueError("auth.jwt_secret is required")
        if self.db_store not in {"memory", "postgres"}:
            raise ValueError("database.store must be memory or postgres")
        if self.db_store == "postgres" and not self.database_url.strip():
            raise ValueError("database.url is required for postgres store")
        if self.jwt_leeway_seconds < 0:
            raise ValueError("auth.jwt_leeway_seconds must not be negative")
        if self.auth_introspection_url and not self.auth_introspection_url.startswith(("http://", "https://")):
            raise ValueError("auth.introspection_url must start with http:// or https://")
        if self.auth_introspection_timeout_seconds <= 0:
            raise ValueError("auth.introspection_timeout_seconds must be positive")
        if self.port < 1 or self.port > 65535:
            raise ValueError("server.port must be between 1 and 65535")
        if self.max_violations < 0:
            raise ValueError("exam.max_violations must not be negative")
        if self.event_debounce_seconds < 0 or self.proctor_arm_delay_ms < 0:
            raise ValueError("exam timing config must not be negative")
        if self.heartbeat_seconds < 1 or self.submit_grace_seconds < 0:
            raise ValueError("invalid exam heartbeat/grace config")

    def exam_defaults(self) -> dict[str, Any]:
        return {
            "proctoring_enabled": self.proctoring_enabled,
            "tab_switch_detection": self.tab_switch_detection,
            "fullscreen_required": self.require_fullscreen,
            "block_copy_paste": self.block_copy_paste,
            "max_violations": self.max_violations,
            "debounce_seconds": self.event_debounce_seconds,
            "arm_delay_ms": self.proctor_arm_delay_ms,
            "heartbeat_seconds": self.heartbeat_seconds,
            "grace_seconds": self.submit_grace_seconds,
            "counted_events": list(self.counted_events),
        }
