<?php

namespace Tests\Feature;

use App\Models\Platform\User;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Hash;
use Illuminate\Support\Facades\Schema;
use Laravel\Socialite\Contracts\Factory;
use Laravel\Socialite\Contracts\Provider;
use Laravel\Socialite\Two\User as SocialiteUser;
use Mockery;
use Tests\TestCase;

class GoogleLoginTest extends TestCase
{
    protected function setUp(): void
    {
        parent::setUp();

        Schema::dropIfExists('platform_audit_logs');
        Schema::create('platform_audit_logs', function (Blueprint $table) {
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
        Schema::create('platform_users', function (Blueprint $table) {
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
        config(['services.google.client_id' => 'test-client-id', 'services.google.client_secret' => 'test-secret']);
    }

    private function mockGoogleUser(string $email): void
    {
        $googleUser = new SocialiteUser;
        $googleUser->id = 'google-123';
        $googleUser->email = $email;
        $googleUser->name = 'Operator Google';

        $provider = Mockery::mock(Provider::class);
        $provider->shouldReceive('user')->once()->andReturn($googleUser);

        $factory = Mockery::mock(Factory::class);
        $factory->shouldReceive('driver')->with('google')->andReturn($provider);
        $this->app->instance(Factory::class, $factory);
    }

    private function operator(string $email, bool $active = true): User
    {
        return User::forceCreate([
            'email' => $email,
            'full_name' => 'Operator',
            'password_hash' => Hash::driver('argon2id')->make('password'),
            'role' => 'operator',
            'is_active' => $active,
        ]);
    }

    public function test_google_callback_logs_in_known_active_operator(): void
    {
        $user = $this->operator('operator@edulink.id');
        $this->mockGoogleUser('operator@edulink.id');

        $this->get('/auth/google/callback')
            ->assertRedirect('/admin');

        $this->assertAuthenticatedAs($user);
    }

    public function test_google_callback_rejects_unknown_email(): void
    {
        $this->operator('operator@edulink.id');
        $this->mockGoogleUser('orangasing@example.com');

        $this->get('/auth/google/callback')
            ->assertRedirect('/admin/login');

        $this->assertGuest();
    }

    public function test_google_callback_rejects_inactive_operator(): void
    {
        $this->operator('nonaktif@edulink.id', active: false);
        $this->mockGoogleUser('nonaktif@edulink.id');

        $this->get('/auth/google/callback')
            ->assertRedirect('/admin/login');

        $this->assertGuest();
    }

    public function test_google_redirect_without_credentials_falls_back_to_login(): void
    {
        config(['services.google.client_id' => null]);

        $this->get('/auth/google')
            ->assertRedirect('/admin/login');
    }
}
