from __future__ import annotations

import base64
import hashlib
import hmac
import json
import time
import uuid
from datetime import datetime, timedelta, timezone

import pytest

from app.auth import AuthUser
from app.config import Config
from app.features.cbt.repository import MemoryCbtRepository
from app.features.cbt.service import CbtService
from app.main import create_app

SECRET = "test-cbt-secret"
ORG = "11111111-1111-4111-8111-111111111111"
OTHER_ORG = "11111111-1111-4111-8111-111111111112"
SCHOOL = "22222222-2222-4222-8222-222222222222"
OTHER_SCHOOL = "22222222-2222-4222-8222-222222222223"
CLASS = "33333333-3333-4333-8333-333333333331"
CLASS2 = "33333333-3333-4333-8333-333333333332"
SUBJECT = "44444444-4444-4444-8444-444444444441"
OWNER_ID = "55555555-5555-4555-8555-555555555551"
PRINCIPAL_ID = "55555555-5555-4555-8555-555555555552"
TEACHER_ID = "55555555-5555-4555-8555-555555555553"
TEACHER2_ID = "55555555-5555-4555-8555-555555555554"
STUDENT_USER1 = "55555555-5555-4555-8555-555555555555"
STUDENT_USER2 = "55555555-5555-4555-8555-555555555556"
PARENT_USER = "55555555-5555-4555-8555-555555555557"
STUDENT_ID1 = "66666666-6666-4666-8666-666666666661"
STUDENT_ID2 = "66666666-6666-4666-8666-666666666662"


def sign_token(user_id: str, org_id: str = ORG, roles: list[str] | None = None,
               schools: list[str] | None = None, classes: list[str] | None = None,
               secret: str = SECRET, exp_delta: int = 3600, issuer: str = "edulink",
               aud: str | None = None) -> str:
    def b64(raw: bytes) -> str:
        return base64.urlsafe_b64encode(raw).rstrip(b"=").decode()

    header = b64(json.dumps({"alg": "HS256", "typ": "JWT"}, separators=(",", ":")).encode())
    claims: dict = {
        "sub": user_id, "org_id": org_id, "iss": issuer, "name": "Test User",
        "roles": roles or ["owner"], "schools": schools if schools is not None else [SCHOOL],
        "classes": classes or [], "exp": int(time.time()) + exp_delta,
    }
    if aud:
        claims["aud"] = aud
    payload = b64(json.dumps(claims, separators=(",", ":")).encode())
    sig = base64.urlsafe_b64encode(
        hmac.new(secret.encode(), f"{header}.{payload}".encode(), hashlib.sha256).digest()
    ).rstrip(b"=").decode()
    return f"{header}.{payload}.{sig}"


def token_owner(org: str = ORG) -> str:
    return sign_token(OWNER_ID, org, ["owner"], [SCHOOL])


def token_principal(org: str = ORG) -> str:
    return sign_token(PRINCIPAL_ID, org, ["principal"], [SCHOOL])


def token_teacher(org: str = ORG) -> str:
    return sign_token(TEACHER_ID, org, ["teacher"], [SCHOOL])


def token_teacher2(org: str = ORG) -> str:
    return sign_token(TEACHER2_ID, org, ["teacher"], [SCHOOL])


def token_student1(org: str = ORG) -> str:
    return sign_token(STUDENT_USER1, org, ["student"], [SCHOOL])


def token_student2(org: str = ORG) -> str:
    return sign_token(STUDENT_USER2, org, ["student"], [SCHOOL])


def token_parent(org: str = ORG) -> str:
    return sign_token(PARENT_USER, org, ["parent"], [SCHOOL])


def seed_refs(repo) -> None:
    repo.upsert_class(ORG, CLASS, SCHOOL, "7A")
    repo.upsert_class(ORG, CLASS2, SCHOOL, "7B")
    repo.upsert_subject(ORG, SUBJECT, "IPA")
    repo.upsert_teach(CLASS, TEACHER_ID)
    repo.upsert_student(ORG, STUDENT_ID1, SCHOOL, STUDENT_USER1, "Siswa Satu", "NIS1")
    repo.upsert_student(ORG, STUDENT_ID2, SCHOOL, STUDENT_USER2, "Siswa Dua", "NIS2")
    repo.upsert_enroll(ORG, str(uuid.uuid4()), CLASS, STUDENT_ID1, "active")
    repo.upsert_guard(ORG, STUDENT_ID1, PARENT_USER)


class FakeNotifier:
    def __init__(self) -> None:
        self.calls: list[dict] = []

    def notify_exam_published(self, **kwargs) -> None:
        self.calls.append(kwargs)
