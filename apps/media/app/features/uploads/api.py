from __future__ import annotations

from flask import Blueprint, current_app, g, jsonify, request

from app.errors import validation
from app.features.uploads.domain import is_public_key
from app.streaming import stream_stored_object

uploads_bp = Blueprint("uploads", __name__)


def _service():
    return current_app.extensions["upload_service"]


def _json_body() -> dict:
    data = request.get_json(silent=True)
    if not isinstance(data, dict):
        raise validation("Body JSON tidak valid")
    return data


def _base_url() -> str:
    cfg = current_app.extensions["media_config"]
    return cfg.public_base_url.rstrip("/") if cfg.public_base_url else request.host_url.rstrip("/")


@uploads_bp.post("/uploads/avatar")
def upload_avatar():
    return jsonify(_service().upload_avatar(g.auth, _json_body(), _base_url()))


@uploads_bp.post("/uploads/logo")
def upload_logo():
    return jsonify(_service().upload_logo(g.auth, _json_body(), _base_url()))


@uploads_bp.post("/uploads/chat")
def upload_chat():
    return jsonify(_service().upload_chat(g.auth, _json_body(), _base_url()))


@uploads_bp.post("/uploads/attendance")
def upload_attendance():
    return jsonify(_service().upload_attendance(g.auth, _json_body(), _base_url()))


@uploads_bp.post("/uploads/material")
def upload_material():
    file_storage = request.files.get("file")
    return jsonify(_service().upload_material(g.auth, file_storage, _base_url()))


@uploads_bp.get("/media/object/<path:key>")
def stream_object(key: str):
    if not is_public_key(key):
        from app.errors import not_found

        raise not_found("Objek tidak ditemukan")
    svc = _service()
    meta = svc.object_meta(key)
    content_type = meta.get("mime") or "application/octet-stream"
    return stream_stored_object(
        svc.storage, key, content_type, "public, max-age=86400", request.headers.get("Range"),
    )
