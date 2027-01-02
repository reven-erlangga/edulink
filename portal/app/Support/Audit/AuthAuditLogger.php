<?php

namespace App\Support\Audit;

use App\Models\Platform\AuditLog\AuditLog;
use Illuminate\Contracts\Auth\Authenticatable;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Str;
use Throwable;

/**
 * Writes platform authentication audit events to `platform_audit_logs`.
 *
 * The logger is deliberately best-effort: an audit outage must not block a
 * login or logout. Failures are reported without any payload so the retry log
 * cannot become a second PII leak.
 */
final class AuthAuditLogger
{
    public const LOGIN_SUCCESS = 'platform.auth.login.success';
    public const LOGIN_FAILED = 'platform.auth.login.failed';
    public const LOGIN_RATE_LIMITED = 'platform.auth.login.rate_limited';
    public const LOGIN_LOCKOUT = 'platform.auth.lockout';
    public const LOGOUT = 'platform.auth.logout';
    public const PASSWORD_RESET = 'platform.auth.password.reset';

    /** @var array<string, string> */
    private const DESCRIPTIONS = [
        self::LOGIN_SUCCESS => 'Platform administrator signed in.',
        self::LOGIN_FAILED => 'Platform login rejected.',
        self::LOGIN_RATE_LIMITED => 'Platform login rejected by rate limiting.',
        self::LOGIN_LOCKOUT => 'Platform authentication lockout triggered.',
        self::LOGOUT => 'Platform administrator signed out.',
        self::PASSWORD_RESET => 'Platform administrator password reset completed.',
    ];

    /**
     * @param  array<string, mixed>  $context
     */
    public function record(string $action, ?Authenticatable $actor = null, array $context = []): void
    {
        try {
            $actorId = $actor?->getAuthIdentifier();
            $payload = PiiMasker::mask(array_filter([
                'guard' => $context['guard'] ?? null,
                'ip' => $context['ip'] ?? null,
                'user_agent' => $context['user_agent'] ?? null,
                'email' => $context['email'] ?? $actor?->getAttribute('email'),
                'role' => $context['role'] ?? $actor?->getAttribute('role'),
                'reason' => $context['reason'] ?? null,
                'retry_after' => $context['retry_after'] ?? null,
                'provider' => $context['provider'] ?? null,
            ], static fn (mixed $value): bool => $value !== null && $value !== ''));

            AuditLog::query()->create([
                'id' => (string) Str::uuid(),
                'actor_platform_user_id' => $actorId !== null ? (string) $actorId : null,
                'target_type' => $actorId !== null ? 'PlatformUser' : null,
                'target_id' => $actorId !== null ? (string) $actorId : null,
                'action' => $action,
                'reason' => self::DESCRIPTIONS[$action] ?? 'Platform authentication event.',
                'payload' => $payload ?? [],
                'created_at' => now(),
            ]);
        } catch (Throwable $exception) {
            Log::warning('platform auth audit write failed', [
                'action' => $action,
                'error' => $exception->getMessage(),
            ]);
        }
    }
}
