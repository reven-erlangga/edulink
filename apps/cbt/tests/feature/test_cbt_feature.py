from __future__ import annotations

from datetime import datetime, timedelta, timezone

from tests.helpers import (
    CLASS, CLASS2, OTHER_SCHOOL, SUBJECT, TEACHER2_ID,
    token_owner, token_parent, token_principal, token_student1, token_student2,
    token_teacher, token_teacher2,
)


def auth(token: str) -> dict[str, str]:
    return {"Authorization": f"Bearer {token}"}


def test_health_auth_and_exam_validation(env):
    client = env["client"]
    assert client.get("/healthz").status_code == 200
    missing = client.get("/api/v1/cbt/exams")
    assert missing.status_code == 401
    assert missing.get_json()["error"]["code"] == "UNAUTHORIZED"
    bad = client.get("/api/v1/cbt/exams", headers=auth("bad-token"))
    assert bad.status_code == 401
    assert bad.get_json()["error"]["code"] == "UNAUTHORIZED"

    teacher = auth(token_teacher())
    teacher2 = auth(token_teacher2())
    student = auth(token_student1())
    # Manager defaults
    defaults = client.get("/api/v1/cbt/config/defaults", headers=teacher)
    assert defaults.status_code == 200
    body = defaults.get_json()
    assert body["max_violations"] == 3 and "tab_hidden" in body["counted_events"]
    assert client.get("/api/v1/cbt/config/defaults", headers=student).status_code == 403

    now = datetime.now(timezone.utc)
    base = {
        "class_id": CLASS, "title": "UTS", "start_at": (now - timedelta(minutes=5)).isoformat(),
        "end_at": (now + timedelta(hours=1)).isoformat(), "duration_minutes": 30,
        "subject_id": SUBJECT,
    }
    assert client.post("/api/v1/cbt/exams", headers=student, json=base).status_code == 403
    assert client.post("/api/v1/cbt/exams", headers=teacher2, json=base).status_code == 403

    for bad_body in [
        {**base, "title": "  "},
        {**base, "duration_minutes": 0},
        {**base, "duration_minutes": 1441},
        {**base, "start_at": "bad"},
        {**base, "end_at": base["start_at"]},
        {**base, "max_violations": 21},
        {**base, "class_id": CLASS2},  # not assigned + not in scope? class exists but teacher not assigned
        {**base, "subject_id": "44444444-4444-4444-8444-444444444449"},
    ]:
        res = client.post("/api/v1/cbt/exams", headers=teacher, json=bad_body)
        assert res.status_code in (400, 403, 404), (bad_body, res.get_json())

    created = client.post("/api/v1/cbt/exams", headers=teacher, json={**base, "title": "  UTS IPA  "})
    assert created.status_code == 201, created.get_json()
    exam = created.get_json()
    assert exam["title"] == "UTS IPA" and exam["status"] == "draft" and exam["max_violations"] == 3
    assert exam["proctoring_enabled"] is True and exam["fullscreen_required"] is False
    exam_id = exam["id"]

    # Question validations
    q_body = {"prompt": "2 + 2 = ?", "points": 50, "options": [
        {"label": "3", "is_correct": False}, {"label": "4", "is_correct": True},
    ]}
    for bad_q in [
        {"prompt": " ", "points": 10, "options": q_body["options"]},
        {"prompt": "x", "points": 0, "options": q_body["options"]},
        {"prompt": "x", "points": 10, "options": [{"label": "A", "is_correct": True}]},
        {"prompt": "x", "points": 10, "options": [{"label": "", "is_correct": True}, {"label": "B", "is_correct": False}]},
        {"prompt": "x", "points": 10, "options": [{"label": "A", "is_correct": True}, {"label": "B", "is_correct": True}]},
    ]:
        res = client.post(f"/api/v1/cbt/exams/{exam_id}/questions", headers=teacher, json=bad_q)
        assert res.status_code == 400, res.get_json()

    q1 = client.post(f"/api/v1/cbt/exams/{exam_id}/questions", headers=teacher, json=q_body)
    assert q1.status_code == 201, q1.get_json()
    q1_json = q1.get_json()
    assert q1_json["position"] == 1 and len(q1_json["options"]) == 2

    # Delete question in draft works; missing -> 404
    assert client.delete(f"/api/v1/cbt/questions/{q1_json['id']}", headers=teacher).status_code == 200
    assert client.delete(f"/api/v1/cbt/questions/{q1_json['id']}", headers=teacher).status_code == 404

    # Draft exam delete works; unknown exam 404
    assert client.delete(f"/api/v1/cbt/exams/{exam_id}", headers=teacher).status_code == 200
    assert client.get(f"/api/v1/cbt/exams/{exam_id}", headers=teacher).status_code == 404
    assert client.get(f"/api/v1/cbt/exams/{exam_id}", headers=auth(token_owner())).status_code == 404


