"""Config resolution engine — plans/17 §17.2.

Lapis resolusi (prioritas: makin spesifik makin menang):
    platform (registry default) → plan → organization → school
    → class → subject(class_subject) → user

Aturan wajib: **nol angka bisnis di kode** — semua nilai bisnis lewat sini.
RLS membatasi baris overrides yang visible per org/school; engine hanya layering.
"""
from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any, Protocol

VALUE_TYPES = ("int", "float", "bool", "string", "jsonb", "enum")
SCOPE_PRIORITY: tuple[str, ...] = (
    "platform", "plan", "organization", "school", "class", "subject", "user",
)


class ConfigError(Exception):
    """Key tak terdaftar / nilai invalid — 500-level untuk developer, bukan user UI."""


@dataclass
class ConfigContext:
    """Identitas scope request — dibangun dari api context (Fase 1)."""

    organization_id: str | None = None
    plan_id: str | None = None
    school_id: str | None = None
    class_id: str | None = None
    subject_id: str | None = None
    class_subject_id: str | None = None
    user_id: str | None = None

    def ids(self) -> dict[str, str | None]:
        return {
            "plan_id": self.plan_id,
            "organization_id": self.organization_id,
            "school_id": self.school_id,
            "class_id": self.class_id,
            "subject_id": self.subject_id,
            "class_subject_id": self.class_subject_id,
            "user_id": self.user_id,
        }


class ConfigRepository(Protocol):
    """Repo implementasi SQLAlchemy; test memakai fake."""

    async def default_of(self, key: str) -> dict | None:
        """Return {"value_type": str, "default_value": Any, "allowed_values": list|None} atau None."""
        ...

    async def overrides_for(
        self, ctx_ids: dict[str, str | None]
    ) -> dict[str, list[tuple[str, str | None, Any]]]:
        """Return {key: [(scope, scope_id, value), ...]} — scope_id untuk validasi ctx."""
        ...


def _coerce(value_type: str, value: Any, allowed: list[str] | None) -> Any:
    try:
        if value_type == "bool":
            if isinstance(value, bool):
                return value
            s = str(value).strip().lower()
            if s in ("true", "1", "yes", "on"):
                return True
            if s in ("false", "0", "no", "off"):
                return False
            raise ValueError(value)
        if value_type == "int":
            return int(value)
        if value_type == "float":
            return float(value)
        if value_type == "enum":
            if allowed is not None and str(value) not in allowed:
                raise ValueError(f"bukan di allowed_values {allowed}: {value!r}")
            return str(value)
        if value_type == "jsonb":
            if isinstance(value, (dict, list)):
                return value
            raise ValueError(value)
        return value  # string — terima apa adanya
    except (TypeError, ValueError) as exc:
        raise ConfigError(f"config value tak valid (tipe {value_type}): {value!r} — {exc}") from exc


@dataclass
class ConfigService:
    repo: ConfigRepository
    cache: dict[tuple[str, str | None], Any] = field(default_factory=dict)

    async def resolve(self, ctx: ConfigContext, key: str) -> Any:
        ck = (key, ctx.organization_id, ctx.school_id, ctx.plan_id)
        if ck in self.cache:
            return self.cache[ck]

        reg = await self.repo.default_of(key)
        if reg is None:
            raise ConfigError(
                f"key `{key}` tidak terdaftar di config_registry — tambahkan row dulu (plans/17 §17.12)"
            )

        by_scope: dict[str, Any] = {}
        scope_field = {
            "plan": "plan_id", "organization": "organization_id", "school": "school_id",
            "class": "class_id", "subject": "subject_id", "user": "user_id",
        }
        ctx_ids = ctx.ids()
        overrides = await self.repo.overrides_for(ctx_ids)
        for scope, scope_id, value in overrides.get(key, []):
            field_ = scope_field.get(scope)
            if field_ is not None and scope_id != ctx_ids.get(field_):
                continue  # scope tidak berlaku utk konteks ini
            by_scope.setdefault(scope, value)

        picked: Any = reg["default_value"]
        # SCOPE_PRIORITY urut dari paling umum; makin akhir = makin spesifik = menang
        for scope in SCOPE_PRIORITY:
            if scope in by_scope:
                picked = by_scope[scope]

        parsed = _coerce(reg["value_type"], picked, reg.get("allowed_values"))
        self.cache[ck] = parsed
        return parsed

    async def resolve_many(self, ctx: ConfigContext, keys: list[str]) -> dict[str, Any]:
        return {key: await self.resolve(ctx, key) for key in keys}

    def invalidate(self) -> None:
        self.cache.clear()


def make_service(repo: ConfigRepository) -> ConfigService:
    return ConfigService(repo=repo)
