<?php

namespace Tests\Integration;

use App\Models\Platform\AuditLog\AuditLog;
use App\Models\Platform\User;
use App\Support\Audit\AuthAuditLogger;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Facades\Hash;
use Illuminate\Support\Facades\Schema;
use Tests\TestCase;

/**
 * Exercises the full guard -> event -> logger -> database path with the real
 * Eloquent models and the sqlite test database.
 */
class PlatformAuthAuditIntegrationTest extends TestCase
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

    public function test_real_guard_login_and_logout_write_masked_audit_rows(): void
    {
        $user = User::forceCreate([
            'email' => 'operator@edulink.id',
            'full_name' => 'Operator',
            'password_hash' => Hash::driver('argon2id')->make('secret-password'),
            'role' => 'operator',
            'is_active' => true,
        ]);
        AuditLog::query()->delete();

        Auth::login($user);
        $login = AuditLog::query()->where('action', AuthAuditLogger::LOGIN_SUCCESS)->first();
        $this->assertNotNull($login);
        $this->assertSame('o***@***.id', $login->payload['email']);
        $this->assertSame((string) $user->getKey(), $login->actor_platform_user_id);

        Auth::logout();
        $logout = AuditLog::query()->where('action', AuthAuditLogger::LOGOUT)->first();
        $this->assertNotNull($logout);
        $this->assertSame('o***@***.id', $logout->payload['email']);

        $allPayloads = AuditLog::query()->pluck('payload')->map(
            static fn (mixed $payload): string => (string) json_encode($payload)
        )->implode("\n");
        $this->assertStringNotContainsString('secret-password', $allPayloads);
        $this->assertStringNotContainsString('operator@edulink.id', $allPayloads);
    }
}
