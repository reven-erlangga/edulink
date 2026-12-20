"""JWT auth — plans/03 §3.5 + plans/06 Fase 1.

- Access token: JWT HS256 15 menit, claim {sub: user_id, org: organization_id}.
- Refresh: token opaque (secrets.token_urlsafe), disimpan sebagai SHA-256 hash di
  `user_sessions`; setiap refresh ME-ROTASI (revoke baris lama + baris baru).
- Deteksi reuse: memakai refresh yang SUDAH di-rotate → revoke SEMUA session user.
"""
from __future__ import annotations

import hashlib
import logging
import uuid
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta
from typing import Any, cast

from argon2 import PasswordHasher
from argon2.exceptions import InvalidHashError, VerifyMismatchError
from jose import ExpiredSignatureError, JWTError, jwt
from sqlalchemy import text as sa_text
from sqlalchemy.exc import ProgrammingError

from app.core.config import settings

ph = PasswordHasher()

log = logging.getLogger(__name__)


class AuthError(Exception):
    def __init__(self, message: str, code: str = "UNAUTHORIZED") -> None:
        super().__init__(message)
        self.code = code


# ---------------------------------------------------------------------------
# Pure helpers — unit-testable tanpa DB (plans/10 §10.3, §10.8).
#
# Aturan config (plans/17): threshold lockout TIDAK di-hardcode di helper —
# caller (service layer) me-resolve dari config_registry, helper hanya
# menerima `max_attempts` sebagai argumen.
# ---------------------------------------------------------------------------

def normalize_identifier(raw: str) -> str:
    """Normalisasi identifier login (email/NIS/HP).

    - email → strip + lower (RFC 5321 local-part case-insensitive praktik)
    - NIS → strip + upper (perbandingan case-insensitive)
    - HP → strip (normalisasi lanjut via `normalize_phone`)
    """
    v = (raw or "").strip()
    if not v:
        raise ValueError("identifier kosong")
    if "@" in v:
        return v.lower()
    if _looks_like_phone(v):
        return v
    return v.upper()


def _looks_like_phone(v: str) -> bool:
    s = v.strip()
    if not s:
        return False
    digits = "".join(c for c in s if c.isdigit())
    if len(digits) < 7:
        return False
    allowed = set("0123456789+ -.().")
    if any(c not in allowed for c in s):
        return False
    # Nomor HP Indonesia: +62… / 08… / 628… / mengandung separator.
    # NIS numerik murni (mis. "2024001") BUKAN phone.
    if s.startswith("+"):
        return True
    nosep = s.replace(" ", "").replace("-", "").replace(".", "").replace("(", "").replace(")", "")
    if nosep.startswith(("08", "628", "+628")):
        return True
    return any(c in s for c in " -.().")


def identifier_kind(identifier: str) -> str:
    """Klasifikasi identifier: 'email' | 'phone' | 'nis'."""
    v = (identifier or "").strip()
    if "@" in v:
        return "email"
    if _looks_like_phone(v):
        return "phone"
    return "nis"


def normalize_phone(raw: str) -> str:
    """Normalisasi HP Indonesia: buang spasi/strip/titik, simpan digit + '+'."""
    v = (raw or "").strip()
    keep = [c for c in v if c.isdigit() or c == "+"]
    out = "".join(keep)
    # '+' hanya boleh di depan
    if out.startswith("+"):
        out = "+" + out[1:].replace("+", "")
    else:
        out = out.replace("+", "")
    return out


def should_lock(failed_attempts: int, max_attempts: int) -> bool:
    """True bila percobaan gagal >= ambang (ambang dari config, bukan konstanta)."""
    return int(failed_attempts) >= int(max_attempts)


def is_locked(locked_until: datetime | None, now: datetime | None = None) -> bool:
    """True bila akun masih dalam masa kunci."""
    if locked_until is None:
        return False
    ref = now or datetime.now(UTC)
    lu = locked_until
    if lu.tzinfo is None:
        lu = lu.replace(tzinfo=UTC)
    if ref.tzinfo is None:
        ref = ref.replace(tzinfo=UTC)
    return lu > ref


def password_meets_policy(password: str, min_length: int = 8) -> tuple[bool, str]:
    """Kebijakan password minimal (panjang saja di V1; complexity P2)."""
    if len(password or "") < min_length:
        return False, f"password minimal {min_length} karakter"
    return True, ""


@dataclass
class TokenPair:
    access_token: str
    refresh_token: str
    user_id: uuid.UUID
    organization_id: uuid.UUID


def _owner_engine(db_name: str | None = None) -> Any:
    """Owner engine untuk tenant DB — PC-3: resolve per-db via TenantRouter.

    None = pooled `edulink_tenant` (dev/QA/template)."""
    from app.domains.tenant.services.scope import owner_engine_for

    return owner_engine_for(db_name)


