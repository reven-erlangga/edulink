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
SCOPE_FIELD: dict[str, str] = {
    "plan": "plan_id",
    "organization": "organization_id",
    "school": "school_id",
    "class": "class_id",
    "subject": "subject_id",
    "user": "user_id",
}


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

    async def default_of(self, key: str) -> dict[str, Any] | None:
        """Return {"value_type": str, "default_value": Any, "allowed_values": list|None} atau None."""
        ...

    async def overrides_for(
        self, ctx_ids: dict[str, str | None]
    ) -> dict[str, list[tuple[str, str | None, Any]]]:
        """Return {key: [(scope, scope_id, value), ...]} — scope_id untuk validasi ctx."""
        ...


def _coerce(
    value_type: str,
    value: Any,
    allowed: list[str] | None,
    min_value: int | float | None = None,
    max_value: int | float | None = None,
) -> Any:
    try:
        if value_type == "bool":
            if isinstance(value, bool):
                out: Any = value
            else:
                s = str(value).strip().lower()
                if s in ("true", "1", "yes", "on"):
                    out = True
                elif s in ("false", "0", "no", "off"):
                    out = False
                else:
                    raise ValueError(value)
        elif value_type == "int":
            if isinstance(value, bool):
                raise ValueError(value)
            out = int(value)
        elif value_type == "float":
            if isinstance(value, bool):
                raise ValueError(value)
            out = float(value)
        elif value_type == "enum":
            if allowed is not None and str(value) not in allowed:
                raise ValueError(f"bukan di allowed_values {allowed}: {value!r}")
            out = str(value)
        elif value_type == "jsonb":
            if isinstance(value, (dict, list)):
                out = value
            elif isinstance(value, str):
                import json as _json
                out = _json.loads(value)
            else:
                raise ValueError(value)
        else:
            out = value  # string — terima apa adanya
        if value_type in ("int", "float") and not isinstance(out, bool):
            if min_value is not None and out < min_value:
                raise ValueError(f"nilai {out!r} < min {min_value}")
            if max_value is not None and out > max_value:
                raise ValueError(f"nilai {out!r} > max {max_value}")
        return out
    except (TypeError, ValueError) as exc:
        raise ConfigError(f"config value tak valid (tipe {value_type}): {value!r} — {exc}") from exc


def resolve_registry_row(
    reg: dict[str, Any], overrides: list[tuple[str, str | None, Any]], ctx_ids: dict[str, str | None]
) -> tuple[Any, str]:
    """Hitung nilai effective + asal scope dari 1 row registry + overrides relevan."""
    by_scope: dict[str, Any] = {}
    for scope, scope_id, value in overrides:
        field_ = SCOPE_FIELD.get(scope)
        expected = ctx_ids.get(field_) if field_ else None
        if field_ is not None and (scope_id != expected):
            continue
        by_scope[scope] = value
    picked: Any = reg["default_value"]
    picked_scope = "default"
    for scope in SCOPE_PRIORITY:
        if scope in by_scope:
            picked = by_scope[scope]
            picked_scope = scope
    parsed = _coerce(
        reg["value_type"], picked, reg.get("allowed_values"),
        reg.get("min_value"), reg.get("max_value"),
    )
    return parsed, picked_scope


@dataclass
class ConfigService:
    repo: ConfigRepository
    cache: dict[tuple[str, str | None, str | None, str | None], Any] = field(default_factory=dict)

    async def resolve(self, ctx: ConfigContext, key: str) -> Any:
        ck = (key, ctx.organization_id, ctx.school_id, ctx.plan_id)
        if ck in self.cache:
            return self.cache[ck]

        reg = await self.repo.default_of(key)
        if reg is None:
            raise ConfigError(
                f"key `{key}` tidak terdaftar di config_registry — tambahkan row dulu (plans/17 §17.12)"
            )

        ctx_ids = ctx.ids()
        overrides = await self.repo.overrides_for(ctx_ids)
        parsed, _scope = resolve_registry_row(reg, overrides.get(key, []), ctx_ids)
        self.cache[ck] = parsed
        return parsed

    async def resolve_many(self, ctx: ConfigContext, keys: list[str]) -> dict[str, Any]:
        return {key: await self.resolve(ctx, key) for key in keys}

    def invalidate(self) -> None:
        self.cache.clear()


def make_service(repo: ConfigRepository) -> ConfigService:
    return ConfigService(repo=repo)
