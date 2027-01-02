<?php

namespace App\Providers;

use App\Support\Audit\AuthAuditLogger;
use App\Telemetry\Telemetry;
use BezhanSalleh\FilamentShield\FilamentShield;
use Illuminate\Auth\Events\Failed;
use Illuminate\Auth\Events\Lockout;
use Illuminate\Auth\Events\Login;
use Illuminate\Auth\Events\Logout;
use Illuminate\Auth\Events\PasswordReset;
use Illuminate\Support\Facades\Event;
use Illuminate\Support\ServiceProvider;

class AppServiceProvider extends ServiceProvider
{
    /**
     * Register any application services.
     */
    public function register(): void
    {
        $this->app->singleton(Telemetry::class);
    }

    /**
     * Bootstrap any application services.
     */
    public function boot(): void
    {
        // Kebijakan yang digenerate Shield berada di luar discovery Laravel.
        app(FilamentShield::class)->enforcePolicies();

        $this->listenToAuthEvents();
    }

    private function listenToAuthEvents(): void
    {
        Event::listen(Login::class, function (Login $event): void {
            app(AuthAuditLogger::class)->record(AuthAuditLogger::LOGIN_SUCCESS, $event->user, [
                'guard' => $event->guard,
                'ip' => request()->ip(),
                'user_agent' => request()->userAgent(),
            ]);
        });

        Event::listen(Failed::class, function (Failed $event): void {
            $credentials = $event->credentials;
            app(AuthAuditLogger::class)->record(AuthAuditLogger::LOGIN_FAILED, $event->user, [
                'guard' => $event->guard,
                'ip' => request()->ip(),
                'user_agent' => request()->userAgent(),
                'email' => $credentials['email'] ?? $credentials['identifier'] ?? null,
                'reason' => 'invalid_credentials',
            ]);
        });

        Event::listen(Lockout::class, function (Lockout $event): void {
            app(AuthAuditLogger::class)->record(AuthAuditLogger::LOGIN_LOCKOUT, null, [
                'guard' => 'web',
                'ip' => $event->request->ip(),
                'user_agent' => $event->request->userAgent(),
                'reason' => 'rate_limited',
            ]);
        });

        Event::listen(Logout::class, function (Logout $event): void {
            app(AuthAuditLogger::class)->record(AuthAuditLogger::LOGOUT, $event->user, [
                'guard' => $event->guard,
                'ip' => request()->ip(),
                'user_agent' => request()->userAgent(),
            ]);
        });

        Event::listen(PasswordReset::class, function (PasswordReset $event): void {
            app(AuthAuditLogger::class)->record(AuthAuditLogger::PASSWORD_RESET, $event->user, [
                'ip' => request()->ip(),
                'user_agent' => request()->userAgent(),
            ]);
        });
    }
}