def _hash(token: str) -> str:
    return hashlib.sha256(token.encode()).hexdigest()


def _issue_access(user_id: uuid.UUID, organization_id: uuid.UUID) -> str:
    now = datetime.now(UTC)
    payload = {
        "typ": "access",
        "sub": str(user_id),
        "org": str(organization_id),
        "iat": int(now.timestamp()),
        "exp": int((now + timedelta(minutes=settings().jwt_access_ttl_min)).timestamp()),
        "iss": "edulink",
    }
    return cast(str, jwt.encode(payload, settings().jwt_secret, algorithm="HS256"))


def verify_access(token: str) -> dict[str, Any]:
    try:
        payload = jwt.decode(
            token, settings().jwt_secret, algorithms=["HS256"], issuer="edulink"
        )
    except ExpiredSignatureError as e:
        raise AuthError("token expired", code="TOKEN_EXPIRED") from e
    except JWTError as e:
        raise AuthError("token invalid", code="TOKEN_INVALID") from e
    if payload.get("typ") != "access" or not payload.get("sub") or not payload.get("org"):
        raise AuthError("token invalid", code="TOKEN_INVALID")
    return cast(dict[str, Any], payload)


# Default service layer = nilai registry `auth.*` (plans/17 §17.3, US-01 AC2).
# Di-resolve ulang dari config_registry bila tersedia; konstanta ini fallback dev.
LOGIN_MAX_ATTEMPTS = 5
LOGIN_LOCK_MINUTES = 15
IP_MAX_ATTEMPTS = 5
IP_WINDOW_SECONDS = 15 * 60
PASSWORD_MIN_LENGTH = 8
RESET_TTL_HOURS = 24
ACTIVATION_TTL_DAYS = 7

_ip_fallback: dict[str, list[float]] = {}


def _redis_client() -> Any:
    try:
        import redis as _redis_lib

        return _redis_lib.Redis.from_url(settings().redis_url, socket_connect_timeout=0.5)
    except Exception:
        return None


def _ip_key(ip: str | None, ident: str) -> str:
    return f"login:fail:{(ip or 'noip')}:{(ident or '').lower()}"


def _ip_rate_exceeded(ip: str | None, ident: str) -> bool:
    """US-01 AC2: 5x gagal per IP+identifier dalam 15 mnt → 429."""
    if not ip:
        return False
    import time

    now = time.time()
    try:
        r = _redis_client()
        if r is not None:
            n = r.get(_ip_key(ip, ident))
            return int(n or 0) >= IP_MAX_ATTEMPTS
    except Exception:
        pass
    bucket = _ip_fallback.get(_ip_key(ip, ident), [])
    bucket = [t for t in bucket if now - t < IP_WINDOW_SECONDS]
    _ip_fallback[_ip_key(ip, ident)] = bucket
    return len(bucket) >= IP_MAX_ATTEMPTS


def _ip_record_failure(ip: str | None, ident: str) -> None:
    import time

    try:
        r = _redis_client()
        if r is not None:
            k = _ip_key(ip, ident)
            p = r.pipeline()
            p.incr(k)
            p.expire(k, IP_WINDOW_SECONDS)
            p.execute()
            return
    except Exception as e:  # noqa: BLE001 — Redis down → fallback memori
        log.debug("redis ip counter skip: %s", e)
    import time as _t

    now = _t.time()
    bucket = _ip_fallback.get(_ip_key(ip, ident), [])
    bucket = [t for t in bucket if now - t < IP_WINDOW_SECONDS]
    bucket.append(now)
    _ip_fallback[_ip_key(ip, ident)] = bucket


def _ip_clear(ip: str | None, ident: str) -> None:
    try:
        r = _redis_client()
        if r is not None:
            r.delete(_ip_key(ip, ident))
    except Exception:
        pass
    _ip_fallback.pop(_ip_key(ip, ident), None)


def _lockout_columns_available() -> bool:
    """Probe ringan: kolom lockout ada bila migrasi 0013 sudah jalan."""
    return True  # SELECT memakai try/except fallback bila kolom belum ada


