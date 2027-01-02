from __future__ import annotations

import os
import threading
import time
from datetime import datetime, timedelta, timezone

import pytest
import requests
from flask import Flask, jsonify, request
from werkzeug.serving import make_server

from app.config import Config
from app.features.cbt.postgres_repository import PostgresCbtRepository
from app.main import create_app
from tests.helpers import (
    CLASS, ORG, SCHOOL, SUBJECT, TEACHER_ID,
    seed_refs, token_owner, token_parent, token_student1, token_student2, token_teacher, token_teacher2,
)

pytestmark = pytest.mark.skipif(not os.getenv("CBT_E2E_DATABASE_URL"), reason="CBT_E2E_DATABASE_URL not set")


def auth(token: str) -> dict[str, str]:
    return {"Authorization": f"Bearer {token}"}


class MessagingStub:
    def __init__(self) -> None:
        self.received: list[dict] = []
        app = Flask(__name__)

        @app.post("/api/v1/notifications")
        def create_notification():
            body = request.get_json(silent=True) or {}
            self.received.append({"auth": request.headers.get("Authorization"), "body": body})
            return jsonify({"id": "11111111-1111-4111-8111-111111111111", **body}), 201

        self._server = make_server("127.0.0.1", 0, app, threaded=True)
        self.url = f"http://127.0.0.1:{self._server.server_port}"
        self._thread = threading.Thread(target=self._server.serve_forever, daemon=True)
        self._thread.start()

    def close(self) -> None:
        self._server.shutdown()
        self._thread.join(timeout=2)


def free_server(app):
    server = make_server("127.0.0.1", 0, app, threaded=True)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    return server, thread, f"http://127.0.0.1:{server.server_port}"


def wait_ready(base: str) -> None:
    for _ in range(50):
        try:
            if requests.get(base + "/healthz", timeout=1).status_code == 200:
                return
        except Exception:
            pass
        time.sleep(0.05)
    raise RuntimeError("CBT service not ready")


