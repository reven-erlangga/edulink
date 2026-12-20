// OpenTelemetry opsional (traces + metrics) untuk client — aktif hanya bila
// EDULINK_OTEL_ENABLED=true. Dimuat lewat `node --import ./telemetry.mjs`.
import { NodeSDK } from '@opentelemetry/sdk-node';
import { OTLPTraceExporter } from '@opentelemetry/exporter-trace-otlp-proto';
import { OTLPMetricExporter } from '@opentelemetry/exporter-metrics-otlp-proto';
import { PeriodicExportingMetricReader } from '@opentelemetry/sdk-metrics';
import { HttpInstrumentation } from '@opentelemetry/instrumentation-http';
import { resourceFromAttributes } from '@opentelemetry/resources';
import { metrics } from '@opentelemetry/api';

const enabled = ['1', 'true', 'yes', 'on'].includes(
  (process.env.EDULINK_OTEL_ENABLED || '').trim().toLowerCase(),
);

function parseHeaders(raw) {
  const headers = {};
  if (!raw) return headers;
  for (const part of raw.split(',')) {
    const idx = part.indexOf('=');
    if (idx > 0) {
      const key = part.slice(0, idx).trim();
      let value = part.slice(idx + 1).trim();
      try {
        value = decodeURIComponent(value);
      } catch {
        // biarkan value apa adanya
      }
      headers[key] = value;
    }
  }
  return headers;
}

if (enabled) {
  const serviceName = process.env.EDULINK_OTEL_SERVICE_NAME || process.env.OTEL_SERVICE_NAME || 'edulink-client';
  const headers = parseHeaders(process.env.OTEL_EXPORTER_OTLP_HEADERS || '');
  const tracesUrl =
    process.env.EDULINK_OTEL_TRACES_ENDPOINT ||
    process.env.OTEL_EXPORTER_OTLP_TRACES_ENDPOINT ||
    'http://openobserve:5080/api/default/v1/traces';
  const metricsUrl =
    process.env.EDULINK_OTEL_METRICS_ENDPOINT ||
    process.env.OTEL_EXPORTER_OTLP_METRICS_ENDPOINT ||
    'http://openobserve:5080/api/default/v1/metrics';

  const sdk = new NodeSDK({
    resource: resourceFromAttributes({
      'service.name': serviceName,
      'service.namespace': 'edulink',
      'deployment.environment': process.env.EDULINK_ENV || process.env.APP_ENV || 'dev',
    }),
    traceExporter: new OTLPTraceExporter({ url: tracesUrl, headers }),
    metricReaders: [
      new PeriodicExportingMetricReader({
        exporter: new OTLPMetricExporter({ url: metricsUrl, headers }),
        exportIntervalMillis: 15_000,
      }),
    ],
    instrumentations: [new HttpInstrumentation()],
  });
  sdk.start();

  const meter = metrics.getMeter('edulink-client');
  meter
    .createObservableGauge('process.memory.usage', {
      unit: 'By',
      description: 'Resident memory of the Node process',
    })
    .addCallback((obs) => obs.observe(process.memoryUsage().rss));

  let lastCpu = process.cpuUsage();
  let lastTs = process.hrtime.bigint();
  meter
    .createObservableGauge('process.cpu.utilization', {
      unit: '1',
      description: 'CPU utilization of the Node process',
    })
    .addCallback((obs) => {
      const nowTs = process.hrtime.bigint();
      const cpu = process.cpuUsage();
      const elapsedUs = Number(nowTs - lastTs) / 1000;
      const usedUs = cpu.user - lastCpu.user + (cpu.system - lastCpu.system);
      lastCpu = cpu;
      lastTs = nowTs;
      obs.observe(elapsedUs > 0 ? Math.min(usedUs / elapsedUs, 1) : 0);
    });

  console.log(`[otel] enabled service=${serviceName} traces=${tracesUrl} metrics=${metricsUrl}`);
}