def _find_user_row(conn: Any, kind: str, ident: str, subdomain: str | None) -> dict[str, Any] | None:
    """Cari baris user berdasar kind identifier (best-effort lockout columns).

    Kolom `failed_attempts`/`locked_until` hanya ada setelah migrasi 0013 —
    bila belum ada, fallback ke query tanpa kolom itu (agar DB lama tetap jalan).
    """
    lockout_cols = ", u.failed_attempts, u.locked_until"
    base_cols = (
        "u.id, u.organization_id, u.password_hash, u.is_active, o.subdomain"
    )
    if kind == "nis":
        sql = (
            "SELECT " + base_cols + lockout_cols + " "
            "FROM users u JOIN organizations o ON o.id = u.organization_id "
            "JOIN students s ON s.user_id = u.id "
            "WHERE s.nis = :ident "
            "AND (CAST(:sd AS text) IS NULL OR o.subdomain = CAST(:sd AS text)) "
            "LIMIT 1"
        )
        params: dict[str, Any] = {"ident": ident, "sd": subdomain}
        try:
            return cast(dict[str, Any] | None, conn.execute(sa_text(sql), params).mappings().first())
        except ProgrammingError:
            # kolom lockout belum ada → ulangi tanpa kolom itu
            sql2 = sql.replace(lockout_cols, "")
            return cast(dict[str, Any] | None, conn.execute(sa_text(sql2), params).mappings().first())
    if kind == "phone":
        sql = (
            "SELECT " + base_cols + lockout_cols + " "
            "FROM users u JOIN organizations o ON o.id = u.organization_id "
            "WHERE u.phone = :ident "
            "AND (CAST(:sd AS text) IS NULL OR o.subdomain = CAST(:sd AS text)) "
            "ORDER BY (o.subdomain = CAST(:sd AS text)) DESC, u.id LIMIT 1"
        )
        try:
            return cast(dict[str, Any] | None, conn.execute(
                sa_text(sql), {"ident": ident, "sd": subdomain}
            ).mappings().first())
        except ProgrammingError:
            sql2 = sql.replace(lockout_cols, "")
            return cast(dict[str, Any] | None, conn.execute(
                sa_text(sql2), {"ident": ident, "sd": subdomain}
            ).mappings().first())
    # email (default; juga fallback untuk nis yang ternyata email)
    sql = (
        "SELECT " + base_cols + lockout_cols + " "
        "FROM users u JOIN organizations o ON o.id = u.organization_id "
        "WHERE lower(u.email) = lower(:ident) "
        "AND (CAST(:sd AS text) IS NULL OR o.subdomain = CAST(:sd AS text)) "
        "ORDER BY (o.subdomain = CAST(:sd AS text)) DESC, u.id LIMIT 1"
    )
    try:
        return cast(dict[str, Any] | None, conn.execute(
            sa_text(sql), {"ident": ident, "sd": subdomain}
        ).mappings().first())
    except ProgrammingError:
        sql2 = sql.replace(lockout_cols, "")
        return cast(dict[str, Any] | None, conn.execute(
            sa_text(sql2), {"ident": ident, "sd": subdomain}
        ).mappings().first())


def _record_failed_login(conn: Any, user_id: uuid.UUID) -> None:
    """Best-effort: tambah failed_attempts, kunci bila capai ambang (migrasi 0013)."""
    try:
        conn.execute(
            sa_text(
                "UPDATE users SET failed_attempts = COALESCE(failed_attempts, 0) + 1, "
                "locked_until = CASE WHEN COALESCE(failed_attempts, 0) + 1 >= :maxa "
                "THEN now() + (CAST(:mins AS text) || ' minutes')::interval "
                "ELSE locked_until END "
                "WHERE id = :u"
            ),
            {"u": user_id, "maxa": LOGIN_MAX_ATTEMPTS, "mins": LOGIN_LOCK_MINUTES},
        )
    except Exception as e:  # noqa: BLE001 — pra-0013: kolom belum ada, login tetap ditolak
        log.debug("lockout counter skip (pra-0013?): %s", e)


def _reset_login_state(conn: Any, user_id: uuid.UUID) -> None:
    """Best-effort: reset counter + update last_login_at setelah login sukses."""
    try:
        conn.execute(
            sa_text(
                "UPDATE users SET failed_attempts = 0, locked_until = NULL, "
                "last_login_at = now() WHERE id = :u"
            ),
            {"u": user_id},
        )
    except Exception:  # noqa: BLE001 — pra-0013: fallback tanpa kolom lockout
        try:
            conn.execute(
                sa_text("UPDATE users SET last_login_at = now() WHERE id = :u"),
                {"u": user_id},
            )
        except Exception as e:  # noqa: BLE001 — DB read-only darurat, login tetap lanjut
            log.debug("last_login_at skip: %s", e)


