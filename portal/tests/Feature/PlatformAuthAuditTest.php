<?php

namespace Tests\Feature;

use App\Filament\Pages\Auth\Login;
use App\Models\Platform\AuditLog\AuditLog;
use App\Models\Platform\User;
use App\Support\Audit\AuthAuditLogger;
use DanHarrin\LivewireRateLimiting\Exceptions\TooManyRequestsException;
use Illuminate\Auth\Events\Failed;
use Illuminate\Auth\Events\Lockout;
use Illuminate\Auth\Events\Login as LoginEvent;
use Illuminate\Auth\Events\Logout;
use Illuminate\Auth\Events\PasswordReset;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Hash;
use Illuminate\Support\Facades\Schema;
use ReflectionClass;
use Tests\TestCase;

class PlatformAuthAuditTest extends TestCase
{
    protected function setUp(): void
    {
        parent::setUp();

        Schema::dropIfExists('platform_audit_logs');
        Schema::create('platform_audit_logs', function (Blueprint $table): void {
            $table->string('id')->primary();
            $table->string('actor_platform_user_id')->nullable();
            $table->string('action');
            $table->string('target_type')->nullable();
            $table->string('target_id')->nullable();
            $table->string('reason')->nullable();
            $table->text('payload')->nullable();
            $table->timestamp('created_at')->nullable();
        });
        Schema::dropIfExists('platform_users');
        Schema::create('platform_users', function (Blueprint $table): void {
            $table->string('id')->primary();
            $table->string('email');
            $table->string('password_hash')->nullable();
            $table->string('full_name')->nullable();
            $table->string('role')->nullable();
            $table->boolean('is_active')->default(true);
            $table->timestamp('last_login_at')->nullable();
            $table->string('totp_secret')->nullable();
            $table->timestamps();
        });
    }

    public function test_login_logout_and_password_reset_are_audited(): void
    {
        $user = $this->operator('operator@edulink.id');
        AuditLog::query()->delete();

        event(new LoginEvent('web', $user, false));
        $login = $this->lastAudit(AuthAuditLogger::LOGIN_SUCCESS);
        $this->assertNotNull($login);
        $this->assertSame('web', $login->payload['guard']);
        $this->assertSame('o***@***.id', $login->payload['email']);
        $this->assertSame((string) $user->getKey(), $login->actor_platform_user_id);

        event(new Logout('web', $user));
        $logout = $this->lastAudit(AuthAuditLogger::LOGOUT);
        $this->assertNotNull($logout);
        $this->assertSame('o***@***.id', $logout->payload['email']);

        event(new PasswordReset($user));
        $reset = $this->lastAudit(AuthAuditLogger::PASSWORD_RESET);
        $this->assertNotNull($reset);
        $this->assertSame('o***@***.id', $reset->payload['email']);
    }

    public function test_failed_login_never_persists_password_or_raw_email(): void
    {
        AuditLog::query()->delete();

        event(new Failed('web', null, [
            'email' => 'ghost@edulink.id',
            'password' => 'super-secret-password',
        ]));

        $audit = $this->lastAudit(AuthAuditLogger::LOGIN_FAILED);
        $this->assertNotNull($audit);
        $this->assertSame('g***@***.id', $audit->payload['email']);
        $this->assertArrayNotHasKey('password', $audit->payload);
        $this->assertStringNotContainsString('super-secret-password', (string) json_encode($audit->payload));
        $this->assertStringNotContainsString('ghost@edulink.id', (string) json_encode($audit->payload));
    }

    public function test_lockout_is_audited_with_request_context(): void
    {
        AuditLog::query()->delete();

        $request = Request::create('/admin/login', 'POST', server: [
            'REMOTE_ADDR' => '10.50.0.1',
            'HTTP_USER_AGENT' => 'BloodBrowser/1.0',
        ]);
        event(new Lockout($request));

        $audit = $this->lastAudit(AuthAuditLogger::LOGIN_LOCKOUT);
        $this->assertNotNull($audit);
        $this->assertSame('10.50.0.1', $audit->payload['ip']);
        $this->assertSame('BloodBrowser/1.0', $audit->payload['user_agent']);
        $this->assertSame('rate_limited', $audit->payload['reason']);
    }

    public function test_filament_throttle_override_audits_rate_limit(): void
    {
        AuditLog::query()->delete();

        $reflection = new ReflectionClass(Login::class);
        $page = $reflection->newInstanceWithoutConstructor();
        $method = $reflection->getMethod('getRateLimitedNotification');
        $method->setAccessible(true);

        $notification = $method->invoke(
            $page,
            new TooManyRequestsException('login', 'authenticate', '10.0.0.9', 120),
        );

        $this->assertNotNull($notification);
        $audit = $this->lastAudit(AuthAuditLogger::LOGIN_RATE_LIMITED);
        $this->assertNotNull($audit);
        $this->assertSame('too_many_attempts', $audit->payload['reason']);
        $this->assertSame(120, $audit->payload['retry_after']);
    }

    public function test_model_audit_payload_masks_pii(): void
    {
        $user = $this->operator('operator@edulink.id');
        AuditLog::query()->delete();

        $user->full_name = 'Operator Baru';
        $user->email = 'operator.baru@edulink.id';
        $user->save();

        $audit = AuditLog::query()
            ->where('action', 'user.updated')
            ->latest('created_at')
            ->first();
        $this->assertNotNull($audit);
        $new = $audit->payload['new'];
        $this->assertSame('O***', $new['full_name']);
        $this->assertSame('o***@***.id', $new['email']);
        $this->assertStringNotContainsString('operator.baru@edulink.id', (string) json_encode($audit->payload));
    }

    private function operator(string $email): User
    {
        return User::forceCreate([
            'email' => $email,
            'full_name' => 'Operator',
            'password_hash' => Hash::driver('argon2id')->make('password'),
            'role' => 'operator',
            'is_active' => true,
        ]);
    }

    private function lastAudit(string $action): ?AuditLog
    {
        return AuditLog::query()
            ->where('action', $action)
            ->latest('created_at')
            ->first();
    }
}
