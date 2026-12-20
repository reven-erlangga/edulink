"""OpenTelemetry opsional (traces + metrics + logs) — aktif hanya bila EDULINK_OTEL_ENABLED=true.

Default mati: dev EnvKit (`make dev`) tidak berubah sama sekali, dan modul
opentelemetry pun tidak di-import saat mati (lazy import di dalam fungsi).
Env dibaca langsung dari os.environ (bukan Settings) agar tidak menyentuh
config.py. Tujuan: traces + metrics FastAPI/DB/runtime → OpenObserve (profile
observability di docker-compose) via OTLP/HTTP. Header auth dibaca exporter
dari OTEL_EXPORTER_OTLP_HEADERS (atau *_TRACES_HEADERS / *_METRICS_HEADERS).

`bootstrap()` harus dipanggil SEBELUM modul aplikasi yang meng-import
SQLAlchemy di-load, supaya pembungkus create_engine/create_async_engine
terpasang untuk semua engine (termasuk engine sync yang dibuat on-demand).
"""
from __future__ import annotations

import os

import structlog

logger = structlog.get_logger()

_bootstrapped = False
_tracer_provider = None
_meter_provider = None
_logger_provider = None


def _enabled() -> bool:
    return os.environ.get("EDULINK_OTEL_ENABLED", "").strip().lower() in ("1", "true", "yes", "on")


def bootstrap() -> None:
    global _bootstrapped, _tracer_provider, _meter_provider, _logger_provider
    if _bootstrapped or not _enabled():
        return

    from opentelemetry import metrics, trace
    from opentelemetry.exporter.otlp.proto.http.metric_exporter import OTLPMetricExporter
    from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
    from opentelemetry.instrumentation.sqlalchemy import SQLAlchemyInstrumentor
    from opentelemetry.instrumentation.system_metrics import SystemMetricsInstrumentor
    from opentelemetry.sdk.metrics import MeterProvider
    from opentelemetry.sdk.metrics.export import PeriodicExportingMetricReader
    from opentelemetry.sdk.resources import Resource
    from opentelemetry.sdk.trace import TracerProvider
    from opentelemetry.sdk.trace.export import BatchSpanProcessor

    service_name = (
        os.environ.get("EDULINK_OTEL_SERVICE_NAME")
        or os.environ.get("OTEL_SERVICE_NAME")
        or "edulink-backend"
    )
    traces_endpoint = (
        os.environ.get("EDULINK_OTEL_TRACES_ENDPOINT")
        or os.environ.get("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT")
        or "http://openobserve:5080/api/default/v1/traces"
    )
    metrics_endpoint = (
        os.environ.get("EDULINK_OTEL_METRICS_ENDPOINT")
        or os.environ.get("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT")
        or "http://openobserve:5080/api/default/v1/metrics"
    )
    logs_endpoint = (
        os.environ.get("EDULINK_OTEL_LOGS_ENDPOINT")
        or os.environ.get("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT")
        or "http://openobserve:5080/api/default/v1/logs"
    )
    resource = Resource(
        {
            "service.name": service_name,
            "service.namespace": "edulink",
            "deployment.environment": os.environ.get("EDULINK_ENV", "dev"),
        }
    )

    tracer_provider = TracerProvider(resource=resource)
    tracer_provider.add_span_processor(BatchSpanProcessor(OTLPSpanExporter(endpoint=traces_endpoint)))
    trace.set_tracer_provider(tracer_provider)

    metric_reader = PeriodicExportingMetricReader(
        OTLPMetricExporter(endpoint=metrics_endpoint),
        export_interval_millis=15_000,
    )
    meter_provider = MeterProvider(resource=resource, metric_readers=[metric_reader])
    metrics.set_meter_provider(meter_provider)

    SystemMetricsInstrumentor().instrument(meter_provider=meter_provider)
    SQLAlchemyInstrumentor().instrument(meter_provider=meter_provider)

    # Logs (plans/33 §8.5): best-effort — bila paket exporter logs belum ada,
    # traces/metrics tetap berjalan dan aplikasi menulis JSON ke stdout.
    try:
        try:
            from opentelemetry.instrumentation.logging.handler import LoggingHandler
            from opentelemetry.logs import set_logger_provider
            from opentelemetry.exporter.otlp.proto.http.log_exporter import OTLPLogExporter
            from opentelemetry.sdk.logs import LoggerProvider
            from opentelemetry.sdk.logs.export import BatchLogRecordProcessor
        except ImportError:  # versi SDK lama
            from opentelemetry._logs import set_logger_provider  # type: ignore[no-redef]
            from opentelemetry.exporter.otlp.proto.http._log_exporter import OTLPLogExporter  # type: ignore[no-redef]
            from opentelemetry.sdk._logs import LoggerProvider  # type: ignore[no-redef]
            from opentelemetry.sdk._logs.export import BatchLogRecordProcessor, LoggingHandler  # type: ignore[no-redef]

        log_headers: dict[str, str] = {}
        raw_headers = os.environ.get("OTEL_EXPORTER_OTLP_LOGS_HEADERS") or os.environ.get("OTEL_EXPORTER_OTLP_HEADERS") or ""
        for part in raw_headers.split(","):
            if "=" in part:
                k, v = part.split("=", 1)
                if k.strip():
                    log_headers[k.strip()] = v.strip()
        _logger_provider = LoggerProvider(resource=resource)
        _logger_provider.add_log_record_processor(
            BatchLogRecordProcessor(OTLPLogExporter(endpoint=logs_endpoint, headers=log_headers or None))
        )
        set_logger_provider(_logger_provider)
        import logging as _logging

        handler = LoggingHandler(level=_logging.NOTSET, logger_provider=_logger_provider)
        _logging.getLogger().addHandler(handler)
    except Exception:
        _logger_provider = None

    _tracer_provider = tracer_provider
    _meter_provider = meter_provider
    _bootstrapped = True
    logger.info(
        "otel.enabled",
        traces_endpoint=traces_endpoint,
        metrics_endpoint=metrics_endpoint,
        logs_endpoint=logs_endpoint,
        service=service_name,
    )


def instrument_app(app: object) -> None:
    if not _enabled():
        return

    bootstrap()

    from opentelemetry.instrumentation.fastapi import FastAPIInstrumentor

    FastAPIInstrumentor().instrument_app(app, meter_provider=_meter_provider)