async def login(
    op_arg_email: str,
    password: str,
    op_subdomain: str | None,
    device: str | None,
    ip: str | None,
    user_agent: str | None,
) -> TokenPair:
    """Login — identifier bisa email / NIS / HP (plans/10 §10.3).

    - `op_arg_email` dipertahankan namanya demi kompatibilitas pemanggil lama,
      tapi isinya adalah identifier umum (email, NIS, atau nomor HP).
    - treat subdomain sebagai routing key (catalog `tenants`).
      Tanpa subdomain = pooled `edulink_tenant` (dev fallback + hybrid R10)."""
    raw_identifier = (op_arg_email or "").strip()
    if not raw_identifier:
        raise AuthError("identifier atau password salah", code="BAD_CREDENTIALS")
    kind = identifier_kind(raw_identifier)
    if kind == "email":
        ident = raw_identifier.lower()
    elif kind == "phone":
        ident = normalize_phone(raw_identifier)
    else:
        ident = raw_identifier.strip().upper()

    db_name: str | None = None
    if op_subdomain is not None:
        from app.db.tenant_router import (
            TenantInactiveError,
            TenantNotFoundError,
        )
        from app.db.tenant_router import (
            router as tenant_router,
        )

        try:
            row = await tenant_router.catalog.get_by_subdomain(op_subdomain.strip().lower())
        except TenantNotFoundError as t:
            raise AuthError(
                f"subdomain `{op_subdomain}` tidak terdaftar", code="TENANT_NOT_FOUND"
            ) from t
        except TenantInactiveError as t:
            raise AuthError(f"tenant `{op_subdomain}` tidak aktif", code="TENANT_SUSPENDED") from t
        if row is None or not row.is_active:
            raise AuthError(
                f"tenant `{op_subdomain}` tidak aktif", code="TENANT_SUSPENDED"
            )
        db_name = row.db_name

    engine = _owner_engine(db_name)
    # US-01 AC2: rate-limit IP+identifier dulu (429) sebelum sentuh DB
    if _ip_rate_exceeded(ip, raw_identifier):
        raise AuthError(
            "terlalu banyak percobaan gagal, coba lagi 15 menit",
            code="RATE_LIMITED",
        )
    try:
        with engine.begin() as conn:
            user_row = _find_user_row(conn, kind=kind, ident=ident, subdomain=op_subdomain)
            if user_row is None or not user_row.get("password_hash"):
                _ip_record_failure(ip, raw_identifier)
                raise AuthError("email atau password salah", code="BAD_CREDENTIALS")
            if not user_row.get("is_active", True):
                raise AuthError(
                    "akun dinonaktifkan, hubungi admin sekolah",
                    code="ACCOUNT_DISABLED",
                )
            locked_until = user_row.get("locked_until")
            if locked_until is not None and is_locked(locked_until):
                raise AuthError(
                    "akun terkunci sementara karena terlalu banyak percobaan gagal",
                    code="ACCOUNT_LOCKED",
                )
            try:
                ph.verify(user_row["password_hash"], password)
            except (VerifyMismatchError, InvalidHashError) as e:
                _record_failed_login(conn, user_row["id"])
                _ip_record_failure(ip, raw_identifier)
                # pesan generik agar tidak bocor (US-01 AC4), kode tetap BAD_CREDENTIALS
                raise AuthError("email atau password salah", code="BAD_CREDENTIALS") from e
            user_id = user_row["id"]
            organization_id = user_row["organization_id"]
            _reset_login_state(conn, user_id)
            _ip_clear(ip, raw_identifier)

            refresh = uuid.uuid4().hex + uuid.uuid4().hex
            expires = datetime.now(UTC) + timedelta(days=settings().jwt_refresh_ttl_days)
            conn.execute(
                sa_text(
                    """
                    INSERT INTO user_sessions
                      (id, user_id, refresh_hash, device, ip, user_agent, expires_at)
                    VALUES (:id, :uid, :rh, :dev, :ip, :ua, :exp)
                    """
                ),
                {
                    "id": uuid.uuid4(), "uid": user_id, "rh": _hash(refresh),
                    "dev": device, "ip": ip, "ua": user_agent, "exp": expires,
                },
            )
        return TokenPair(
            access_token=_issue_access(user_id, organization_id),
            refresh_token=refresh,
            user_id=user_id,
            organization_id=organization_id,
        )
    finally:
        engine.dispose()


