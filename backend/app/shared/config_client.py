"""Shared kernel — typed config client (plans/33 §5.4)."""
from __future__ import annotations

from dataclasses import dataclass
from typing import Any

from app.services.config import ConfigContext, ConfigService


@dataclass(frozen=True, slots=True)
class ExamSettings:
    proctoring_enabled: bool = True
    tab_switch_detection: bool = True
    require_fullscreen: bool = False
    block_copy_paste: bool = True
    max_violations: int = 3
    debounce_seconds: int = 3
    arm_delay_ms: int = 1200
    heartbeat_seconds: int = 15
    submit_grace_seconds: int = 20
    counted_events: tuple[str, ...] = (
        "tab_hidden",
        "window_blur",
        "fullscreen_exit",
        "copy",
        "cut",
        "paste",
    )


class TypedConfigClient:
    """Wrapper tipis di atas ConfigService dengan accessor bertipe."""

    def __init__(self, service: ConfigService) -> None:
        self._service = service

    async def resolve_many(self, ctx: ConfigContext, keys: list[str]) -> dict[str, Any]:
        return await self._service.resolve_many(ctx, keys)

    async def get_bool(self, ctx: ConfigContext, key: str, default: bool = False) -> bool:
        value = await self._service.resolve(ctx, key)
        return bool(value) if value is not None else bool(default)

    async def get_int(self, ctx: ConfigContext, key: str, default: int = 0) -> int:
        value = await self._service.resolve(ctx, key)
        return int(value) if value is not None else int(default)

    async def get_float(self, ctx: ConfigContext, key: str, default: float = 0.0) -> float:
        value = await self._service.resolve(ctx, key)
        return float(value) if value is not None else float(default)

    async def get_str(self, ctx: ConfigContext, key: str, default: str = "") -> str:
        value = await self._service.resolve(ctx, key)
        return str(value) if value is not None else str(default)

    async def exam_settings(self, ctx: ConfigContext) -> ExamSettings:
        keys = [
            "exam.proctoring_enabled",
            "exam.tab_switch_detection",
            "exam.require_fullscreen",
            "exam.block_copy_paste",
            "exam.max_violations",
            "exam.event_debounce_seconds",
            "exam.proctor_arm_delay_ms",
            "exam.heartbeat_seconds",
            "exam.submit_grace_seconds",
            "exam.counted_events",
        ]
        defaults = ExamSettings()
        try:
            values = await self.resolve_many(ctx, keys)
        except Exception:
            return defaults
        counted_raw = values.get("exam.counted_events") or defaults.counted_events
        if isinstance(counted_raw, str):
            import json

            try:
                parsed = json.loads(counted_raw)
                counted = tuple(str(x) for x in parsed) if isinstance(parsed, list) else defaults.counted_events
            except Exception:
                counted = defaults.counted_events
        elif isinstance(counted_raw, (list, tuple)):
            counted = tuple(str(x) for x in counted_raw)
        else:
            counted = defaults.counted_events
        return ExamSettings(
            proctoring_enabled=bool(values.get("exam.proctoring_enabled", defaults.proctoring_enabled)),
            tab_switch_detection=bool(values.get("exam.tab_switch_detection", defaults.tab_switch_detection)),
            require_fullscreen=bool(values.get("exam.require_fullscreen", defaults.require_fullscreen)),
            block_copy_paste=bool(values.get("exam.block_copy_paste", defaults.block_copy_paste)),
            max_violations=int(values.get("exam.max_violations", defaults.max_violations)),
            debounce_seconds=int(values.get("exam.event_debounce_seconds", defaults.debounce_seconds)),
            arm_delay_ms=int(values.get("exam.proctor_arm_delay_ms", defaults.arm_delay_ms)),
            heartbeat_seconds=int(values.get("exam.heartbeat_seconds", defaults.heartbeat_seconds)),
            submit_grace_seconds=int(values.get("exam.submit_grace_seconds", defaults.submit_grace_seconds)),
            counted_events=counted,
        )