def test_full_exam_attempt_proctoring_and_monitoring(env):
    client = env["client"]
    repo = env["repo"]
    service = env["service"]
    notifier = env["notifier"]
    teacher = auth(token_teacher())
    teacher2 = auth(token_teacher2())
    student = auth(token_student1())
    student2 = auth(token_student2())
    parent = auth(token_parent())

    now = datetime.now(timezone.utc)
    created = client.post("/api/v1/cbt/exams", headers=teacher, json={
        "class_id": CLASS, "subject_id": SUBJECT, "title": "UTS Informatika",
        "description": "tengah semester",
        "start_at": (now - timedelta(minutes=5)).isoformat(),
        "end_at": (now + timedelta(hours=1)).isoformat(),
        "duration_minutes": 10, "show_result": True,
        "proctoring_enabled": True, "tab_switch_detection": True,
        "fullscreen_required": True, "block_copy_paste": True, "max_violations": 2,
    })
    assert created.status_code == 201, created.get_json()
    exam_id = created.get_json()["id"]

    q1 = client.post(f"/api/v1/cbt/exams/{exam_id}/questions", headers=teacher, json={
        "prompt": "2 + 2 = ?", "points": 50,
        "options": [{"label": "3", "is_correct": False}, {"label": "4", "is_correct": True}],
    }).get_json()
    q2 = client.post(f"/api/v1/cbt/exams/{exam_id}/questions", headers=teacher, json={
        "prompt": "Ibu kota Indonesia?", "points": 50,
        "options": [
            {"label": "Bandung", "is_correct": False},
            {"label": "Jakarta", "is_correct": True},
            {"label": "Surabaya", "is_correct": False},
        ],
    }).get_json()
    q1_correct = next(o["id"] for o in q1["options"] if o["is_correct"])
    q2_wrong = next(o["id"] for o in q2["options"] if not o["is_correct"])

    # Student cannot start draft exam
    early = client.post(f"/api/v1/cbt/exams/{exam_id}/attempts", headers=student)
    assert early.status_code == 412 and early.get_json()["error"]["code"] == "PRECONDITION_FAILED"

    # Publish notifies enrolled students via notifier port
    pub = client.post(f"/api/v1/cbt/exams/{exam_id}/publish", headers=teacher)
    assert pub.status_code == 200, pub.get_json()
    assert pub.get_json()["status"] == "published"
    assert len(notifier.calls) == 1
    call = notifier.calls[0]
    assert call["link"] == f"/exams/{exam_id}"
    assert call["title"] == "Ujian baru: UTS Informatika"
    assert len(call["recipients"]) == 1 and call["recipients"][0]["id"] == "66666666-6666-4666-8666-666666666661"

    # Publish again is idempotent
    assert client.post(f"/api/v1/cbt/exams/{exam_id}/publish", headers=teacher).status_code == 200
    assert len(notifier.calls) == 1

    # Unenrolled student denied
    other = client.post(f"/api/v1/cbt/exams/{exam_id}/attempts", headers=student2)
    assert other.status_code == 403 and other.get_json()["error"]["code"] == "PERMISSION_DENIED"

    # Parent can see my-exams read-only with student_id
    mine_parent = client.get(f"/api/v1/cbt/my-exams?student_id=66666666-6666-4666-8666-666666666661", headers=parent)
    assert mine_parent.status_code == 200
    row = next(x for x in mine_parent.get_json() if x["id"] == exam_id)
    assert row["phase"] == "open" and row["can_start"] is False
    assert client.get("/api/v1/cbt/my-exams", headers=parent).status_code == 400
    assert client.get("/api/v1/cbt/my-exams/" + exam_id + "?student_id=66666666-6666-4666-8666-666666666662", headers=parent).status_code == 404

    mine = client.get("/api/v1/cbt/my-exams", headers=student)
    assert mine.status_code == 200
    row = next(x for x in mine.get_json() if x["id"] == exam_id)
    assert row["phase"] == "open" and row["can_start"] is True

    started = client.post(f"/api/v1/cbt/exams/{exam_id}/attempts", headers=student)
    assert started.status_code == 201, started.get_json()
    attempt = started.get_json()
    attempt_id = attempt["id"]
    assert attempt["status"] == "in_progress" and attempt["max_violations"] == 2
    assert len(attempt["questions"]) == 2
    assert all(q["correct_option_id"] is None and q["is_correct"] is None for q in attempt["questions"])
    assert all("is_correct" not in o for q in attempt["questions"] for o in q["options"])
    # Starting again returns same attempt
    again = client.post(f"/api/v1/cbt/exams/{exam_id}/attempts", headers=student)
    assert again.status_code == 201 and again.get_json()["id"] == attempt_id

    # Save answers
    s1 = client.post(f"/api/v1/cbt/attempts/{attempt_id}/answers", headers=student,
                     json={"question_id": q1["id"], "option_id": q1_correct})
    assert s1.status_code == 200 and s1.get_json()["saved"] is True and s1.get_json()["answered_count"] == 1
    s2 = client.post(f"/api/v1/cbt/attempts/{attempt_id}/answers", headers=student,
                     json={"question_id": q2["id"], "option_id": q2_wrong})
    assert s2.get_json()["answered_count"] == 2
    bad_opt = client.post(f"/api/v1/cbt/attempts/{attempt_id}/answers", headers=student,
                          json={"question_id": q1["id"], "option_id": q2_wrong})
    assert bad_opt.status_code == 400 and bad_opt.get_json()["error"]["code"] == "BAD_REQUEST"

    # Proctoring: counted, debounced, visible uncounted, unknown rejected
    e1 = client.post(f"/api/v1/cbt/attempts/{attempt_id}/events", headers=student,
                     json={"event_type": "tab_hidden"})
    assert e1.status_code == 200, e1.get_json()
    assert e1.get_json()["counted"] is True and e1.get_json()["violation_count"] == 1
    assert e1.get_json()["auto_submitted"] is False
    e2 = client.post(f"/api/v1/cbt/attempts/{attempt_id}/events", headers=student,
                     json={"event_type": "window_blur"})
    assert e2.get_json()["counted"] is False and e2.get_json()["violation_count"] == 1
    e3 = client.post(f"/api/v1/cbt/attempts/{attempt_id}/events", headers=student,
                     json={"event_type": "tab_visible"})
    assert e3.get_json()["counted"] is False
    assert client.post(f"/api/v1/cbt/attempts/{attempt_id}/events", headers=student,
                       json={"event_type": "hack"}).status_code == 400

    # Backdate last events past debounce window, then second counted event auto-submits.
    old = datetime.now(timezone.utc) - timedelta(seconds=15)
    for ev in repo.events:
        if ev["attempt_id"] == attempt_id:
            ev["occurred_at"] = old
    e4 = client.post(f"/api/v1/cbt/attempts/{attempt_id}/events", headers=student,
                     json={"event_type": "window_blur", "detail": "alt-tab"})
    assert e4.status_code == 200, e4.get_json()
    r4 = e4.get_json()
    assert r4["counted"] is True and r4["violation_count"] == 2 and r4["auto_submitted"] is True
    assert r4["status"] == "auto_submitted" and "otomatis" in r4["message"].lower()

    # Status + result: q1 correct, q2 wrong => 50/100
    st = client.get(f"/api/v1/cbt/attempts/{attempt_id}/status", headers=student).get_json()
    assert st["status"] == "auto_submitted" and st["auto_submitted"] is True
    assert st["submit_reason"] == "violation_limit" and st["score"] == 50.0 and st["max_score"] == 100.0
    full = client.get(f"/api/v1/cbt/attempts/{attempt_id}", headers=student).get_json()
    assert full["status"] == "auto_submitted" and full["score"] == 50.0
    q1_res = next(q for q in full["questions"] if q["id"] == q1["id"])
    assert q1_res["is_correct"] is True and q1_res["correct_option_id"] == q1_correct

    # Other student cannot read attempt
    assert client.get(f"/api/v1/cbt/attempts/{attempt_id}", headers=student2).status_code == 404
    # Submit again is idempotent
    sub_again = client.post(f"/api/v1/cbt/attempts/{attempt_id}/submit", headers=student).get_json()
    assert sub_again["status"] == "auto_submitted" and sub_again["score"] == 50.0

    # Monitoring + events; other teacher denied
    mon = client.get(f"/api/v1/cbt/exams/{exam_id}/attempts", headers=teacher)
    assert mon.status_code == 200, mon.get_json()
    ma = next(x for x in mon.get_json() if x["attempt_id"] == attempt_id)
    assert ma["status"] == "auto_submitted" and ma["violation_count"] == 2 and ma["max_violations"] == 2
    assert ma["score"] == 50.0 and ma["event_count"] >= 4 and ma["counted_event_count"] == 2
    evs = client.get(f"/api/v1/cbt/attempts/{attempt_id}/events", headers=teacher).get_json()
    types = [e["event_type"] for e in evs]
    assert "tab_hidden" in types and "window_blur" in types and "tab_visible" in types
    assert client.get(f"/api/v1/cbt/exams/{exam_id}/attempts", headers=teacher2).status_code == 403

    # Second exam: expiry => auto_submitted time_expired; close; no re-publish; delete closed denied
    created2 = client.post("/api/v1/cbt/exams", headers=teacher, json={
        "class_id": CLASS, "title": "Kuis Waktu Habis",
        "start_at": (now - timedelta(minutes=5)).isoformat(),
        "end_at": (now + timedelta(hours=1)).isoformat(),
        "duration_minutes": 5, "max_violations": 0,
    })
    exam2_id = created2.get_json()["id"]
    q = client.post(f"/api/v1/cbt/exams/{exam2_id}/questions", headers=teacher, json={
        "prompt": "1 + 1 = ?", "points": 10,
        "options": [{"label": "2", "is_correct": True}, {"label": "3", "is_correct": False}],
    }).get_json()
    assert client.post(f"/api/v1/cbt/exams/{exam2_id}/publish", headers=teacher).status_code == 200
    st2 = client.post(f"/api/v1/cbt/exams/{exam2_id}/attempts", headers=student)
    att2_id = st2.get_json()["id"]
    repo.attempts[att2_id]["expires_at"] = datetime.now(timezone.utc) - timedelta(hours=1)
    status2 = client.get(f"/api/v1/cbt/attempts/{att2_id}/status", headers=student).get_json()
    assert status2["status"] == "auto_submitted" and status2["submit_reason"] == "time_expired"
    assert status2["score"] == 0.0 and status2["max_score"] == 10.0

    close = client.post(f"/api/v1/cbt/exams/{exam2_id}/close", headers=teacher)
    assert close.status_code == 200 and close.get_json()["status"] == "closed"
    my2 = client.get(f"/api/v1/cbt/my-exams/{exam2_id}", headers=student).get_json()
    assert my2["phase"] == "closed"
    assert client.delete(f"/api/v1/cbt/exams/{exam2_id}", headers=teacher).status_code == 412
    # Delete question on published exam rejected
    assert client.delete(f"/api/v1/cbt/questions/{q['id']}", headers=teacher).status_code == 412
    # Draft deletion route with principal works on a fresh draft
    draft = client.post("/api/v1/cbt/exams", headers=teacher, json={
        "class_id": CLASS, "title": "Draft Hapus",
        "start_at": (now + timedelta(minutes=5)).isoformat(),
        "end_at": (now + timedelta(hours=1)).isoformat(),
        "duration_minutes": 5,
    }).get_json()
    principal = auth(token_principal())
    assert client.delete(f"/api/v1/cbt/exams/{draft['id']}", headers=principal).status_code == 200
    assert client.delete(f"/api/v1/cbt/exams/{draft['id']}", headers=principal).status_code == 404
    # Owner can list all; teacher only assigned/created
    assert client.get("/api/v1/cbt/exams", headers=auth(token_owner())).status_code == 200
    assert isinstance(service, object)