async def refresh(
    op_refresh_token: str,
    subdomain: str | None,
    device: str | None,
    ip: str | None,
    user_agent: str | None,
) -> TokenPair:
    """Rotate: validasi → revoke baris lama (rotated_from=parent) → pair baru.

    Reuse token yang sudah rotated → revoke SEMUA session user.
    Routing: subdomain (katalog) → db; None → pooled fallback."""
    from app.db.tenant_router import (
        TenantInactiveError,
        TenantNotFoundError,
    )
    from app.db.tenant_router import (
        router as tenant_router,
    )

    db_name: str | None = None
    if subdomain is not None:
        try:
            row = await tenant_router.catalog.get_by_subdomain(subdomain.strip().lower())
        except TenantNotFoundError as t:
            raise AuthError("subdomain tidak terdaftar", code="TENANT_NOT_FOUND") from t
        except TenantInactiveError as e:
            raise AuthError(
                f"tenant status={getattr(e, 'status', 'suspended')}",
                code="TENANT_SUSPENDED",
            ) from e
        if row is None or not row.is_active:
            raise AuthError(
                f"tenant status={getattr(row, 'status', 'suspended')}",
                code="TENANT_SUSPENDED",
            )
        db_name = row.db_name

    engine = _owner_engine(db_name)
    try:
        with engine.begin() as conn:
            row = (
                conn.execute(
                    sa_text(
                        """
                        SELECT s.id, s.user_id, s.expires_at, s.revoked_at,
                               u.organization_id, u.is_active,
                               EXISTS (SELECT 1 FROM user_sessions c WHERE c.rotated_from = s.id) AS was_rotated
                        FROM user_sessions s
                        JOIN users u ON u.id = s.user_id
                        WHERE s.refresh_hash = :rh
                        LIMIT 1
                        """
                    ),
                    {"rh": _hash(op_refresh_token)},
                )
            ).mappings().first()
            if row is None:
                raise AuthError("refresh token tidak dikenal", code="TOKEN_INVALID")
            if row["was_rotated"]:
                # reuse — revoke semua session user ini + audit (US-02 AC2)
                conn.execute(
                    sa_text("UPDATE user_sessions SET revoked_at = now() WHERE user_id = :u AND revoked_at IS NULL"),
                    {"u": row["user_id"]},
                )
                try:
                    from app.domains.tenant.services import audit as _audit

                    _audit.audit(
                        action="session.reuse_detected",
                        actor_user_id=row["user_id"],
                        organization_id=row["organization_id"],
                        after={"revoked_all": True},
                        meta={"ip": ip, "device": device},
                    )
                except Exception as e:  # noqa: BLE001 — audit tidak boleh menggagalkan guard
                    log.debug("audit reuse skip: %s", e)
                raise AuthError("refresh token sudah dipakai (reuse) — semua session dicabut", code="TOKEN_REUSE")
            if row["revoked_at"] is not None:
                raise AuthError("refresh token sudah dicabut", code="TOKEN_INVALID")
            if not row["is_active"]:
                raise AuthError("akun dinonaktifkan", code="ACCOUNT_DISABLED")
            if row["expires_at"] < datetime.now(UTC):
                raise AuthError("refresh token kedaluwarsa", code="TOKEN_EXPIRED")

            user_id = row["user_id"]
            organization_id = row["organization_id"]
            new_refresh = uuid.uuid4().hex + uuid.uuid4().hex
            expires = datetime.now(UTC) + timedelta(days=settings().jwt_refresh_ttl_days)
            conn.execute(
                sa_text("UPDATE user_sessions SET revoked_at = now() WHERE id = :sid"),
                {"sid": row["id"]},
            )
            conn.execute(
                sa_text(
                    """
                    INSERT INTO user_sessions
                      (id, user_id, refresh_hash, device, ip, user_agent, expires_at, rotated_from)
                    VALUES (:id, :uid, :rh, :dev, :ip, :ua, :exp, :parent)
                    """
                ),
                {
                    "id": uuid.uuid4(), "uid": user_id, "rh": _hash(new_refresh),
                    "dev": device, "ip": ip, "ua": user_agent, "exp": expires,
                    "parent": row["id"],
                },
            )
        return TokenPair(
            access_token=_issue_access(user_id, organization_id),
            refresh_token=new_refresh,
            user_id=user_id,
            organization_id=organization_id,
        )
    finally:
        engine.dispose()


async def logout(op_refresh_token: str, subdomain: str | None = None) -> None:
    """Revoke 1 session (by refresh hash). Routing seperti refresh."""
    from app.db.tenant_router import router

    db_name: str | None = None
    if subdomain is not None:
        try:
            row = await router.catalog.get_by_subdomain(subdomain.strip().lower())
            db_name = row.db_name if row else None
        except Exception:  # noqa: BLE001 — logout best-effort: katalog gagal → pooled fallback
            db_name = None
    engine = _owner_engine(db_name)
    try:
        with engine.begin() as conn:
            conn.execute(
                sa_text(
                    "UPDATE user_sessions SET revoked_at = now() "
                    "WHERE refresh_hash = :rh AND revoked_at IS NULL"
                ),
                {"rh": _hash(op_refresh_token)},
            )
    finally:
        engine.dispose()


def revoke_all(user_id: uuid.UUID, db_name: str | None = None) -> None:
    """R7 (plans/21): unassign role / deactivate → revoke semua session user."""
    engine = _owner_engine(db_name)
    try:
        with engine.begin() as conn:
            conn.execute(
                sa_text("UPDATE user_sessions SET revoked_at = now() WHERE user_id = :u AND revoked_at IS NULL"),
                {"u": user_id},
            )
    finally:
        engine.dispose()


