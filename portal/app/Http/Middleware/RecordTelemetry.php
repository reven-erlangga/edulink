<?php

namespace App\Http\Middleware;

use App\Telemetry\Telemetry;
use Closure;
use Illuminate\Http\Request;
use Symfony\Component\HttpFoundation\Response;

class RecordTelemetry
{
    public function __construct(private readonly Telemetry $telemetry) {}

    public function handle(Request $request, Closure $next): Response
    {
        if (! $this->telemetry->isEnabled()) {
            return $next($request);
        }

        $start = hrtime(true);
        $method = $request->method();
        $path = '/'.ltrim($request->path(), '/');
        $span = $this->telemetry->startSpan($method, $path);
        $status = 500;

        try {
            $response = $next($request);
            $status = $response->getStatusCode();

            return $response;
        } finally {
            $durationMs = (hrtime(true) - $start) / 1_000_000;
            $route = (string) ($request->route()?->uri() ?? '');
            $this->telemetry->finishRequest($span, $method, $path, $route, $status, $durationMs);
        }
    }
}
