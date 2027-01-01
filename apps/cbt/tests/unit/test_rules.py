from __future__ import annotations

from datetime import datetime, timedelta, timezone

from app.features.cbt.domain import rules


def test_grade_answers_and_remaining_seconds():
    questions = [
        {"id": "q1", "points": 50, "correct_option_id": "a"},
        {"id": "q2", "points": 50, "correct_option_id": "d"},
        {"id": "q3", "points": 20, "correct_option_id": None},
    ]
    res = rules.grade_answers(questions, {"q1": "a", "q2": "b"})
    assert res["score"] == 50 and res["max_score"] == 120
    assert res["answers"]["q1"]["is_correct"] is True
    assert res["answers"]["q2"]["is_correct"] is False and res["answers"]["q2"]["score"] == 0
    assert res["answers"]["q3"]["selected_option_id"] is None
    assert rules.remaining_seconds(datetime.now(timezone.utc) + timedelta(seconds=9)) in (8, 9, 10)
    assert rules.remaining_seconds(datetime.now(timezone.utc) - timedelta(seconds=1)) == 0
    assert rules.parse_iso_datetime("2026-12-20T10:00:00Z") == datetime(2026, 12, 20, 10, tzinfo=timezone.utc)
    assert rules.parse_iso_datetime("bad") is None


def test_attempt_order_is_seeded_and_complete():
    questions = ["q1", "q2", "q3"]
    options = {"q1": ["a", "b"], "q2": ["c", "d"], "q3": ["e"]}
    order1, opts1 = rules.build_attempt_order(questions, options, shuffle_questions=True, shuffle_options=True, seed=42)
    order2, opts2 = rules.build_attempt_order(questions, options, shuffle_questions=True, shuffle_options=True, seed=42)
    assert sorted(order1) == sorted(questions)
    assert sorted(opts1["q1"]) == ["a", "b"]
    assert order1 == order2 and opts1 == opts2


def test_event_is_counted_flags():
    exam = {"proctoring_enabled": True, "tab_switch_detection": True,
            "fullscreen_required": False, "block_copy_paste": True}
    counted = ["tab_hidden", "window_blur", "fullscreen_exit", "copy", "cut", "paste"]
    assert rules.event_is_counted("tab_hidden", exam=exam, counted_events=counted)
    assert rules.event_is_counted("window_blur", exam=exam, counted_events=counted)
    assert not rules.event_is_counted("fullscreen_exit", exam=exam, counted_events=counted)
    assert rules.event_is_counted("fullscreen_exit", exam={**exam, "fullscreen_required": True}, counted_events=counted)
    assert rules.event_is_counted("paste", exam=exam, counted_events=counted)
    assert not rules.event_is_counted("paste", exam={**exam, "block_copy_paste": False}, counted_events=counted)
    assert not rules.event_is_counted("tab_visible", exam=exam, counted_events=counted)
    assert not rules.event_is_counted("tab_hidden", exam={**exam, "proctoring_enabled": False}, counted_events=counted)
    assert rules.normalize_counted_events('["tab_hidden", "paste"]') == {"tab_hidden", "paste"}


def test_deadline_expired_respects_grace():
    now = datetime(2027, 1, 1, 10, 0, 0, tzinfo=timezone.utc)
    exp = now - timedelta(seconds=10)
    assert not rules.deadline_expired(exp, now, 20)
    assert rules.deadline_expired(exp, now, 5)
    assert not rules.deadline_expired(None, now, 0)