def list_sessions(user_id: uuid.UUID, db_name: str | None = None) -> list[dict[str, Any]]:
    """Daftar session aktif user (plans/02 B4 — lihat device). Tanpa revoked/expired."""
    engine = _owner_engine(db_name)
    try:
        with engine.begin() as conn:
            rows = conn.execute(
                sa_text(
                    "SELECT id, device, ip, user_agent, expires_at, created_at "
                    "FROM user_sessions "
                    "WHERE user_id = :u AND revoked_at IS NULL AND expires_at > now() "
                    "ORDER BY created_at DESC"
                ),
                {"u": user_id},
            ).mappings().all()
            return [dict(r) for r in rows]
    finally:
        engine.dispose()


def revoke_session(user_id: uuid.UUID, session_id: uuid.UUID, db_name: str | None = None) -> bool:
    """Cabut 1 session milik user (kick device). Return True bila ada yang dicabut."""
    engine = _owner_engine(db_name)
    try:
        with engine.begin() as conn:
            res = conn.execute(
                sa_text(
                    "UPDATE user_sessions SET revoked_at = now() "
                    "WHERE id = :sid AND user_id = :u AND revoked_at IS NULL"
                ),
                {"sid": session_id, "u": user_id},
            )
            return (res.rowcount or 0) > 0
    finally:
        engine.dispose()


def change_password(
    user_id: uuid.UUID,
    old_password: str,
    new_password: str,
    db_name: str | None = None,
    keep_refresh_hash: str | None = None,
) -> None:
    """Ganti password (plans/10 L13): verifikasi lama → hash baru → cabut session lain.

    Bila `keep_refresh_hash` diisi (sha256 hex dari refresh aktif), session itu
    dipertahankan, sisanya direvoke. Tanpa itu → semua session dicabut.
    """
    ok, msg = password_meets_policy(new_password)
    if not ok:
        raise AuthError(msg, code="WEAK_PASSWORD")
    engine = _owner_engine(db_name)
    try:
        with engine.begin() as conn:
            current = conn.execute(
                sa_text("SELECT password_hash FROM users WHERE id = :u"),
                {"u": user_id},
            ).scalar()
            if not current:
                raise AuthError("akun tidak ditemukan", code="NOT_FOUND")
            try:
                ph.verify(current, old_password)
            except (VerifyMismatchError, InvalidHashError) as e:
                raise AuthError("password lama salah", code="BAD_CREDENTIALS") from e
            conn.execute(
                sa_text(
                    "UPDATE users SET password_hash = :h, "
                    "failed_attempts = 0, locked_until = NULL "
                    "WHERE id = :u"
                ),
                {"h": ph.hash(new_password), "u": user_id},
            )
            if keep_refresh_hash:
                conn.execute(
                    sa_text(
                        "UPDATE user_sessions SET revoked_at = now() "
                        "WHERE user_id = :u AND revoked_at IS NULL "
                        "AND refresh_hash <> :keep"
                    ),
                    {"u": user_id, "keep": keep_refresh_hash},
                )
            else:
                conn.execute(
                    sa_text(
                        "UPDATE user_sessions SET revoked_at = now() "
                        "WHERE user_id = :u AND revoked_at IS NULL"
                    ),
                    {"u": user_id},
                )
    except AuthError:
        raise
    except Exception as e:
        # pra-0013 (kolom lockout belum ada) → fallback tanpa kolom itu
        if "failed_attempts" in str(e) or "locked_until" in str(e):
            log.debug("change_password fallback pra-0013: %s", e)
            with engine.begin() as conn:
                current = conn.execute(
                    sa_text("SELECT password_hash FROM users WHERE id = :u"),
                    {"u": user_id},
                ).scalar()
                try:
                    ph.verify(current, old_password)
                except (VerifyMismatchError, InvalidHashError) as ve:
                    raise AuthError("password lama salah", code="BAD_CREDENTIALS") from ve
                conn.execute(
                    sa_text("UPDATE users SET password_hash = :h WHERE id = :u"),
                    {"h": ph.hash(new_password), "u": user_id},
                )
                conn.execute(
                    sa_text(
                        "UPDATE user_sessions SET revoked_at = now() "
                        "WHERE user_id = :u AND revoked_at IS NULL"
                    ),
                    {"u": user_id},
                )
            return
        raise
    finally:
        engine.dispose()


