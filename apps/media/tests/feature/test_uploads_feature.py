from __future__ import annotations

import base64
import io

from app.storage import StorageError
from tests.helpers import (
    SCHOOL, auth, data_url, sample_pdf, sample_png, token_owner, token_student, token_teacher,
)


def test_health_auth_and_public_object_gate(env):
    client = env["client"]
    assert client.get("/healthz").status_code == 200
    assert client.get("/healthz").get_json() == {"status": "ok"}
    assert client.post("/uploads/avatar", json={}).status_code == 401
    wrong = client.post("/uploads/avatar", json={}, headers=auth("not-a-token"))
    assert wrong.status_code == 401 and wrong.get_json()["error"]["code"] == "UNAUTHORIZED"
    assert client.get("/media/object/avatars/a.png").status_code == 404
    assert client.get("/media/object/secret/a.txt").status_code == 404
    assert client.get("/media/object/../secret.txt").status_code == 404


def test_avatar_logo_chat_and_attendance_uploads_with_object_proxy(env):
    client = env["client"]
    teacher = auth(token_teacher())
    owner = auth(token_owner())
    student = auth(token_student())
    png = sample_png()

    # Avatar + object proxy with Range.
    res = client.post("/uploads/avatar", headers=teacher, json={"dataUrl": data_url("image/png", png)})
    assert res.status_code == 200, res.get_json()
    av = res.get_json()
    assert av["key"].startswith("avatars/") and av["key"].endswith(".png")
    assert av["url"].endswith("/media/object/" + av["key"])
    got = client.get("/media/object/" + av["key"])
    assert got.status_code == 200 and got.data == png
    assert got.headers["Content-Type"].startswith("image/png")
    rng = client.get("/media/object/" + av["key"], headers={"Range": "bytes=0-7"})
    assert rng.status_code == 206 and rng.data == png[:8]
    assert rng.headers["Content-Range"] == f"bytes 0-7/{len(png)}"
    assert rng.headers["Accept-Ranges"] == "bytes"
    bad_range = client.get("/media/object/" + av["key"], headers={"Range": "bytes=999-1000"})
    assert bad_range.status_code == 416

    # Logo prefix.
    res = client.post("/uploads/logo", headers=teacher, json={"dataUrl": data_url("image/png", png)})
    assert res.status_code == 200
    logo = res.get_json()
    assert logo["key"].startswith("logos/") and client.get("/media/object/" + logo["key"]).data == png

    # Avatar validations.
    assert client.post("/uploads/avatar", headers=teacher, json={"dataUrl": "data:text/plain;base64,AAAA"}).status_code == 400
    assert client.post("/uploads/avatar", headers=teacher, json={"dataUrl": "data:image/png;base64,!!!"}).status_code == 400
    bad_png = "data:image/png;base64," + base64.b64encode(b"not-an-image").decode()
    assert client.post("/uploads/avatar", headers=teacher, json={"dataUrl": bad_png}).status_code == 400
    assert client.post("/uploads/avatar", headers=teacher, json={}).status_code == 400
    old_limit = env["cfg"].avatar_max_bytes
    env["cfg"].avatar_max_bytes = 10
    try:
        too_big = client.post("/uploads/avatar", headers=teacher, json={"dataUrl": data_url("image/png", png)})
        assert too_big.status_code == 413 and too_big.get_json()["error"]["code"] == "PAYLOAD_TOO_LARGE"
    finally:
        env["cfg"].avatar_max_bytes = old_limit

    # Chat upload (text + pdf).
    txt = b"lampiran chat media"
    res = client.post("/uploads/chat", headers=teacher, json={
        "dataUrl": data_url("text/plain", txt), "name": " catatan.txt ",
    })
    assert res.status_code == 200, res.get_json()
    chat = res.get_json()
    assert chat["key"].startswith("chat/") and chat["name"] == "catatan.txt"
    assert chat["mime"] == "text/plain" and chat["size"] == len(txt)
    assert client.get("/media/object/" + chat["key"]).data == txt
    pdf = sample_pdf()
    res = client.post("/uploads/chat", headers=teacher, json={
        "dataUrl": data_url("application/pdf", pdf), "name": "surat.pdf",
    })
    assert res.status_code == 200 and res.get_json()["key"].endswith(".pdf")
    assert client.post("/uploads/chat", headers=teacher, json={
        "dataUrl": data_url("image/png", b"spoof"), "name": "x.png",
    }).status_code == 400
    assert client.post("/uploads/chat", headers=teacher, json={"dataUrl": "bad"}).status_code == 400

    # Attendance upload requires attendance.write.
    res = client.post("/uploads/attendance", headers=teacher, json={
        "dataUrl": data_url("image/png", png), "name": "bukti.png",
    })
    assert res.status_code == 200, res.get_json()
    att = res.get_json()
    assert att["key"].startswith("attendance/") and att["name"] == "bukti.png"
    assert att["mime"] == "image/png" and att["size"] == len(png)
    assert client.get("/media/object/" + att["key"]).data == png
    denied = client.post("/uploads/attendance", headers=student, json={"dataUrl": data_url("image/png", png)})
    assert denied.status_code == 403 and denied.get_json()["error"]["code"] == "PERMISSION_DENIED"
    assert client.post("/uploads/attendance", headers=teacher, json={"dataUrl": "bad"}).status_code == 400
    assert client.post("/uploads/attendance", headers=owner, json={"dataUrl": data_url("image/webp", b"x")}).status_code == 400


