"""EduLink API entrypoint — 1 service, 2 endpoint, 2 database (plans/03 §3.3.1).

- /graphql         → tenant apps (client/)   → edulink_tenant
- /admin/graphql   → portal apps (portal/)   → edulink_platform
- /healthz, /readyz → ops
"""
from __future__ import annotations

import base64
import re
import uuid
from pathlib import Path

import structlog
from fastapi import FastAPI, HTTPException, Request
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import JSONResponse, StreamingResponse
from fastapi.staticfiles import StaticFiles

from app.core.config import settings
from app.core.telemetry import bootstrap, instrument_app

# Harus sebelum modul yang meng-import SQLAlchemy (db/session, services, dll.)
# supaya SQLAlchemyInstrumentor membungkus create_engine global.
bootstrap()

from app.api.graphql.platform import graphql_platform_router  # noqa: E402
from app.api.graphql.tenant import graphql_tenant_router  # noqa: E402
from app.api.media import router as media_router  # noqa: E402
from app.db.session import registry  # noqa: E402

logger = structlog.get_logger()


def create_app() -> FastAPI:
    application = FastAPI(
        title="EduLink API",
        version="0.1.0",
        docs_url="/docs" if settings().env == "dev" else None,
    )
    # SPA (teacher/education) memanggil API lintas-origin dengan Bearer token;
    # origin produksi: subdomain tenant *.edulink.com (+ guru./belajar.).
    from app.shared.logging import bind_log_context, configure_logging

    configure_logging(json_logs=bool(settings().log_json), level=settings().log_level)

    @application.middleware("http")
    async def _request_context_middleware(request: Request, call_next):  # type: ignore[no-untyped-def]
        request_id = request.headers.get("x-request-id") or uuid.uuid4().hex
        bind_log_context(request_id=request_id)
        max_body = max(1, int(settings().http_max_body_mb)) * 1024 * 1024
        exempt = request.url.path.startswith(("/videos", "/media/"))
        length = request.headers.get("content-length")
        if not exempt and length:
            try:
                if int(length) > max_body:
                    return JSONResponse(
                        {"detail": "Ukuran request melebihi batas"}, status_code=413,
                        headers={"X-Request-Id": request_id},
                    )
            except ValueError:
                pass
        response = await call_next(request)
        response.headers.setdefault("X-Request-Id", request_id)
        response.headers.setdefault("X-Content-Type-Options", "nosniff")
        response.headers.setdefault("Referrer-Policy", "no-referrer")
        if request.url.path in {"/graphql", "/admin/graphql"}:
            response.headers.setdefault("Cache-Control", "no-store")
        return response

    application.add_middleware(
        CORSMiddleware,
        allow_origins=settings().cors_origins_list(),
        allow_origin_regex=r"https://([a-z0-9-]+\.)*edulink\.com|http://([a-z0-9-]+\.)*localhost(:\d+)?",
        allow_methods=["GET", "POST", "OPTIONS"],
        allow_headers=["Authorization", "Content-Type"],
        allow_credentials=False,
    )
    application.include_router(graphql_tenant_router)
    application.include_router(graphql_platform_router)
    application.include_router(media_router)

    # Upload avatar (data URL base64 dari canvas client) → file statis lokal.
    upload_dir = Path(__file__).resolve().parent.parent / "uploads"
    (upload_dir / "avatars").mkdir(parents=True, exist_ok=True)
    (upload_dir / "logos").mkdir(parents=True, exist_ok=True)

    async def _upload_image(request: Request, prefix: str) -> dict:
        try:
            body = await request.json()
        except Exception as exc:  # noqa: BLE001
            raise HTTPException(status_code=400, detail="Body JSON tidak valid") from exc
        # Wajib Bearer token yang valid (Hydra opaque token atau JWT legacy).
        auth_header = request.headers.get("authorization") or ""
        if not auth_header.lower().startswith("bearer "):
            raise HTTPException(status_code=401, detail="Autentikasi diperlukan")
        token = auth_header.split(" ", 1)[1].strip()
        try:
            from app.domains.tenant.services import auth as _auth_service
            from app.domains.tenant.services import hydra_auth as _hydra_auth

            if _hydra_auth.looks_like_legacy_jwt(token):
                _auth_service.verify_access(token)
            else:
                _hydra_auth.verify_hydra_token(token)
        except Exception as exc:  # noqa: BLE001
            raise HTTPException(status_code=401, detail="Token tidak valid") from exc

        data_url = str(body.get("dataUrl") or "")
        m = re.match(r"^data:image/(png|jpeg|jpg|webp);base64,(.+)$", data_url, re.S)
        if not m:
            raise HTTPException(status_code=400, detail="Format gambar harus PNG/JPEG/WebP")
        try:
            raw = base64.b64decode(m.group(2), validate=True)
        except Exception as exc:  # noqa: BLE001
            raise HTTPException(status_code=400, detail="Data gambar rusak") from exc
        if not raw or len(raw) > 1_500_000:
            raise HTTPException(status_code=413, detail="Ukuran gambar maksimal 1,5 MB")
        # Validasi magic bytes — jangan percaya prefix data URL saja.
        if raw.startswith(b"\x89PNG\r\n\x1a\n"):
            ext = "png"
        elif raw.startswith(b"\xff\xd8\xff"):
            ext = "jpg"
        elif len(raw) > 12 and raw[:4] == b"RIFF" and raw[8:12] == b"WEBP":
            ext = "webp"
        else:
            raise HTTPException(status_code=400, detail="Isi file bukan gambar PNG/JPEG/WebP yang valid")
        name = f"{uuid.uuid4().hex}.{ext}"
        key = f"{prefix}/{name}"
        try:
            from app.services.storage import StorageError, get_storage

            get_storage().put_bytes(key, raw, f"image/{'jpeg' if ext == 'jpg' else ext}", "public, max-age=86400")
        except StorageError as exc:
            raise HTTPException(status_code=503, detail="Penyimpanan file sedang tidak tersedia") from exc
        base = (settings().public_base_url or str(request.base_url)).rstrip("/")
        return {"url": f"{base}/media/object/{key}", "key": key}

    @application.post("/uploads/avatar")
    async def upload_avatar(request: Request) -> dict:
        return await _upload_image(request, "avatars")

    @application.post("/uploads/logo")
    async def upload_logo(request: Request) -> dict:
        """Upload logo yayasan — kontrak sama dengan avatar, prefix `logos/`."""
        return await _upload_image(request, "logos")


    @application.post("/uploads/chat")
    async def upload_chat(request: Request) -> dict:
        """Upload lampiran chat (gambar/dokumen) — Bearer token wajib, maks 5 MB."""
        try:
            body = await request.json()
        except Exception as exc:  # noqa: BLE001
            raise HTTPException(status_code=400, detail="Body JSON tidak valid") from exc
        auth_header = request.headers.get("authorization") or ""
        if not auth_header.lower().startswith("bearer "):
            raise HTTPException(status_code=401, detail="Autentikasi diperlukan")
        token = auth_header.split(" ", 1)[1].strip()
        try:
            from app.domains.tenant.services import auth as _auth_service
            from app.domains.tenant.services import hydra_auth as _hydra_auth
            if _hydra_auth.looks_like_legacy_jwt(token):
                _auth_service.verify_access(token)
            else:
                _hydra_auth.verify_hydra_token(token)
        except Exception as exc:  # noqa: BLE001
            raise HTTPException(status_code=401, detail="Token tidak valid") from exc
        data_url = str(body.get("dataUrl") or "")
        m = re.match(r"^data:([a-zA-Z0-9.+/-]+);base64,(.+)$", data_url, re.S)
        if not m:
            raise HTTPException(status_code=400, detail="Format file tidak valid")
        mime = m.group(1).lower()
        raw_name = str(body.get("name") or "lampiran")[:180].strip() or "lampiran"
        safe_name = re.sub(r"[^A-Za-z0-9._ -]", "_", raw_name).strip() or "lampiran"
        try:
            raw = base64.b64decode(m.group(2), validate=True)
        except Exception as exc:  # noqa: BLE001
            raise HTTPException(status_code=400, detail="Data file rusak") from exc
        if not raw or len(raw) > 5 * 1024 * 1024:
            raise HTTPException(status_code=413, detail="Ukuran file maksimal 5 MB")
        ok_image = False
        ext = None
        if mime == "image/png" and raw.startswith(b"\x89PNG\r\n\x1a\n"):
            ok_image, ext = True, "png"
        elif mime == "image/jpeg" and raw.startswith(b"\xff\xd8\xff"):
            ok_image, ext = True, "jpg"
        elif mime == "image/webp" and len(raw) > 12 and raw[:4] == b"RIFF" and raw[8:12] == b"WEBP":
            ok_image, ext = True, "webp"
        elif mime == "image/gif" and raw[:6] in (b"GIF87a", b"GIF89a"):
            ok_image, ext = True, "gif"
        elif mime == "application/pdf" and raw.startswith(b"%PDF"):
            ok_image, ext = True, "pdf"
        elif mime in {"application/zip", "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
                      "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
                      "application/vnd.openxmlformats-officedocument.presentationml.presentation"} and raw[:4] == b"PK\x03\x04":
            ok_image, ext = True, mime.split("/")[-1][:20] or "zip"
            ext = {"application/zip": "zip"}.get(mime, "docx" if "word" in mime else "xlsx" if "spreadsheet" in mime else "pptx")
        elif mime in {"text/plain", "text/csv"}:
            ok_image, ext = True, "txt"
        elif mime == "application/msword" and raw.startswith(b"\xd0\xcf\x11\xe0"):
            ok_image, ext = True, "doc"
        if not ok_image or not ext:
            raise HTTPException(status_code=400, detail="Tipe file tidak didukung (gambar/PDF/Office/ZIP/TXT)")
        stored = f"{uuid.uuid4().hex}.{ext}"
        key = f"chat/{stored}"
        try:
            from app.services.storage import StorageError, get_storage

            get_storage().put_bytes(key, raw, mime, "public, max-age=86400")
        except StorageError as exc:
            raise HTTPException(status_code=503, detail="Penyimpanan file sedang tidak tersedia") from exc
        base = (settings().public_base_url or str(request.base_url)).rstrip("/")
        return {
            "url": f"{base}/media/object/{key}",
            "key": key,
            "name": safe_name,
            "mime": mime,
            "size": len(raw),
        }

    @application.post("/uploads/attendance")
    async def upload_attendance_attachment(request: Request) -> dict:
        """Upload attendance evidence photo (e.g. late letter) — Bearer + attendance.write."""
        from app.api.graphql.guards import require_permission
        from app.api.graphql.tenant import TenantContext
        from app.core.permissions import Permission

        try:
            body = await request.json()
        except Exception as exc:  # noqa: BLE001
            raise HTTPException(status_code=400, detail="Body JSON tidak valid") from exc
        ctx = TenantContext(request)
        try:
            access = await ctx.authenticate()
            require_permission(access, Permission.ATTENDANCE_WRITE)
        except Exception as exc:  # noqa: BLE001
            code = (getattr(exc, "extensions", None) or {}).get("code")
            status_code = 401 if code in ("UNAUTHENTICATED", "TOKEN_INVALID", "TOKEN_EXPIRED") else 403
            raise HTTPException(status_code=status_code, detail=str(exc)) from exc
        data_url = str(body.get("dataUrl") or "")
        m = re.match(r"^data:image/(png|jpeg|jpg|webp);base64,(.+)$", data_url, re.S)
        if not m:
            raise HTTPException(status_code=400, detail="Format gambar harus PNG/JPEG/WebP")
        try:
            raw = base64.b64decode(m.group(2), validate=True)
        except Exception as exc:  # noqa: BLE001
            raise HTTPException(status_code=400, detail="Data gambar rusak") from exc
        if not raw or len(raw) > 5 * 1024 * 1024:
            raise HTTPException(status_code=413, detail="Ukuran gambar maksimal 5 MB")
        if raw.startswith(b"\x89PNG\r\n\x1a\n"):
            ext, mime = "png", "image/png"
        elif raw.startswith(b"\xff\xd8\xff"):
            ext, mime = "jpg", "image/jpeg"
        elif len(raw) > 12 and raw[:4] == b"RIFF" and raw[8:12] == b"WEBP":
            ext, mime = "webp", "image/webp"
        else:
            raise HTTPException(status_code=400, detail="Isi file bukan gambar PNG/JPEG/WebP yang valid")
        raw_name = str(body.get("name") or "bukti-presensi")[:180].strip() or "bukti-presensi"
        safe_name = re.sub(r"[^A-Za-z0-9._ -]", "_", raw_name).strip() or "bukti-presensi"
        key = f"attendance/{uuid.uuid4().hex}.{ext}"
        try:
            from app.services.storage import StorageError, get_storage

            get_storage().put_bytes(key, raw, mime, "public, max-age=86400")
        except StorageError as exc:
            raise HTTPException(status_code=503, detail="Penyimpanan file sedang tidak tersedia") from exc
        base = (settings().public_base_url or str(request.base_url)).rstrip("/")
        return {
            "url": f"{base}/media/object/{key}",
            "key": key,
            "name": safe_name,
            "mime": mime,
            "size": len(raw),
        }

    @application.post("/attendance/voice")
    async def attendance_voice(request: Request) -> dict:
        """Presensi suara guru (plans/31 §8): STT lokal ringan + parser roster.

        Multipart: audio (file), classId, date, opsional sessionId. Audio diproses
        di memori, tidak disimpan; respons berisi transkrip + usulan untuk review guru.
        """
        import uuid as _uuid
        from datetime import date as _date

        from sqlalchemy import text as _sa_text

        from app.api.graphql.tenant import TenantContext, _att_cfg, _att_class_access, _att_fetch_raw
        from app.core.permissions import Permission
        from app.domains.tenant.services.attendance_voice import parse_attendance_transcript
        from app.domains.tenant.services.scope import pinned_session
        from app.services.rate_limit import allow as rate_allow
        from app.services.speech import ALLOWED_AUDIO_MIME, SpeechError, transcribe_audio

        ctx = TenantContext(request)
        try:
            access = await ctx.authenticate()
        except Exception as exc:  # noqa: BLE001
            code = (getattr(exc, "extensions", None) or {}).get("code")
            raise HTTPException(
                status_code=401 if code in ("UNAUTHENTICATED", "TOKEN_INVALID", "TOKEN_EXPIRED") else 403,
                detail=str(exc),
            ) from exc
        try:
            from app.api.graphql.guards import require_permission

            require_permission(access, Permission.ATTENDANCE_WRITE)
        except Exception as exc:  # noqa: BLE001 — GraphQLError PERMISSION_DENIED atau PermissionDenied
            raise HTTPException(status_code=403, detail=str(exc)) from exc

        def _gql_http(exc: Exception) -> HTTPException:
            code = (getattr(exc, "extensions", None) or {}).get("code")
            status = {
                "NOT_FOUND": 404, "PERMISSION_DENIED": 403,
                "BAD_REQUEST": 400, "PRECONDITION_FAILED": 412,
            }.get(code or "", 500)
            return HTTPException(status_code=status, detail=str(exc))

        ctype_hdr = (request.headers.get("content-type") or "").lower()
        if "multipart/form-data" not in ctype_hdr:
            raise HTTPException(status_code=400, detail="Gunakan multipart/form-data")
        try:
            form = await request.form()
        except Exception as exc:  # noqa: BLE001
            raise HTTPException(status_code=400, detail="Body multipart tidak valid") from exc
        class_id = str(form.get("classId") or form.get("class_id") or "").strip()
        date_s = str(form.get("date") or "").strip()
        session_id = str(form.get("sessionId") or form.get("session_id") or "").strip() or None
        upload = form.get("audio")
        if upload is None or isinstance(upload, str):
            raise HTTPException(status_code=400, detail="Field audio wajib diisi")
        try:
            _uuid.UUID(class_id)
        except ValueError as exc:
            raise HTTPException(status_code=400, detail="classId tidak valid") from exc
        try:
            _date.fromisoformat(date_s)
        except ValueError as exc:
            raise HTTPException(status_code=400, detail="date harus YYYY-MM-DD") from exc
        content_type = (getattr(upload, "content_type", None) or "").split(";")[0].strip().lower()
        if content_type and content_type not in ALLOWED_AUDIO_MIME and not content_type.startswith("audio/"):
            await upload.close()
            raise HTTPException(status_code=400, detail="Tipe audio tidak didukung")
        try:
            raw = await upload.read()
        finally:
            try:
                await upload.close()
            except Exception:  # noqa: BLE001
                pass
        if not raw:
            raise HTTPException(status_code=400, detail="Audio kosong")

        try:
            async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
                cls = await _att_class_access(conn, access, class_id)
                school_id = str(cls["school_id"])
                roster_rows = (await conn.execute(
                    _sa_text(
                        "SELECT st.id, st.full_name, st.preferred_name "
                        "FROM enrollments e JOIN students st ON st.id = e.student_id AND st.deleted_at IS NULL "
                        "WHERE e.class_id = :c AND e.status = 'active' ORDER BY st.full_name"
                    ),
                    {"c": class_id},
                )).mappings().all()
                if session_id:
                    raw_ses = await _att_fetch_raw(conn, session_id)
                    if raw_ses is None or str(raw_ses["class_id"]) != class_id:
                        raise HTTPException(status_code=404, detail="Sesi presensi tidak ditemukan di kelas ini")
        except HTTPException:
            raise
        except Exception as exc:  # noqa: BLE001
            raise _gql_http(exc) from exc

        try:
            cfg = await _att_cfg(ctx, access, school_id, [
                "attendance.voice_enabled",
                "attendance.voice_max_audio_mb",
                "attendance.voice_max_audio_seconds",
                "attendance.voice_rate_per_minute",
                "attendance.voice_require_consent",
                "attendance.voice_match_min_score",
                "attendance.voice_ambiguous_margin",
                "attendance.voice_status_lexicon",
            ])
        except Exception as exc:  # noqa: BLE001
            raise _gql_http(exc) from exc
        if not bool(cfg["attendance.voice_enabled"]):
            raise HTTPException(status_code=403, detail="Input presensi suara belum diaktifkan untuk sekolah ini")
        if bool(cfg["attendance.voice_require_consent"]):
            async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
                consented = (await conn.execute(
                    _sa_text(
                        "SELECT 1 FROM consent_records WHERE organization_id = :org AND school_id = :sc "
                        "AND consent_type = 'attendance_voice_policy' LIMIT 1"
                    ),
                    {"org": str(access.organization_id), "sc": school_id},
                )).first()
            if consented is None:
                raise HTTPException(
                    status_code=403,
                    detail="Persetujuan kebijakan suara sekolah belum dicatat oleh admin",
                )
        max_mb = max(1, int(cfg["attendance.voice_max_audio_mb"]))
        if len(raw) > max_mb * 1024 * 1024:
            raise HTTPException(status_code=413, detail=f"Ukuran audio maksimal {max_mb} MB")
        if not rate_allow(
            f"attendance_voice:{access.organization_id}:{access.user_id}",
            int(cfg["attendance.voice_rate_per_minute"]),
            60,
        ):
            raise HTTPException(status_code=429, detail="Terlalu banyak permintaan suara — coba lagi sebentar")
        max_seconds = max(5, int(cfg["attendance.voice_max_audio_seconds"]))

        roster = [
            {"id": str(r["id"]), "full_name": r["full_name"], "preferred_name": r["preferred_name"]}
            for r in roster_rows
        ]
        hints: list[str] = []
        for r in roster:
            hints.append(r["full_name"])
            if r["preferred_name"]:
                hints.append(r["preferred_name"])
        try:
            tr = await transcribe_audio(
                raw, content_type or None, language="id-ID", roster_hint=hints, max_seconds=max_seconds,
            )
        except SpeechError as exc:
            status = {
                "BAD_AUDIO": 400, "AUDIO_TOO_LONG": 422,
                "STT_TIMEOUT": 504, "STT_UNAVAILABLE": 503,
            }.get(exc.code, 500)
            raise HTTPException(status_code=status, detail=exc.message) from exc
        lexicon = cfg.get("attendance.voice_status_lexicon")
        parsed = parse_attendance_transcript(
            tr.text, roster,
            min_score=float(cfg["attendance.voice_match_min_score"]),
            margin=float(cfg["attendance.voice_ambiguous_margin"]),
            lexicon=lexicon if isinstance(lexicon, dict) else None,
            language=tr.language,
        )
        parsed["durationMs"] = tr.duration_ms
        parsed["provider"] = tr.provider
        try:
            from app.domains.tenant.services import audit as _audit

            _audit.audit(
                action="attendance.voice.parse",
                actor_user_id=access.user_id,
                organization_id=access.organization_id,
                school_id=_uuid.UUID(school_id),
                entity_type="classes",
                entity_id=_uuid.UUID(class_id),
                after={
                    "proposals": len(parsed["proposals"]),
                    "ambiguous": len(parsed["ambiguous"]),
                    "conflicts": len(parsed["conflicts"]),
                    "durationMs": tr.duration_ms,
                    "provider": tr.provider,
                },
            )
        except Exception:  # noqa: BLE001 — audit best-effort tidak boleh gagalkan respons
            pass
        logger.info(
            "attendance_voice_parse",
            provider=tr.provider, duration_ms=tr.duration_ms,
            proposals=len(parsed["proposals"]), ambiguous=len(parsed["ambiguous"]),
            conflicts=len(parsed["conflicts"]),
        )
        from app.services.product_events import emit as emit_product_event

        await emit_product_event(
            "attendance.voice.parse",
            organization_id=access.organization_id,
            user_id=access.user_id,
            properties={
                "provider": tr.provider,
                "duration_ms": tr.duration_ms,
                "proposals": len(parsed["proposals"]),
                "ambiguous": len(parsed["ambiguous"]),
                "conflicts": len(parsed["conflicts"]),
                "unrecognized": len(parsed["unrecognized"]),
                "ignored": len(parsed["ignored"]),
                "max_seconds": max_seconds,
            },
        )
        return parsed

    @application.post("/telemetry/client-error")
    async def client_error(request: Request) -> dict:
        """Terima laporan error client (tanpa PII) untuk observability."""
        try:
            body = await request.json()
        except Exception:  # noqa: BLE001
            body = {}
        pii = re.compile(r"[\w.+-]+@[\w-]+\.[\w.]+|\+?\d[\d\s-]{7,}\d")
        message = pii.sub("[redacted]", str(body.get("message") or ""))[:300]
        stack = pii.sub("[redacted]", str(body.get("stack") or ""))[:1500]
        path = str(body.get("path") or "")[:200]
        logger.warning("client_error", path=path, message=message, stack=stack[:500])
        return {"ok": True}

    application.mount("/uploads", StaticFiles(directory=str(upload_dir)), name="uploads")

    @application.post("/webhooks/midtrans/{subdomain}")
    async def midtrans_webhook(subdomain: str, request: Request) -> dict:
        """Webhook Midtrans per tenant: verifikasi signature dengan server key tenant."""

        from sqlalchemy import text as _sa_text
        from sqlalchemy.ext.asyncio import create_async_engine as _cae

        from app.db.tenant_router import router as _tenant_router
        from app.services.payments import verify_midtrans_signature
        from app.services.secrets import decrypt_secret

        try:
            body = await request.json()
        except Exception as exc:  # noqa: BLE001
            raise HTTPException(status_code=400, detail="Body tidak valid") from exc
        order_id = str(body.get("order_id") or "")
        status_code = str(body.get("status_code") or "")
        gross_amount = str(body.get("gross_amount") or "")
        signature = str(body.get("signature_key") or "")
        tx_status = str(body.get("transaction_status") or "")
        if not order_id or not signature:
            raise HTTPException(status_code=400, detail="Field wajib tidak lengkap")
        try:
            row = await _tenant_router.catalog.get_by_subdomain(subdomain.strip().lower())
        except Exception as exc:  # noqa: BLE001
            raise HTTPException(status_code=404, detail="Tenant tidak ditemukan") from exc
        if not row.is_active:
            raise HTTPException(status_code=403, detail="Tenant tidak aktif")
        base = settings().migration_url_tenant.replace("+psycopg", "+asyncpg").rsplit("/", 1)[0]
        engine = _cae(f"{base}/{row.db_name}")
        try:
            async with engine.begin() as conn:
                cred = (await conn.execute(
                    _sa_text("SELECT environment, server_key_ciphertext FROM payment_gateway_credentials WHERE organization_id = :org AND provider = 'midtrans'"),
                    {"org": str(row.id)},
                )).first()
                if cred is None:
                    raise HTTPException(status_code=404, detail="Kredensial gateway belum ada")
                server_key = decrypt_secret(cred[1], str(row.id), "midtrans", cred[0])
                if not verify_midtrans_signature(
                    order_id=order_id, status_code=status_code, gross_amount=gross_amount,
                    server_key=server_key, signature_key=signature,
                ):
                    raise HTTPException(status_code=403, detail="Signature tidak valid")
                tx = (await conn.execute(
                    _sa_text("SELECT id, student_bill_id, gross_amount, status FROM payment_gateway_transactions WHERE order_id = :o"),
                    {"o": order_id},
                )).first()
                if tx is None:
                    raise HTTPException(status_code=404, detail="Transaksi tidak ditemukan")
                if tx[3] == "paid" and tx_status in {"capture", "settlement"}:
                    return {"status": "ok", "duplicate": True}
                amount = int(tx[2])
                if float(gross_amount) < float(amount):
                    raise HTTPException(status_code=400, detail="Nominal tidak sesuai")
                new_status = "paid" if tx_status in {"capture", "settlement"} else ("failed" if tx_status in {"deny", "cancel", "expire", "failure"} else "pending")
                payment_id = None
                if new_status == "paid":
                    bill = (await conn.execute(
                        _sa_text(
                            "SELECT school_id, student_id, amount, discount_amount, credit_applied, paid_amount FROM student_bills WHERE id = :b"
                        ),
                        {"b": str(tx[1])},
                    )).first()
                    if bill is not None:
                        payment_id = uuid.uuid4()
                        await conn.execute(
                            _sa_text(
                                "INSERT INTO payments (id, school_id, student_bill_id, student_id, amount, method, reference_no, status, paid_at, notes) "
                                "VALUES (:id, :sc, :bill, :st, :amt, 'midtrans', :ref, 'verified', now(), :n)"
                            ),
                            {"id": str(payment_id), "sc": str(bill[0]), "bill": str(tx[1]), "st": str(bill[1]),
                             "amt": amount, "ref": order_id, "n": f"Midtrans {order_id}"},
                        )
                        new_paid = int(bill[5] or 0) + amount
                        net_due = max(0, int(bill[2]) - int(bill[3]) - int(bill[4]))
                        bill_status = "paid" if new_paid >= net_due else ("partial" if new_paid > 0 else "unpaid")
                        await conn.execute(
                            _sa_text("UPDATE student_bills SET paid_amount = :p, status = :st, updated_at = now() WHERE id = :b"),
                            {"p": new_paid, "st": bill_status, "b": str(tx[1])},
                        )
                await conn.execute(
                    _sa_text(
                        "UPDATE payment_gateway_transactions SET status = :st, provider_status = :ps, payment_id = COALESCE(:pid, payment_id), updated_at = now() WHERE id = :id"
                    ),
                    {"st": new_status, "ps": tx_status, "pid": str(payment_id) if payment_id else None, "id": str(tx[0])},
                )
        finally:
            await engine.dispose()
        return {"status": "ok"}

    @application.get("/events/chat")
    async def chat_events(request: Request) -> StreamingResponse:
        """SSE realtime chat (Bearer token); fallback polling di client bila putus."""
        import asyncio as _asyncio
        import json as _json

        from fastapi.responses import StreamingResponse as _SR

        from app.services.chat_broker import broker as _broker

        auth_header = request.headers.get("authorization") or ""
        if not auth_header.lower().startswith("bearer "):
            raise HTTPException(status_code=401, detail="Autentikasi diperlukan")
        token = auth_header.split(" ", 1)[1].strip()
        user_id = None
        try:
            from app.domains.tenant.services import auth as _auth_service
            from app.domains.tenant.services import hydra_auth as _hydra_auth
            if _hydra_auth.looks_like_legacy_jwt(token):
                payload = _auth_service.verify_access(token)
                user_id = str(payload.get("sub"))
            else:
                claims = _hydra_auth.verify_hydra_token(token)
                user_id = str(claims.get("sub") or claims.get("subject") or "")
        except Exception as exc:  # noqa: BLE001
            raise HTTPException(status_code=401, detail="Token tidak valid") from exc
        if not user_id:
            raise HTTPException(status_code=401, detail="Token tidak valid")
        async def gen():
            agen = _broker.listen(user_id)
            try:
                yield ": connected\n\n"
                while True:
                    if await request.is_disconnected():
                        break
                    try:
                        event = await _asyncio.wait_for(agen.__anext__(), timeout=10)
                        yield f"data: {_json.dumps(event)}\n\n"
                    except _asyncio.TimeoutError:
                        yield ": ping\n\n"
            finally:
                await agen.aclose()

        return _SR(gen(), media_type="text/event-stream", headers={"Cache-Control": "no-cache", "X-Accel-Buffering": "no"})

    @application.get("/healthz")
    def healthz() -> dict:
        return {"status": "ok", "env": settings().env}

    @application.get("/readyz")
    async def readyz() -> dict:
        out: dict = {"tenant": None, "platform": None}
        for name, engine in (("tenant", registry.tenant), ("platform", registry.platform)):
            try:
                async with engine.connect() as conn:
                    await conn.exec_driver_sql("SELECT 1")
                out[name] = "ok"
            except Exception as exc:  # pragma: no cover — infra down
                out[name] = f"error: {type(exc).__name__}"
        return out

    instrument_app(application)
    return application


app = create_app()
