from __future__ import annotations

import os
import uuid
from datetime import datetime, timedelta, timezone

import pytest

from app.features.cbt.postgres_repository import PostgresCbtRepository
from tests.helpers import CLASS, CLASS2, ORG, SCHOOL, STUDENT_ID1, STUDENT_ID2, STUDENT_USER1, SUBJECT, TEACHER_ID

pytestmark = pytest.mark.skipif(not os.getenv("CBT_E2E_DATABASE_URL"), reason="CBT_E2E_DATABASE_URL not set")


def repo():
    r = PostgresCbtRepository(os.environ["CBT_E2E_DATABASE_URL"])
    r._exec("TRUNCATE class_ref, subject_ref, teach_ref, student_ref, enroll_ref, guard_ref, exam, ques, opt, att, ans, evt CASCADE")
    return r


def test_postgres_repository_exam_questions_attempts_events():
    r = repo()
    try:
        r.ping()
        r.upsert_class(ORG, CLASS, SCHOOL, "7A")
        r.upsert_class(ORG, CLASS2, SCHOOL, "7B")
        r.upsert_subject(ORG, SUBJECT, "IPA")
        r.upsert_teach(CLASS, TEACHER_ID)
        r.upsert_student(ORG, STUDENT_ID1, SCHOOL, STUDENT_USER1, "Siswa Satu", "NIS1")
        r.upsert_student(ORG, STUDENT_ID2, SCHOOL, None, "Siswa Dua", "NIS2")
        r.upsert_enroll(ORG, str(uuid.uuid4()), CLASS, STUDENT_ID1, "active")
        r.upsert_guard(ORG, STUDENT_ID1, "55555555-5555-4555-8555-555555555557")

        assert r.get_class(CLASS)["name"] == "7A"
        assert r.teacher_assigned(CLASS, TEACHER_ID)
        assert not r.teacher_assigned(CLASS2, TEACHER_ID)
        assert r.subject_exists(ORG, SUBJECT)
        assert r.get_student_by_user(ORG, STUDENT_USER1)["full_name"] == "Siswa Satu"
        assert r.student_for_parent(ORG, STUDENT_ID1, "55555555-5555-4555-8555-555555555557") is not None
        assert r.enrollment_active(STUDENT_ID1, CLASS)
        assert len(r.list_enrolled_students(ORG, CLASS)) == 1

        now = datetime.now(timezone.utc)
        exam_id = str(uuid.uuid4())
        r.insert_exam({
            "id": exam_id, "org_id": ORG, "school_id": SCHOOL, "class_id": CLASS, "subject_id": SUBJECT,
            "created_by": TEACHER_ID, "title": "UTS", "description": None,
            "start_at": now - timedelta(minutes=5), "end_at": now + timedelta(hours=1),
            "duration_minutes": 30, "shuffle_questions": False, "shuffle_options": False,
            "show_result": True, "proctoring_enabled": True, "tab_switch_detection": True,
            "fullscreen_required": False, "block_copy_paste": True, "max_violations": 2,
            "status": "draft", "created_at": now, "updated_at": now,
        })
        exam = r.fetch_exam(ORG, exam_id)
        assert exam["title"] == "UTS" and exam["class_name"] == "7A" and exam["subject_name"] == "IPA"
        assert len(r.list_exams(ORG, None, TEACHER_ID, False)) == 1
        assert len(r.list_exams(ORG, CLASS, TEACHER_ID, True)) == 1
        assert len(r.list_exams(ORG, CLASS2, TEACHER_ID, True)) == 0
        r.update_exam_status(ORG, exam_id, "published")
        assert r.fetch_exam(ORG, exam_id)["status"] == "published"

        qid = str(uuid.uuid4())
        now2 = datetime.now(timezone.utc)
        r.insert_question({
            "id": qid, "org_id": ORG, "school_id": SCHOOL, "exam_id": exam_id,
            "question_type": "multiple_choice", "prompt": "1+1?", "points": 10,
            "position": 1, "created_at": now2,
        }, [
            {"id": str(uuid.uuid4()), "org_id": ORG, "school_id": SCHOOL, "question_id": qid,
             "label": "2", "is_correct": True, "position": 1},
            {"id": str(uuid.uuid4()), "org_id": ORG, "school_id": SCHOOL, "question_id": qid,
             "label": "3", "is_correct": False, "position": 2},
        ])
        qs = r.fetch_questions(exam_id)
        assert len(qs) == 1 and len(qs[0]["options"]) == 2 and qs[0]["points"] == 10.0
        correct = next(o["id"] for o in qs[0]["options"] if o["is_correct"])
        stats = r.fetch_exam_stats(exam_id)
        assert stats["question_count"] == 1 and stats["total_points"] == 10.0
        assert r.fetch_question_context(ORG, qid)["status"] == "published"
        assert r.next_question_position(exam_id) == 2

        attempt_id = str(uuid.uuid4())
        r.insert_attempt({
            "id": attempt_id, "org_id": ORG, "school_id": SCHOOL, "exam_id": exam_id,
            "student_id": STUDENT_ID1, "status": "in_progress", "started_at": now,
            "expires_at": now + timedelta(minutes=10), "submitted_at": None, "score": None,
            "max_score": 10.0, "violation_count": 0, "last_seen_at": now, "submit_reason": None,
            "question_order": [qid], "option_orders": {qid: [o["id"] for o in qs[0]["options"]]},
            "created_at": now, "updated_at": now,
        })
        att = r.find_attempt_by_exam_student(ORG, exam_id, STUDENT_ID1)
        assert att["id"] == attempt_id and att["question_order"] == [qid]
        r.upsert_answer(ORG, attempt_id, qid, correct, now)
        assert r.fetch_answers(attempt_id) == {qid: correct}
        r.update_answer_grade(attempt_id, qid, True, 10.0)
        r.finalize_attempt(attempt_id, "submitted", now, 10.0, 10.0, "manual")
        done = r.fetch_attempt(ORG, attempt_id)
        assert done["status"] == "submitted" and done["score"] == 10.0

        evt1 = {"id": str(uuid.uuid4()), "org_id": ORG, "school_id": SCHOOL, "attempt_id": attempt_id,
                "event_type": "tab_hidden", "counted": True, "client_ts": now, "question_id": None,
                "event_details": {"detail": "x"}, "occurred_at": now}
        r.insert_event(evt1)
        assert r.fetch_last_counted_event_at(attempt_id) is not None
        assert len(r.fetch_events(attempt_id)) == 1
        mon = r.fetch_monitor_attempts(ORG, exam_id)
        assert len(mon) == 1 and mon[0]["student_name"] == "Siswa Satu" and mon[0]["event_count"] == 1
        assert mon[0]["counted_count"] == 1 and mon[0]["attempt_id"] == attempt_id

        my = r.list_my_exams(ORG, STUDENT_ID1)
        assert len(my) == 1 and my[0]["attempt_id"] == attempt_id
        r.delete_question(ORG, qid)
        assert r.fetch_questions(exam_id) == []
        r.delete_exam(ORG, exam_id)
        assert r.fetch_exam(ORG, exam_id) is None
    finally:
        r.close()
