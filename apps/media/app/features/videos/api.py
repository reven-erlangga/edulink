from __future__ import annotations

from flask import Blueprint, current_app, g, jsonify, request

from app.errors import validation
from app.streaming import stream_stored_object

videos_bp = Blueprint("videos", __name__)


def _service():
    return current_app.extensions["video_service"]


def _base_url() -> str:
    cfg = current_app.extensions["media_config"]
    return cfg.public_base_url.rstrip("/") if cfg.public_base_url else request.host_url.rstrip("/")


def _truthy(raw: str | None) -> bool:
    return str(raw or "").strip().lower() in {"1", "true", "yes", "on"}


@videos_bp.post("/videos")
def upload_video():
    form = request.form
    class_id = str(form.get("classId") or form.get("class_id") or "").strip()
    subject_id = str(form.get("subjectId") or form.get("subject_id") or "").strip() or None
    title = str(form.get("title") or "")
    description = str(form.get("description") or "")
    upload = request.files.get("file") or request.files.get("video")
    payload, status = _service().upload(
        g.auth, class_id=class_id, subject_id=subject_id, title=title,
        description=description, file_storage=upload, base_url=_base_url(),
        wait=_truthy(request.args.get("wait")),
    )
    return jsonify(payload), status


@videos_bp.post("/videos/<video_id>/retry")
def retry_video(video_id: str):
    payload, status = _service().retry(
        g.auth, video_id, _base_url(), wait=_truthy(request.args.get("wait")),
    )
    return jsonify(payload), status


@videos_bp.get("/api/v1/media/videos")
def list_videos():
    return jsonify(_service().list_videos(g.auth, request.args.get("class_id"), _base_url()))


@videos_bp.get("/api/v1/media/videos/<video_id>")
def get_video(video_id: str):
    return jsonify(_service().get_video(g.auth, video_id, _base_url()))


@videos_bp.put("/api/v1/media/videos/<video_id>")
@videos_bp.patch("/api/v1/media/videos/<video_id>")
def update_video(video_id: str):
    data = request.get_json(silent=True)
    if not isinstance(data, dict):
        raise validation("body JSON tidak valid")
    return jsonify(_service().update_video(g.auth, video_id, data, _base_url()))


@videos_bp.delete("/api/v1/media/videos/<video_id>")
def delete_video(video_id: str):
    _service().delete_video(g.auth, video_id)
    return jsonify({"ok": True})


@videos_bp.get("/media/t/<subdomain>/videos/<video_id>/meta")
def video_meta(subdomain: str, video_id: str):
    return jsonify(_service().meta(subdomain, video_id, _base_url()))


def _serve_asset(subdomain: str, video_id: str, asset: str):
    svc = _service()
    info = svc.stream_asset(subdomain, video_id, asset)
    return stream_stored_object(
        svc.storage, info["key"], info["content_type"], info["cache_control"],
        request.headers.get("Range"),
    )


@videos_bp.get("/media/t/<subdomain>/videos/<video_id>")
def stream_video_root(subdomain: str, video_id: str):
    return _serve_asset(subdomain, video_id, "")


@videos_bp.get("/media/t/<subdomain>/videos/<video_id>/<path:asset>")
def stream_video_asset(subdomain: str, video_id: str, asset: str):
    return _serve_asset(subdomain, video_id, asset)
