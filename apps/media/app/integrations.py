"""HTTP gateways to academic/platform services plus in-process rate limiter."""
from __future__ import annotations

import logging
import threading
import time
from typing import Any

import requests

from app.config import Config
from app.errors import forbidden, service_unavailable

log = logging.getLogger("media.integrations")


class RateLimiter:
    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._hits: dict[str, list[float]] = {}

    def allow(self, key: str, limit: int, window_seconds: int = 60) -> bool:
        if limit <= 0:
            return True
        now = time.monotonic()
        cutoff = now - max(1, window_seconds)
        with self._lock:
            hits = [t for t in self._hits.get(key, []) if t > cutoff]
            if len(hits) >= limit:
                self._hits[key] = hits
                return False
            hits.append(now)
            self._hits[key] = hits
            if len(self._hits) > 5000:
                for k in [k for k, v in self._hits.items() if not v or v[-1] <= cutoff]:
                    self._hits.pop(k, None)
            return True

    def reset(self) -> None:
        with self._lock:
            self._hits.clear()


class AcademicGateway:
    """HTTP adapter for academic service class/roster/subject lookups."""

    def __init__(self, base_url: str, timeout_seconds: int = 5) -> None:
        self.base_url = base_url.rstrip("/")
        self.timeout = max(1, int(timeout_seconds))

    def _get(self, token: str, path: str, params: dict[str, Any] | None = None) -> tuple[int, Any]:
        if not self.base_url:
            raise service_unavailable("Layanan akademik belum dikonfigurasi")
        headers = {"Accept": "application/json"}
        if token:
            headers["Authorization"] = f"Bearer {token}"
        try:
            resp = requests.get(
                f"{self.base_url}{path}", headers=headers, params=params, timeout=self.timeout,
            )
        except Exception as exc:  # noqa: BLE001
            log.warning("academic request failed %s: %s", path, exc)
            raise service_unavailable("Layanan akademik tidak tersedia") from exc
        try:
            data = resp.json() if resp.content else None
        except ValueError:
            data = None
        return resp.status_code, data

    def get_class(self, token: str, class_id: str) -> dict[str, Any] | None:
        status, data = self._get(token, f"/api/v1/classes/{class_id}")
        if status == 404:
            return None
        if status == 403:
            raise forbidden("Kelas tidak ditemukan / di luar scope")
        if status < 200 or status >= 300 or not isinstance(data, dict):
            raise service_unavailable("Layanan akademik tidak tersedia")
        detail = data.get("detail") if isinstance(data.get("detail"), dict) else data
        return dict(detail or {})

    def subject_exists(self, token: str, subject_id: str) -> bool:
        status, data = self._get(token, "/api/v1/subjects")
        if status == 404:
            return False
        if status < 200 or status >= 300 or not isinstance(data, dict):
            raise service_unavailable("Layanan akademik tidak tersedia")
        items = data.get("items") or []
        return any(isinstance(item, dict) and str(item.get("id")) == str(subject_id) for item in items)

    def get_roster(self, token: str, class_id: str) -> list[dict[str, Any]] | None:
        status, data = self._get(token, f"/api/v1/attendance/classes/{class_id}/roster")
        if status == 404:
            return None
        if status == 403:
            raise forbidden("Akses roster kelas ditolak")
        if status < 200 or status >= 300 or not isinstance(data, dict):
            raise service_unavailable("Layanan akademik tidak tersedia")
        items = data.get("items") or []
        out: list[dict[str, Any]] = []
        for item in items:
            if not isinstance(item, dict):
                continue
            out.append({
                "id": str(item.get("student_id") or item.get("id") or ""),
                "full_name": str(item.get("full_name") or "Siswa"),
                "preferred_name": item.get("preferred_name"),
                "nis": str(item.get("nis") or ""),
                "user_id": item.get("user_id"),
            })
        return out

    def get_session(self, token: str, session_id: str) -> dict[str, Any] | None:
        status, data = self._get(token, f"/api/v1/attendance/sessions/{session_id}")
        if status == 404:
            return None
        if status == 403:
            raise forbidden("Sesi presensi tidak dapat diakses")
        if status < 200 or status >= 300 or not isinstance(data, dict):
            raise service_unavailable("Layanan akademik tidak tersedia")
        return dict(data)


class PlatformGateway:
    """HTTP adapter for platform school-settings config + voice consent."""

    def __init__(self, base_url: str, timeout_seconds: int = 5) -> None:
        self.base_url = base_url.rstrip("/")
        self.timeout = max(1, int(timeout_seconds))

    def _get(self, token: str, path: str, params: dict[str, Any] | None = None) -> Any:
        if not self.base_url:
            return None
        headers = {"Accept": "application/json"}
        if token:
            headers["Authorization"] = f"Bearer {token}"
        try:
            resp = requests.get(
                f"{self.base_url}{path}", headers=headers, params=params, timeout=self.timeout,
            )
        except Exception as exc:  # noqa: BLE001
            log.warning("platform request failed %s: %s", path, exc)
            return None
        if resp.status_code < 200 or resp.status_code >= 300:
            return None
        try:
            return resp.json() if resp.content else None
        except ValueError:
            return None

    def get_config(self, token: str, school_id: str | None = None) -> dict[str, Any]:
        params = {"school_id": school_id} if school_id else None
        data = self._get(token, "/api/v1/school-settings/config", params)
        if not isinstance(data, dict):
            return {}
        out: dict[str, Any] = {}
        for item in data.get("items") or []:
            if isinstance(item, dict) and item.get("key"):
                out[str(item["key"])] = item.get("value")
        return out

    def get_voice_consent(self, token: str, school_id: str) -> bool:
        data = self._get(token, f"/api/v1/school-settings/voice-consent/{school_id}")
        if not isinstance(data, dict):
            return False
        return bool(data.get("consented"))


def build_gateways(cfg: Config) -> tuple[AcademicGateway, PlatformGateway]:
    return (
        AcademicGateway(cfg.academic_url, cfg.gateway_timeout_seconds),
        PlatformGateway(cfg.platform_url, cfg.gateway_timeout_seconds),
    )