def test_cbt_integration_with_real_postgres_and_messaging_stub():
    messaging = MessagingStub()
    cfg = Config(
        host="127.0.0.1", port=0, db_store="postgres",
        database_url=os.environ["CBT_E2E_DATABASE_URL"],
        jwt_secret="test-cbt-secret", jwt_issuer="edulink",
        messaging_url=messaging.url, messaging_timeout_seconds=2,
        max_violations=3, event_debounce_seconds=3, submit_grace_seconds=20,
    )
    repo = PostgresCbtRepository(cfg.database_url)
    repo._exec("TRUNCATE class_ref, subject_ref, teach_ref, student_ref, enroll_ref, guard_ref, exam, ques, opt, att, ans, evt CASCADE")
    seed_refs(repo)
    app = create_app(cfg, repo=repo)
    server, thread, base = free_server(app)
    try:
        wait_ready(base)
        # Capture once: token_teacher() embeds exp=int(time.time()), so a
        # second call after a second boundary yields a different JWT and
        # the messaging-auth assertion below flakes.
        teacher_token = token_teacher()
        teacher = auth(teacher_token)
        teacher2 = auth(token_teacher2())
        student = auth(token_student1())
        student2 = auth(token_student2())
        parent = auth(token_parent())
        owner = auth(token_owner())

        assert requests.get(base + "/api/v1/cbt/exams", timeout=2).status_code == 401
        assert requests.get(base + "/api/v1/cbt/config/defaults", headers=teacher, timeout=2).status_code == 200

        now = datetime.now(timezone.utc)
        create = requests.post(base + "/api/v1/cbt/exams", headers=teacher, json={
            "class_id": CLASS, "subject_id": SUBJECT, "title": "UTS E2E",
            "start_at": (now - timedelta(minutes=5)).isoformat(),
            "end_at": (now + timedelta(hours=1)).isoformat(),
            "duration_minutes": 10, "show_result": True,
            "proctoring_enabled": True, "tab_switch_detection": True,
            "fullscreen_required": True, "block_copy_paste": True, "max_violations": 2,
        }, timeout=3)
        assert create.status_code == 201, create.text
        exam_id = create.json()["id"]

        q1 = requests.post(base + f"/api/v1/cbt/exams/{exam_id}/questions", headers=teacher, json={
            "prompt": "2+2?", "points": 50,
            "options": [{"label": "3", "is_correct": False}, {"label": "4", "is_correct": True}],
        }, timeout=3).json()
        q2 = requests.post(base + f"/api/v1/cbt/exams/{exam_id}/questions", headers=teacher, json={
            "prompt": "Ibu kota?", "points": 50,
            "options": [
                {"label": "Bandung", "is_correct": False},
                {"label": "Jakarta", "is_correct": True},
                {"label": "Surabaya", "is_correct": False},
            ],
        }, timeout=3).json()
        correct1 = next(o["id"] for o in q1["options"] if o["is_correct"])
        wrong2 = next(o["id"] for o in q2["options"] if not o["is_correct"])

        pub = requests.post(base + f"/api/v1/cbt/exams/{exam_id}/publish", headers=teacher, timeout=3)
        assert pub.status_code == 200 and pub.json()["status"] == "published"
        # Integration with Messaging service: one enrolled student -> one notification POST.
        assert len(messaging.received) == 1
        notif = messaging.received[0]
        assert notif["auth"] == f"Bearer {teacher_token}"
        assert notif["body"]["category"] == "exam"
        assert notif["body"]["link"] == f"/exams/{exam_id}"
        assert notif["body"]["user_id"] == "55555555-5555-4555-8555-555555555555"

        assert requests.post(base + f"/api/v1/cbt/exams/{exam_id}/attempts", headers=student2, timeout=3).status_code == 403
        mine_parent = requests.get(base + "/api/v1/cbt/my-exams?student_id=66666666-6666-4666-8666-666666666661", headers=parent, timeout=3)
        assert mine_parent.status_code == 200 and mine_parent.json()[0]["can_start"] is False

        started = requests.post(base + f"/api/v1/cbt/exams/{exam_id}/attempts", headers=student, timeout=3)
        assert started.status_code == 201, started.text
        attempt_id = started.json()["id"]
        assert started.json()["status"] == "in_progress"
        assert all(q["correct_option_id"] is None for q in started.json()["questions"])

        save1 = requests.post(base + f"/api/v1/cbt/attempts/{attempt_id}/answers", headers=student,
                              json={"question_id": q1["id"], "option_id": correct1}, timeout=3)
        assert save1.json()["saved"] is True and save1.json()["answered_count"] == 1
        requests.post(base + f"/api/v1/cbt/attempts/{attempt_id}/answers", headers=student,
                      json={"question_id": q2["id"], "option_id": wrong2}, timeout=3)

        e1 = requests.post(base + f"/api/v1/cbt/attempts/{attempt_id}/events", headers=student,
                           json={"event_type": "tab_hidden"}, timeout=3)
        assert e1.json()["counted"] is True and e1.json()["violation_count"] == 1
        e2 = requests.post(base + f"/api/v1/cbt/attempts/{attempt_id}/events", headers=student,
                           json={"event_type": "window_blur"}, timeout=3)
        assert e2.json()["counted"] is False
        # Backdate events in Postgres beyond debounce, then trigger second counted violation.
        repo._exec("UPDATE evt SET occurred_at = now() - interval '15 seconds' WHERE attempt_id=%s::uuid", (attempt_id,))
        e3 = requests.post(base + f"/api/v1/cbt/attempts/{attempt_id}/events", headers=student,
                           json={"event_type": "window_blur"}, timeout=3)
        assert e3.json()["counted"] is True and e3.json()["auto_submitted"] is True
        assert e3.json()["status"] == "auto_submitted"

        st = requests.get(base + f"/api/v1/cbt/attempts/{attempt_id}/status", headers=student, timeout=3).json()
        assert st["status"] == "auto_submitted" and st["score"] == 50.0 and st["max_score"] == 100.0
        assert st["submit_reason"] == "violation_limit"
        # Verify persisted in Postgres
        row = repo._one("SELECT status, score, violation_count FROM att WHERE id=%s::uuid", (attempt_id,))
        assert row["status"] == "auto_submitted" and float(row["score"]) == 50.0 and row["violation_count"] == 2
        assert repo._one("SELECT count(*) AS c FROM evt WHERE attempt_id=%s::uuid", (attempt_id,))["c"] == 3
        assert repo._one("SELECT count(*) AS c FROM ans WHERE attempt_id=%s::uuid", (attempt_id,))["c"] == 2

        mon = requests.get(base + f"/api/v1/cbt/exams/{exam_id}/attempts", headers=teacher, timeout=3)
        assert mon.status_code == 200, mon.text
        ma = mon.json()[0]
        assert ma["attempt_id"] == attempt_id and ma["status"] == "auto_submitted"
        assert ma["violation_count"] == 2 and ma["counted_event_count"] == 2 and ma["event_count"] == 3
        assert requests.get(base + f"/api/v1/cbt/exams/{exam_id}/attempts", headers=teacher2, timeout=3).status_code == 403
        evs = requests.get(base + f"/api/v1/cbt/attempts/{attempt_id}/events", headers=teacher, timeout=3).json()
        assert {e["event_type"] for e in evs} == {"tab_hidden", "window_blur"}

        # Second exam expiry -> auto_submitted time_expired; close; draft delete
        now = datetime.now(timezone.utc)
        exam2 = requests.post(base + "/api/v1/cbt/exams", headers=teacher, json={
            "class_id": CLASS, "title": "Kuis Expired",
            "start_at": (now - timedelta(minutes=5)).isoformat(),
            "end_at": (now + timedelta(hours=1)).isoformat(), "duration_minutes": 5,
        }, timeout=3).json()["id"]
        requests.post(base + f"/api/v1/cbt/exams/{exam2}/questions", headers=teacher, json={
            "prompt": "1+1?", "points": 10,
            "options": [{"label": "2", "is_correct": True}, {"label": "3", "is_correct": False}],
        }, timeout=3)
        requests.post(base + f"/api/v1/cbt/exams/{exam2}/publish", headers=teacher, timeout=3)
        att2 = requests.post(base + f"/api/v1/cbt/exams/{exam2}/attempts", headers=student, timeout=3).json()["id"]
        repo._exec("UPDATE att SET expires_at = now() - interval '1 hour' WHERE id=%s::uuid", (att2,))
        st2 = requests.get(base + f"/api/v1/cbt/attempts/{att2}/status", headers=student, timeout=3).json()
        assert st2["status"] == "auto_submitted" and st2["submit_reason"] == "time_expired" and st2["score"] == 0.0
        closed = requests.post(base + f"/api/v1/cbt/exams/{exam2}/close", headers=teacher, timeout=3)
        assert closed.json()["status"] == "closed"
        assert requests.get(base + f"/api/v1/cbt/my-exams/{exam2}", headers=student, timeout=3).json()["phase"] == "closed"
        draft = requests.post(base + "/api/v1/cbt/exams", headers=teacher, json={
            "class_id": CLASS, "title": "Draft",
            "start_at": (now + timedelta(minutes=5)).isoformat(),
            "end_at": (now + timedelta(hours=1)).isoformat(), "duration_minutes": 5,
        }, timeout=3).json()["id"]
        assert requests.delete(base + f"/api/v1/cbt/exams/{draft}", headers=owner, timeout=3).status_code == 200
        assert requests.get(base + "/api/v1/cbt/exams", headers=owner, timeout=3).status_code == 200
    finally:
        server.shutdown()
        thread.join(timeout=2)
        messaging.close()
        repo.close()
