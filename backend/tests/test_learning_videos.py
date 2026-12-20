"""Video pembelajaran + MinIO + HLS tersegmentasi (upload/streaming/embed/materi).

Unit selalu jalan; integrasi MinIO di-gate EDULINK_MINIO_TESTS=1;
E2E DB+MinIO+ffmpeg di-gate EDULINK_DB_TESTS=1.
"""
from __future__ import annotations

import asyncio
import base64
import io
import os
import shutil
import subprocess
import tempfile
import uuid
from pathlib import Path
from urllib.parse import urlparse

import httpx
import pytest
from argon2 import PasswordHasher
from sqlalchemy import create_engine, text as sa_text

from app.core.config import settings
from app.services.video_processing import (
    pick_renditions,
    sniff_video_bytes,
    video_content_type,
)

ph = PasswordHasher()
PWD = "fase-video-secret"
DB = os.environ.get("EDULINK_DB_TESTS") == "1"
MINIO = os.environ.get("EDULINK_MINIO_TESTS") == "1"


def test_video_processing_helpers():
    assert video_content_type("materi.mp4", "video/mp4") == ("video/mp4", "mp4")
    assert video_content_type("materi.webm", "application/octet-stream") == ("video/webm", "webm")
    assert video_content_type("bukan.exe", "application/octet-stream") is None
    assert sniff_video_bytes(b"\x00\x00\x00\x18ftypisom" + b"0" * 8, "mp4") is True
    assert sniff_video_bytes(b"\x1a\x45\xdf\xa3" + b"0" * 12, "webm") is True
    assert sniff_video_bytes(b"not a video at all", "mp4") is False
    # Resolusi sumber lebih kecil/lebih besar tetap dipilih masuk akal
    assert pick_renditions(360, "360,720,1080") == [360]
    assert pick_renditions(720, "360,720,1080") == [360, 720]
    assert pick_renditions(1080, "360,720,1080") == [360, 720, 1080]
    assert pick_renditions(240, "360,720,1080") == [240]


def test_schema_has_video_and_material_fields():
    from app.api.graphql.tenant import _schema

    sdl = _schema.as_str()
    for field in (
        "learningVideos",
        "learningVideo",
        "deleteLearningVideo",
        "updateLearningVideo",
        "createMaterial",
        "MaterialAttachmentInput",
        "LearningVideoGql",
        "VideoRenditionGql",
        "embedUrl",
        "embedCode",
        "hlsUrl",
        "segmentsCount",
        "renditions",
    ):
        assert field in sdl, field


def _make_sample_video(path: Path, seconds: int = 8, size: str = "640x360") -> None:
    subprocess.run(
        [
            "ffmpeg", "-y", "-hide_banner", "-loglevel", "error",
            "-f", "lavfi", "-i", f"testsrc=size={size}:rate=24",
            "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
            "-t", str(seconds),
            "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
            "-c:a", "aac", "-shortest", str(path),
        ],
        check=True,
    )


@pytest.mark.skipif(not MINIO, reason="butuh MinIO (EDULINK_MINIO_TESTS=1)")
def test_minio_storage_roundtrip_and_range():
    from app.services.storage import get_storage

    s = get_storage()
    assert s.health(), "MinIO tidak reachable / bucket gagal dibuat"
    prefix = f"test/minio-{uuid.uuid4().hex}"
    key = f"{prefix}/hello.txt"
    payload = b"halo-minio-" + b"x" * 500
    try:
        s.put_bytes(key, payload, "text/plain")
        assert s.exists(key)
        meta = s.head(key)
        assert meta and meta["size"] == len(payload) and meta["mime"] == "text/plain"
        assert s.get_bytes(key) == payload
        partial = s.get_object(key, "bytes=0-9")
        assert partial["content_range"].startswith("bytes 0-9/")
        assert partial["body"].read() == payload[:10]
        keys = list(s.list_keys(prefix + "/"))
        assert keys == [key]
        removed = s.delete_prefix(prefix + "/")
        assert removed == 1 and not s.exists(key)
    finally:
        try:
            s.delete_prefix(prefix + "/")
        except Exception:  # noqa: BLE001
            pass