def test_material_upload_validation_and_storage_failure(env):
    client = env["client"]
    teacher = auth(token_teacher())
    student = auth(token_student())

    pdf = sample_pdf()
    res = client.post(
        "/uploads/material", headers=teacher,
        data={"file": (io.BytesIO(pdf), " modul.pdf ")},
        content_type="multipart/form-data",
    )
    assert res.status_code == 200, res.get_json()
    mat = res.get_json()
    assert mat["key"].startswith("materials/") and mat["key"].endswith(".pdf")
    assert mat["mime"] == "application/pdf" and mat["size"] == len(pdf)
    assert mat["url"].endswith("/media/object/" + mat["key"])
    assert client.get("/media/object/" + mat["key"]).data == pdf
    assert client.get("/media/object/" + mat["key"], headers={"Range": "bytes=0-3"}).data == pdf[:4]

    denied = client.post(
        "/uploads/material", headers=student,
        data={"file": (io.BytesIO(pdf), "modul.pdf")}, content_type="multipart/form-data",
    )
    assert denied.status_code == 403
    assert client.post("/uploads/material", headers=teacher, data={}, content_type="multipart/form-data").status_code == 400
    assert client.post(
        "/uploads/material", headers=teacher,
        data={"file": (io.BytesIO(b""), "kosong.pdf")}, content_type="multipart/form-data",
    ).status_code == 400
    assert client.post(
        "/uploads/material", headers=teacher,
        data={"file": (io.BytesIO(b"hello"), "x.exe")}, content_type="multipart/form-data",
    ).status_code == 400
    assert client.post(
        "/uploads/material", headers=teacher,
        data={"file": (io.BytesIO(b"not pdf"), "fake.pdf")}, content_type="multipart/form-data",
    ).status_code == 400

    # Platform config overrides material max MB (1 MB) and rejects oversize.
    env["platform"].configs[""] = {"storage.material_max_upload_mb": 1}
    big = b"%PDF" + b"x" * (1024 * 1024 + 10)
    too_big = client.post(
        "/uploads/material", headers=teacher,
        data={"file": (io.BytesIO(big), "big.pdf")}, content_type="multipart/form-data",
    )
    assert too_big.status_code == 413
    env["platform"].configs.pop("", None)

    # Storage unavailable maps to 503 for upload and object proxy.
    class FailingStorage:
        def head(self, key):
            raise StorageError("down")

        def put_bytes(self, *a, **k):
            raise StorageError("down")

    real_storage = env["upload"].storage
    env["upload"].storage = FailingStorage()
    try:
        res = client.post("/uploads/avatar", headers=teacher, json={"dataUrl": data_url("image/png", sample_png())})
        assert res.status_code == 503 and res.get_json()["error"]["code"] == "STORAGE_UNAVAILABLE"
        assert client.get("/media/object/" + av_key(env)).status_code == 503
    finally:
        env["upload"].storage = real_storage


def av_key(env):
    for key in env["storage"].objects:
        if key.startswith("avatars/"):
            return key
    return "avatars/missing.png"
