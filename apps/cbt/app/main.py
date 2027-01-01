from __future__ import annotations

import logging
from typing import Any

from flask import Flask, g, jsonify, request
from werkzeug.exceptions import HTTPException

from app.auth import parse_bearer, verify_token
from app.config import Config
from app.errors import ApiError, unauthorized
from app.features.cbt.api import cbt_bp
from app.features.cbt.postgres_repository import PostgresCbtRepository
from app.features.cbt.repository import MemoryCbtRepository
from app.features.cbt.service import CbtService
from app.integrations import MessagingNotifier


def create_app(config: Config | None = None, repo: Any | None = None, notifier: Any | None = None) -> Flask:
    cfg = config or Config.load()
    logging.basicConfig(level=logging.INFO)
    app = Flask(__name__)
    app.config["JSON_SORT_KEYS"] = False
    if repo is None:
        repo = PostgresCbtRepository(cfg.database_url) if cfg.db_store == "postgres" else MemoryCbtRepository()
    if notifier is None and cfg.messaging_url:
        notifier = MessagingNotifier(cfg.messaging_url, cfg.messaging_timeout_seconds)
    service = CbtService(repo, cfg, notifier)
    app.extensions["cbt_service"] = service
    app.extensions["cbt_repo"] = repo
    app.extensions["cbt_config"] = cfg

    @app.before_request
    def authenticate():
        if request.path == "/healthz":
            return None
        if not request.path.startswith("/api/"):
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
            service.repo.ping()
        except Exception:
            return jsonify({"status": "error"}), 503
        return jsonify({"status": "ok"})

    app.register_blueprint(cbt_bp)

    @app.errorhandler(ApiError)
    def handle_api_error(exc: ApiError):
        return jsonify(exc.to_dict()), exc.status

    @app.errorhandler(HTTPException)
    def handle_http_error(exc: HTTPException):
        code = "NOT_FOUND" if exc.code == 404 else "BAD_REQUEST" if exc.code == 400 else "ERROR"
        return jsonify({"error": {"code": code, "message": exc.description or exc.name}}), exc.code or 500

    @app.errorhandler(Exception)
    def handle_unexpected(exc: Exception):
        app.logger.exception("unexpected CBT error: %s", exc)
        return jsonify({"error": {"code": "INTERNAL_ERROR", "message": "terjadi kesalahan internal"}}), 500

    return app
