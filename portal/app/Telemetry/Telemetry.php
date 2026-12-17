<?php

namespace App\Telemetry;

use OpenTelemetry\API\Trace\SpanInterface;
use OpenTelemetry\API\Trace\SpanKind;
use OpenTelemetry\API\Trace\StatusCode;
use OpenTelemetry\API\Trace\TracerInterface;
use OpenTelemetry\Contrib\Otlp\MetricExporter;
use OpenTelemetry\Contrib\Otlp\OtlpHttpTransportFactory;
use OpenTelemetry\Contrib\Otlp\Protocols;
use OpenTelemetry\Contrib\Otlp\SpanExporter;
use OpenTelemetry\SDK\Common\Attribute\Attributes;
use OpenTelemetry\SDK\Metrics\MetricReader\ExportingReader;
use OpenTelemetry\SDK\Metrics\MeterProvider;
use OpenTelemetry\SDK\Resource\ResourceInfo;
use OpenTelemetry\SDK\Trace\SpanProcessor\SimpleSpanProcessor;
use OpenTelemetry\SDK\Trace\TracerProvider;
use Throwable;

/**
 * OpenTelemetry opsional (traces + metrics) untuk portal — aktif hanya bila
 * EDULINK_OTEL_ENABLED=true. Mengirim via OTLP/HTTP ke OpenObserve.
 */
class Telemetry
{
    private bool $enabled = false;

    private ?TracerProvider $tracerProvider = null;

    private ?MeterProvider $meterProvider = null;

    private ?TracerInterface $tracer = null;

    private $requestCounter = null;

    private $durationHistogram = null;

    public function __construct()
    {
        $this->enabled = filter_var(env('EDULINK_OTEL_ENABLED', false), FILTER_VALIDATE_BOOLEAN);
        if (! $this->enabled) {
            return;
        }

        try {
            $this->boot();
        } catch (Throwable $e) {
            $this->enabled = false;
            error_log('[otel] init failed: '.$e->getMessage());
        }
    }

    private function boot(): void
    {
        $serviceName = env('EDULINK_OTEL_SERVICE_NAME') ?: env('OTEL_SERVICE_NAME') ?: 'edulink-portal';
        $tracesEndpoint = env('EDULINK_OTEL_TRACES_ENDPOINT')
            ?: env('OTEL_EXPORTER_OTLP_TRACES_ENDPOINT')
            ?: 'http://openobserve:5080/api/default/v1/traces';
        $metricsEndpoint = env('EDULINK_OTEL_METRICS_ENDPOINT')
            ?: env('OTEL_EXPORTER_OTLP_METRICS_ENDPOINT')
            ?: 'http://openobserve:5080/api/default/v1/metrics';
        $headers = self::parseHeaders((string) env('OTEL_EXPORTER_OTLP_HEADERS', ''));
        $contentType = Protocols::contentType(Protocols::HTTP_PROTOBUF);
        $resource = ResourceInfo::create(Attributes::create([
            'service.name' => $serviceName,
            'service.namespace' => 'edulink',
            'deployment.environment' => env('APP_ENV', 'local'),
        ]));
        $factory = new OtlpHttpTransportFactory();

        $spanExporter = new SpanExporter($factory->create($tracesEndpoint, $contentType, $headers));
        $this->tracerProvider = new TracerProvider(
            new SimpleSpanProcessor($spanExporter),
            resource: $resource,
        );
        $this->tracer = $this->tracerProvider->getTracer('edulink-portal');

        $metricExporter = new MetricExporter($factory->create($metricsEndpoint, $contentType, $headers));
        $reader = new ExportingReader($metricExporter);
        $this->meterProvider = MeterProvider::builder()
            ->setResource($resource)
            ->addReader($reader)
            ->build();
        $meter = $this->meterProvider->getMeter('edulink-portal');
        $this->requestCounter = $meter->createCounter('http.server.requests', '1', 'Total HTTP requests');
        $this->durationHistogram = $meter->createHistogram('http.server.duration', 'ms', 'HTTP request duration');
        $meter->createObservableGauge('process.memory.usage', 'By', 'PHP process memory usage', [], function ($observer) {
            $observer->observe(memory_get_usage(true));
        });
    }

    /** @return array<string, string> */
    public static function parseHeaders(string $raw): array
    {
        $headers = [];
        foreach (explode(',', $raw) as $part) {
            $idx = strpos($part, '=');
            if ($idx === false || $idx === 0) {
                continue;
            }
            $key = trim(substr($part, 0, $idx));
            $value = trim(substr($part, $idx + 1));
            $headers[$key] = rawurldecode($value);
        }

        return $headers;
    }

    public function isEnabled(): bool
    {
        return $this->enabled;
    }

    public function startSpan(string $method, string $path): ?SpanInterface
    {
        if (! $this->enabled || $this->tracer === null) {
            return null;
        }

        return $this->tracer->spanBuilder($method.' '.$path)
            ->setSpanKind(SpanKind::KIND_SERVER)
            ->setAttribute('http.request.method', $method)
            ->setAttribute('url.path', $path)
            ->startSpan();
    }

    public function finishRequest(
        ?SpanInterface $span,
        string $method,
        string $path,
        string $route,
        int $status,
        float $durationMs,
    ): void {
        if (! $this->enabled) {
            return;
        }

        try {
            if ($span !== null) {
                $span->setAttribute('http.response.status_code', $status);
                if ($route !== '') {
                    $span->setAttribute('http.route', $route);
                }
                if ($status >= 500) {
                    $span->setStatus(StatusCode::STATUS_ERROR);
                }
                $span->end();
            }

            $attrs = [
                'http.request.method' => $method,
                'http.route' => $route !== '' ? $route : $path,
                'http.response.status_code' => $status,
            ];
            $this->requestCounter?->add(1, $attrs);
            $this->durationHistogram?->record($durationMs, $attrs);
            $this->meterProvider?->forceFlush();
            $this->tracerProvider?->forceFlush();
        } catch (Throwable $e) {
            error_log('[otel] export failed: '.$e->getMessage());
        }
    }
}