async def _gql(query: str, token: str | None = None, variables: dict | None = None) -> dict:
    from app.main import app as fastapi_app

    headers = {"Authorization": f"Bearer {token}"} if token else {}
    payload: dict = {"query": query}
    if variables is not None:
        payload["variables"] = variables
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        return (await client.post("/graphql", json=payload, headers=headers)).json()


async def _login(subdomain: str, email: str, password: str) -> str:
    res = await _gql(
        "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }",
        variables={"a": {"subdomain": subdomain, "email": email, "password": password}},
    )
    assert "errors" not in res, res
    return res["data"]["authLogin"]["accessToken"]


def _path_of(url: str) -> str:
    return urlparse(url).path


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_video_upload_hls_streaming_embed_minio_material_flow():
    if not shutil.which("ffmpeg") or not shutil.which("ffprobe"):
        pytest.skip("ffmpeg/ffprobe tidak tersedia")
    from app.main import app as fastapi_app
    from app.services.storage import get_storage

    storage = get_storage()
    if not storage.health():
        pytest.skip("MinIO EnvKit tidak reachable di 127.0.0.1:9500")

    owner = create_engine(settings().migration_url_tenant)
    mark = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("school", "ay", "class", "user")}
    email = f"video-owner-{mark}@test.local"
    tmp = Path(tempfile.mkdtemp(prefix="edulink_video_test_"))
    created_video_ids: list[str] = []
    created_material_ids: list[str] = []
    try:
        with owner.connect() as conn:
            org_row = conn.execute(
                sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")
            ).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = str(org_row[0]), str(org_row[1])
        with owner.begin() as conn:
            conn.execute(
                sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                {"i": ids["school"], "o": org_id, "n": f"Video School {mark}", "c": f"VD{mark}"},
            )
            conn.execute(
                sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i,:s,'2026/2027',true)"),
                {"i": ids["ay"], "s": ids["school"]},
            )
            conn.execute(
                sa_text("INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i,:s,:a,'7 Video')"),
                {"i": ids["class"], "s": ids["school"], "a": ids["ay"]},
            )
            conn.execute(
                sa_text(
                    "INSERT INTO users (id, organization_id, email, password_hash, full_name) "
                    "VALUES (:i,:o,:e,:p,'Video Owner')"
                ),
                {"i": ids["user"], "o": org_id, "e": email, "p": ph.hash(PWD)},
            )
            conn.execute(
                sa_text(
                    "INSERT INTO user_roles (id, organization_id, user_id, role) "
                    "VALUES (gen_random_uuid(), :o, :u, 'owner')"
                ),
                {"o": org_id, "u": ids["user"]},
            )

        token = await _login(subdomain, email, PWD)
        headers = {"Authorization": f"Bearer {token}"}

        # 1) Upload video → MinIO → HLS tersegmentasi (wait=true agar deterministik)
        sample = tmp / "sample.mp4"
        _make_sample_video(sample, seconds=8, size="640x360")
        video_bytes = sample.read_bytes()

        async with httpx.AsyncClient(
            transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t", timeout=120
        ) as client:
            r = await client.post(
                "/videos?wait=true",
                headers=headers,
                data={"classId": str(ids["class"]), "title": "Persamaan Linear", "description": "Video uji"},
                files={"file": ("sample.mp4", video_bytes, "video/mp4")},
            )
            assert r.status_code == 200, r.text
            video = r.json()
            created_video_ids.append(video["id"])
            assert video["status"] == "ready", video
            assert video["duration_seconds"] and video["duration_seconds"] >= 7.5
            assert video["segments_count"] >= 2, video
            assert video["segment_seconds"] == 6
            assert video["renditions"] and video["renditions"][0]["name"] == "360p"
            assert video["hls_url"].endswith(f"/media/t/{subdomain}/videos/{video['id']}/master.m3u8")
            assert "/embed/video/" in video["embed_url"]
            assert "<iframe" in video["embed_code"]
            assert video["thumbnail_url"]

            # Objek tersimpan di MinIO: source, master, playlist, segmen, thumbnail
            keys = list(storage.list_keys(f"videos/{org_id}/{video['id']}/"))
            assert any(k.endswith("/source.mp4") for k in keys)
            assert any(k.endswith("/hls/master.m3u8") for k in keys)
            assert any(k.endswith("/hls/360p/index.m3u8") for k in keys)
            assert any(k.endswith(".ts") for k in keys), keys
            assert len([k for k in keys if k.endswith(".ts")]) >= 2

            # 2) Streaming master + rendition playlist + segmen + Range request
            m = await client.get(_path_of(video["hls_url"]))
            assert m.status_code == 200, m.text
            assert "#EXT-X-STREAM-INF" in m.text and "360p/index.m3u8" in m.text
            assert "mpegurl" in m.headers["content-type"]

            pl = await client.get(_path_of(video["renditions"][0]["playlist_url"]))
            assert pl.status_code == 200, pl.text
            assert "#EXTINF" in pl.text and "seg_00000.ts" in pl.text
            seg_names = [ln.strip() for ln in pl.text.splitlines() if ln.strip().endswith(".ts")]
            assert len(seg_names) >= 2

            seg_url = _path_of(video["renditions"][0]["playlist_url"]).rsplit("/", 1)[0] + "/" + seg_names[0]
            seg = await client.get(seg_url)
            assert seg.status_code == 200
            assert seg.headers["content-type"].startswith("video/mp2t")
            assert len(seg.content) > 100
            rng = await client.get(seg_url, headers={"Range": "bytes=0-99"})
            assert rng.status_code == 206
            assert rng.headers["content-range"].startswith("bytes 0-99/")
            assert len(rng.content) == 100

            # Thumbnail + meta publik untuk embed
            th = await client.get(_path_of(video["thumbnail_url"]))
            assert th.status_code == 200 and th.headers["content-type"].startswith("image/jpeg")
            meta = await client.get(f"/media/t/{subdomain}/videos/{video['id']}/meta")
            assert meta.status_code == 200
            assert meta.json()["title"] == "Persamaan Linear"
            assert meta.json()["hls_url"].endswith("/master.m3u8")

            # 3) GraphQL: learningVideo + updateLearningVideo
            gq = await _gql(
                """query($id: ID!) {
                     learningVideo(id: $id) {
                       id title status segmentsCount segmentSeconds hlsUrl embedUrl
                       renditions { name width height bandwidth playlistUrl }
                     }
                   }""",
                token=token,
                variables={"id": video["id"]},
            )
            assert "errors" not in gq, gq
            lv = gq["data"]["learningVideo"]
            assert lv["status"] == "ready" and lv["segmentsCount"] >= 2
            assert lv["hlsUrl"].endswith("/master.m3u8")
            assert lv["renditions"][0]["playlistUrl"].endswith("/360p/index.m3u8")

            upd = await _gql(
                "mutation($id: ID!, $t: String) { updateLearningVideo(id: $id, title: $t) { id title } }",
                token=token,
                variables={"id": video["id"], "t": "Persamaan Linear (Revisi)"},
            )
            assert "errors" not in upd, upd
            assert upd["data"]["updateLearningVideo"]["title"] == "Persamaan Linear (Revisi)"

            # 4) Upload materi (PDF) ke MinIO + proxy /media/object + GraphQL createMaterial
            pdf = b"%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n"
            up = await client.post(
                "/uploads/material",
                headers=headers,
                files={"file": ("modul.pdf", pdf, "application/pdf")},
            )
            assert up.status_code == 200, up.text
            att = up.json()
            assert att["key"].startswith("materials/") and att["mime"] == "application/pdf"
            assert storage.exists(att["key"])
            got_pdf = await client.get(_path_of(att["url"]))
            assert got_pdf.status_code == 200 and got_pdf.content == pdf
            assert got_pdf.headers["content-type"].startswith("application/pdf")

            mat = await _gql(
                """mutation($c: ID!, $t: String!, $v: ID, $atts: [MaterialAttachmentInput!]) {
                     createMaterial(classId: $c, title: $t, description: "Bab 1", videoId: $v, attachments: $atts) {
                       id title videoId attachments { id key name mime sizeBytes url }
                     }
                   }""",
                token=token,
                variables={
                    "c": str(ids["class"]),
                    "t": "Modul Persamaan Linear",
                    "v": video["id"],
                    "atts": [{"key": att["key"], "name": att["name"], "mime": att["mime"], "size": att["size"]}],
                },
            )
            assert "errors" not in mat, mat
            created = mat["data"]["createMaterial"]
            created_material_ids.append(created["id"])
            assert created["videoId"] == video["id"]
            assert created["attachments"][0]["url"].endswith(att["key"])

            mats = await _gql(
                "query { materials { id title videoId attachments { name url sizeBytes } } }",
                token=token,
            )
            assert "errors" not in mats, mats
            row = next(x for x in mats["data"]["materials"] if x["id"] == created["id"])
            assert row["videoId"] == video["id"] and row["attachments"][0]["name"] == "modul.pdf"

            # 5) Avatar & chat upload kini ke MinIO (bukan lokal)
            png = b"\x89PNG\r\n\x1a\n" + b"\x00" * 64
            av = await client.post(
                "/uploads/avatar",
                headers=headers,
                json={"dataUrl": "data:image/png;base64," + base64.b64encode(png).decode()},
            )
            assert av.status_code == 200, av.text
            av_url = av.json()["url"]
            assert "/media/object/avatars/" in av_url
            assert storage.exists(f"avatars/{av_url.rsplit('/', 1)[-1]}")
            av_get = await client.get(_path_of(av_url))
            assert av_get.status_code == 200 and av_get.content == png

            txt = b"lampiran chat minio"
            ch = await client.post(
                "/uploads/chat",
                headers=headers,
                json={
                    "dataUrl": "data:text/plain;base64," + base64.b64encode(txt).decode(),
                    "name": "catatan.txt",
                },
            )
            assert ch.status_code == 200, ch.text
            ch_body = ch.json()
            assert "/media/object/chat/" in ch_body["url"]
            assert storage.exists(f"chat/{ch_body['url'].rsplit('/', 1)[-1]}")
            ch_get = await client.get(_path_of(ch_body["url"]))
            assert ch_get.status_code == 200 and ch_get.content == txt
            from app.api.graphql.tenant_extensions import ChatAttachmentInput, _validate_chat_attachment

            validated = _validate_chat_attachment(
                ChatAttachmentInput(
                    url=ch_body["url"], name="catatan.txt", mime="text/plain", size=len(txt)
                )
            )
            assert validated and validated["name"] == "catatan.txt"

            # 6) Delete materi + video → objek MinIO ikut dibersihkan
            dm = await _gql(
                "mutation($id: ID!) { deleteMaterial(materialId: $id) }",
                token=token,
                variables={"id": created["id"]},
            )
            assert "errors" not in dm and dm["data"]["deleteMaterial"] is True, dm
            created_material_ids.clear()
            assert not storage.exists(att["key"])

            dv = await _gql(
                "mutation($id: ID!) { deleteLearningVideo(id: $id) }",
                token=token,
                variables={"id": video["id"]},
            )
            assert "errors" not in dv and dv["data"]["deleteLearningVideo"] is True, dv
            created_video_ids.clear()
            assert list(storage.list_keys(f"videos/{org_id}/{video['id']}/")) == []
    finally:
        try:
            for vid in created_video_ids:
                storage.delete_prefix(f"videos/{org_id}/{vid}/")
            with owner.begin() as conn:
                if created_video_ids:
                    conn.execute(
                        sa_text("DELETE FROM learning_videos WHERE id = ANY(:ids)"),
                        {"ids": [uuid.UUID(v) for v in created_video_ids]},
                    )
                for mid in created_material_ids:
                    conn.execute(sa_text("DELETE FROM material_attachments WHERE material_id = :m"), {"m": mid})
                    conn.execute(sa_text("DELETE FROM class_materials WHERE id = :m"), {"m": mid})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = :u"), {"u": ids["user"]})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = :u"), {"u": ids["user"]})
                conn.execute(sa_text("DELETE FROM audit_logs WHERE organization_id = :o AND actor_user_id = :u"),
                             {"o": org_id, "u": ids["user"]})
                conn.execute(sa_text("DELETE FROM class_materials WHERE class_id = :c"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM learning_videos WHERE class_id = :c"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM classes WHERE id = :c"), {"c": ids["class"]})
                conn.execute(sa_text("DELETE FROM academic_years WHERE id = :a"), {"a": ids["ay"]})
                conn.execute(sa_text("DELETE FROM schools WHERE id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM users WHERE id = :u"), {"u": ids["user"]})
        finally:
            owner.dispose()
            shutil.rmtree(tmp, ignore_errors=True)
