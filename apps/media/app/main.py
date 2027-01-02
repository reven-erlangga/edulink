from __future__ import annotations

import logging
from typing import Any

from flask import Flask, g, jsonify, request
from werkzeug.exceptions import HTTPException

from app.auth import parse_bearer, verify_token
from app.config import Config
from app.errors import ApiError, unauthorized
from app.features.speech.api import speech_bp
from app.features.speech.service import SpeechService
from app.features.speech.stt import SttEngine
from app.features.uploads.api import uploads_bp
from app.features.uploads.service import UploadService
from app.features.videos.api import videos_bp
from app.features.videos.postgres_repository import PostgresVideoRepository
from app.features.videos.repository import MemoryVideoRepository
from app.features.videos.service import VideoService
from app.integrations import RateLimiter, build_gateways
from app.storage import build_storage


def _is_public_path(path: str) -> bool:
    return path == "/healthz" or path.startswith("/media/")


def create_app(config: Config | None = None, repo: Any | None = None, storage: Any | None = None,
               academic: Any | None = None, platform: Any | None = None,
               stt_engine: Any | None = None, limiter: Any | None = None,
               processor: Any | None = None) -> Flask:
    cfg = config or Config.load()
    logging.basicConfig(level=logging.INFO)
    app = Flask(__name__)
    app.config["JSON_SORT_KEYS"] = False
    app.config["MAX_CONTENT_LENGTH"] = max(cfg.http_max_body_mb, cfg.video_max_upload_mb) * 1024 * 1024

    if repo is None:
        repo = PostgresVideoRepository(cfg.database_url) if cfg.db_store == "postgres" else MemoryVideoRepository()
    if storage is None:
        storage = build_storage(cfg)
    default_academic, default_platform = build_gateways(cfg)
    if academic is None:
        academic = default_academic
    if platform is None:
        platform = default_platform
    limiter = limiter or RateLimiter()
    stt = stt_engine or SttEngine(cfg)

    upload_service = UploadService(storage, cfg, platform)
    speech_service = SpeechService(stt, cfg, academic, platform, limiter)
    video_service = VideoService(repo, storage, cfg, academic, platform, processor)

    app.extensions["media_config"] = cfg
    app.extensions["video_repository"] = repo
    app.extensions["media_storage"] = storage
    app.extensions["upload_service"] = upload_service
    app.extensions["speech_service"] = speech_service
    app.extensions["video_service"] = video_service

    @app.before_request
    def authenticate():
        if _is_public_path(request.path):
            return None
        token = parse_bearer(request.headers.get("Authorization"))
        try:
            g.auth = verify_token(
                token, cfg.jwt_secret, issuer=cfg.jwt_issuer,
                audience=cfg.jwt_audience, leeway=cfg.jwt_leeway_seconds,
                introspection_url=cfg.auth_introspection_url,
                introspection_client_id=cfg.auth_introspection_client_id,
                introspection_client_secret=cfg.auth_introspection_client_secret,
                introspection_timeout=cfg.auth_introspection_timeout_seconds,
            )
        except ApiError:
            raise
        except Exception:
            raise unauthorized() from None
        return None

    @app.get("/healthz")
    def health():
        try:
            repo.ping()
        except Exception:
            return jsonify({"status": "error"}), 503
        try:
            ok_storage = storage.health() if hasattr(storage, "health") else True
        except Exception:
            ok_storage = False
        if not ok_storage:
            return jsonify({"status": "error"}), 503
        return jsonify({"status": "ok"})

    app.register_blueprint(uploads_bp)
    app.register_blueprint(speech_bp)
    app.register_blueprint(videos_bp)

    @app.errorhandler(ApiError)
    def handle_api_error(exc: ApiError):
        headers = getattr(exc, "headers", None) or {}
        return jsonify(exc.to_dict()), exc.status, headers

    @app.errorhandler(HTTPException)
    def handle_http_error(exc: HTTPException):
        code = "NOT_FOUND" if exc.code == 404 else (
            "PAYLOAD_TOO_LARGE" if exc.code == 413 else (
                "BAD_REQUEST" if exc.code == 400 else "ERROR"
            )
        )
        message = exc.description or exc.name
        return jsonify({"error": {"code": code, "message": message}}), exc.code or 500

    @app.errorhandler(Exception)
    def handle_unexpected(exc: Exception):
        app.logger.exception("unexpected media error: %s", exc)
        return jsonify({"error": {"code": "INTERNAL_ERROR", "message": "terjadi kesalahan internal"}}), 500

    return app