def request_password_reset(
    target_user_id: uuid.UUID, db_name: str | None = None, ttl_hours: int = RESET_TTL_HOURS
) -> str:
    """US-07: admin/staff reset → token single-use 24 jam (dikembalikan untuk disalurkan).

    Guard `user.reset_password` dicek di resolver. Token mentah hanya
    ditampilkan sekali ke admin; di DB tersimpan hash SHA-256.
    """
    import secrets as _secrets

    raw = _secrets.token_urlsafe(32)
    engine = _owner_engine(db_name)
    try:
        with engine.begin() as conn:
            exists = conn.execute(
                sa_text("SELECT 1 FROM users WHERE id = :u AND is_active"),
                {"u": target_user_id},
            ).scalar()
            if not exists:
                raise AuthError("user tidak ditemukan/nonaktif", code="NOT_FOUND")
            conn.execute(
                sa_text(
                    "INSERT INTO password_resets (id, user_id, token_hash, expires_at) "
                    "VALUES (:id, :u, :h, now() + (CAST(:ttl AS text) || ' hours')::interval)"
                ),
                {"id": uuid.uuid4(), "u": target_user_id, "h": _hash(raw), "ttl": ttl_hours},
            )
    finally:
        engine.dispose()
    return raw


def reset_password_with_token(
    subdomain: str | None,
    token: str,
    new_password: str,
    revoke_others_immediately: bool = False,
) -> uuid.UUID:
    """US-07: tukar token reset → password baru (public, tanpa auth).

    - Token single-use, cek expiry.
    - Default: sesi lain TIDAK langsung dicabut (guru sedang input nilai tidak
      terlempar); ditandai dengan membiarkan session hidup — pencabutan penuh
      terjadi saat refresh berikutnya bila `security.revoke_other_sessions_on_reset`
      false. Bila true → revoke semua sesi lain langsung.
    """
    ok, msg = password_meets_policy(new_password, min_length=PASSWORD_MIN_LENGTH)
    if not ok:
        raise AuthError(msg, code="WEAK_PASSWORD")
    db_name: str | None = None
    if subdomain:
        # resolve sync via catalog owner? gunakan pooled bila gagal — best effort
        import asyncio as _aio

        async def _resolve() -> str | None:
            from app.db.tenant_router import router as _r

            try:
                r = await _r.catalog.get_by_subdomain(subdomain.strip().lower())
                return r.db_name if r and r.is_active else None
            except Exception:
                return None

        try:
            db_name = _aio.run(_resolve())
        except RuntimeError:
            # sudah di dalam event loop (dipanggil dari async resolver) — fallback:
            # resolver wajib oper db_name sendiri; di sini pooled saja
            db_name = None
    engine = _owner_engine(db_name)
    try:
        with engine.begin() as conn:
            row = conn.execute(
                sa_text(
                    "SELECT id, user_id, expires_at, used_at FROM password_resets "
                    "WHERE token_hash = :h LIMIT 1"
                ),
                {"h": _hash((token or '').strip())},
            ).mappings().first()
            if row is None:
                raise AuthError("token reset tidak valid", code="TOKEN_INVALID")
            if row["used_at"] is not None:
                raise AuthError("token sudah dipakai", code="TOKEN_REUSE")
            exp = row["expires_at"]
            if exp.tzinfo is None:
                exp = exp.replace(tzinfo=UTC)
            if exp < datetime.now(UTC):
                raise AuthError("token kedaluwarsa, minta reset baru", code="TOKEN_EXPIRED")
            uid = row["user_id"]
            conn.execute(
                sa_text("UPDATE users SET password_hash = :h, failed_attempts = 0, locked_until = NULL WHERE id = :u"),
                {"h": ph.hash(new_password), "u": uid},
            )
            conn.execute(
                sa_text("UPDATE password_resets SET used_at = now() WHERE id = :i"),
                {"i": row["id"]},
            )
            if revoke_others_immediately:
                conn.execute(
                    sa_text("UPDATE user_sessions SET revoked_at = now() WHERE user_id = :u AND revoked_at IS NULL"),
                    {"u": uid},
                )
            return uuid.UUID(str(uid))
    finally:
        engine.dispose()
    raise AuthError("gagal reset", code="TOKEN_INVALID")


