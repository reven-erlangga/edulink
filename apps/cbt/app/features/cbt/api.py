from __future__ import annotations

from flask import Blueprint, current_app, g, jsonify, request

from app.errors import validation

cbt_bp = Blueprint("cbt", __name__, url_prefix="/api/v1/cbt")


def _svc():
    return current_app.extensions["cbt_service"]


def _body() -> dict:
    data = request.get_json(silent=True)
    if not isinstance(data, dict):
        raise validation("body JSON tidak valid")
    return data


def _optional_body() -> dict:
    if not request.data:
        return {}
    return _body()


@cbt_bp.get("/config/defaults")
def exam_config_defaults():
    return jsonify(_svc().exam_config_defaults(g.auth, request.args.get("school_id")))


@cbt_bp.get("/exams")
def list_exams():
    return jsonify(_svc().list_exams(g.auth, request.args.get("class_id")))


@cbt_bp.post("/exams")
def create_exam():
    return jsonify(_svc().create_exam(g.auth, _body())), 201


@cbt_bp.get("/exams/<exam_id>")
def exam_detail(exam_id: str):
    return jsonify(_svc().exam_detail(g.auth, exam_id))


@cbt_bp.delete("/exams/<exam_id>")
def delete_exam(exam_id: str):
    return jsonify(_svc().delete_exam(g.auth, exam_id))


@cbt_bp.post("/exams/<exam_id>/questions")
def add_exam_question(exam_id: str):
    return jsonify(_svc().add_question(g.auth, exam_id, _body())), 201


@cbt_bp.delete("/questions/<question_id>")
def delete_exam_question(question_id: str):
    return jsonify(_svc().delete_question(g.auth, question_id))


@cbt_bp.post("/exams/<exam_id>/publish")
def publish_exam(exam_id: str):
    return jsonify(_svc().publish_exam(g.auth, exam_id))


@cbt_bp.post("/exams/<exam_id>/close")
def close_exam(exam_id: str):
    return jsonify(_svc().close_exam(g.auth, exam_id))


@cbt_bp.get("/exams/<exam_id>/attempts")
def exam_attempts(exam_id: str):
    return jsonify(_svc().exam_attempts(g.auth, exam_id))


@cbt_bp.get("/attempts/<attempt_id>/events")
def exam_attempt_events(attempt_id: str):
    return jsonify(_svc().exam_attempt_events(g.auth, attempt_id))


@cbt_bp.get("/my-exams")
def my_exams():
    return jsonify(_svc().my_exams(g.auth, request.args.get("student_id")))


@cbt_bp.get("/my-exams/<exam_id>")
def my_exam(exam_id: str):
    return jsonify(_svc().my_exam(g.auth, exam_id, request.args.get("student_id")))


@cbt_bp.post("/exams/<exam_id>/attempts")
def start_exam_attempt(exam_id: str):
    return jsonify(_svc().start_exam_attempt(g.auth, exam_id)), 201


@cbt_bp.get("/attempts/<attempt_id>")
def exam_attempt(attempt_id: str):
    return jsonify(_svc().exam_attempt(g.auth, attempt_id))


@cbt_bp.get("/attempts/<attempt_id>/status")
def exam_attempt_status(attempt_id: str):
    return jsonify(_svc().exam_attempt_status(g.auth, attempt_id))


@cbt_bp.post("/attempts/<attempt_id>/answers")
def save_exam_answer(attempt_id: str):
    data = _body()
    return jsonify(_svc().save_answer(g.auth, attempt_id, data.get("question_id"), data.get("option_id")))


@cbt_bp.post("/attempts/<attempt_id>/submit")
def submit_exam_attempt(attempt_id: str):
    return jsonify(_svc().submit_attempt(g.auth, attempt_id))


@cbt_bp.post("/attempts/<attempt_id>/events")
def record_exam_proctor_event(attempt_id: str):
    return jsonify(_svc().record_proctor_event(g.auth, attempt_id, _body()))