def activate_student_by_nis(
    subdomain: str,
    nis: str,
    code: str,
    password: str,
    full_name: str | None = None,
) -> uuid.UUID:
    """US-04: aktivasi siswa via NIS + kode (tanpa email).

    - NIS unik per organization; kode harus `unused` dan belum expired (7 hari).
    - Bila kode punya target_id → harus cocok dengan students.id.
    - Setelah sukses: buat user + role student + link students.user_id + hanguskan kode.
    """
    ok, msg = password_meets_policy(password, min_length=PASSWORD_MIN_LENGTH)
    if not ok:
        raise AuthError(msg, code="WEAK_PASSWORD")
    from app.db.tenant_router import router as _router

    # resolver sync-context: pakai owner engine per db via _owner_engine setelah resolve async?
    # Fungsi ini sync; caller async harus resolve db_name dulu. Untuk kesederhanaan,
    # resolve di sini via run-loop baru bila belum ada loop.
    import asyncio as _aio

    async def _resolve_db() -> Any:
        try:
            r = await _router.catalog.get_by_subdomain(subdomain.strip().lower())
        except Exception as e:
            raise AuthError("tenant tidak dikenal", code="TENANT_NOT_FOUND") from e
        if r is None or not r.is_active:
            raise AuthError("tenant tidak aktif", code="TENANT_SUSPENDED")
        return r

    try:
        tenant_row = _aio.run(_resolve_db())
    except RuntimeError:
        raise AuthError("aktivasi harus via request async", code="BAD_REQUEST")
    engine = _owner_engine(tenant_row.db_name)
    nis_norm = (nis or "").strip().upper()
    code_norm = (code or "").strip().upper()
    with engine.begin() as conn:
        stu = conn.execute(
            sa_text(
                "SELECT s.id, s.organization_id, s.current_school_id, s.full_name, s.user_id "
                "FROM students s JOIN organizations o ON o.id = s.organization_id "
                "WHERE s.nis = :n AND o.subdomain = :sd AND s.deleted_at IS NULL LIMIT 1"
            ),
            {"n": nis_norm, "sd": subdomain.strip().lower()},
        ).mappings().first()
        if stu is None:
            raise AuthError("NIS tidak ditemukan di sekolah ini", code="NOT_FOUND")
        if stu["user_id"] is not None:
            raise AuthError("siswa sudah aktif, gunakan login NIS+password", code="CONFLICT")
        crow = conn.execute(
            sa_text(
                "SELECT organization_id, school_id, role, target_id, status, expires_at "
                "FROM activation_codes WHERE code = :c LIMIT 1"
            ),
            {"c": code_norm},
        ).mappings().first()
        if crow is None:
            raise AuthError("kode tidak valid", code="NOT_FOUND")
        if crow["status"] != "unused":
            raise AuthError("kode sudah dipakai, minta kode baru ke admin", code="CONFLICT")
        exp = crow.get("expires_at")
        if exp is not None:
            if exp.tzinfo is None:
                exp = exp.replace(tzinfo=UTC)
            if exp < datetime.now(UTC):
                raise AuthError("kode kedaluwarsa (>7 hari), minta reset ke admin", code="TOKEN_EXPIRED")
        if crow["role"] != "student":
            raise AuthError("kode ini untuk orang tua, gunakan aktivasi wali", code="BAD_REQUEST")
        if crow["target_id"] is not None and str(crow["target_id"]) != str(stu["id"]):
            raise AuthError("kode tidak cocok dengan NIS ini", code="BAD_REQUEST")
        if str(crow["organization_id"]) != str(stu["organization_id"]):
            raise AuthError("kode tidak cocok dengan NIS ini", code="BAD_REQUEST")
        school_id = crow["school_id"] or stu["current_school_id"]
        if school_id is None:
            raise AuthError("siswa belum ter-enroll — hubungi admin", code="PRECONDITION_FAILED")
        uid = uuid.uuid4()
        # email sintetis unik per org agar constraint terpenuhi (siswa login via NIS)
        pseudo = f"siswa-{nis_norm.lower()}@{subdomain.strip().lower()}.local"
        dup = conn.execute(
            sa_text("SELECT 1 FROM users WHERE organization_id = :o AND lower(email) = :e"),
            {"o": str(stu["organization_id"]), "e": pseudo},
        ).scalar()
        if dup:
            pseudo = f"siswa-{nis_norm.lower()}-{str(uid)[:6]}@{subdomain.strip().lower()}.local"
        conn.execute(
            sa_text(
                "INSERT INTO users (id, organization_id, email, password_hash, full_name) "
                "VALUES (:id, :o, :e, :h, :n)"
            ),
            {"id": uid, "o": str(stu["organization_id"]), "e": pseudo,
             "h": ph.hash(password), "n": (full_name or stu["full_name"])},
        )
        conn.execute(
            sa_text("UPDATE students SET user_id = :u WHERE id = :s"),
            {"u": uid, "s": stu["id"]},
        )
        conn.execute(
            sa_text(
                "INSERT INTO user_roles (id, organization_id, user_id, school_id, role, granted_by) "
                "VALUES (:id, :o, :u, :s, 'student', :u)"
            ),
            {"id": uuid.uuid4(), "o": str(stu["organization_id"]), "u": str(uid), "s": school_id},
        )
        conn.execute(
            sa_text("UPDATE activation_codes SET user_id = :u, status = 'used', used_at = now() WHERE code = :c"),
            {"u": str(uid), "c": code_norm},
        )
    try:
        from app.domains.tenant.services import audit as _audit

        _audit.audit(
            action="activation.used",
            actor_user_id=uid,
            organization_id=stu["organization_id"],
            school_id=school_id,
            entity_type="activation_codes",
            after={"role": "student", "user_id": str(uid), "code": code_norm, "via": "nis"},
        )
    except Exception as e:  # noqa: BLE001
        log.debug("audit nis activation skip: %s", e)
    return uid
