<?php

namespace Tests\Feature;

use App\Filament\Resources\PlatformUsers\Pages\CreatePlatformUser;
use App\Filament\Resources\Tenants\Pages\ListTenants;
use App\Models\Platform\PortalSetting;
use App\Models\Platform\User;
use App\Models\Tenancy\Tenant\Tenant;
use App\Services\SchoolInvitations;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Hash;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Facades\Schema;
use Illuminate\Support\Str;
use Illuminate\Validation\ValidationException;
use Livewire\Livewire;
use Spatie\Permission\Models\Permission;
use Spatie\Permission\Models\Role;
use Tests\TestCase;

class PortalTenantActionsTest extends TestCase
{
    private User $operator;

    private Tenant $tenant;

    protected function setUp(): void
    {
        parent::setUp();

        foreach (['role_has_permissions', 'model_has_roles', 'model_has_permissions', 'roles', 'permissions', 'school_invitations', 'portal_settings', 'platform_audit_logs', 'tenants', 'platform_users', 'plans', 'subscriptions'] as $t) {
            Schema::dropIfExists($t);
        }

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
        Schema::create('tenants', function (Blueprint $table) {
            $table->string('id')->primary();
            $table->string('subdomain');
            $table->string('name');
            $table->string('db_name')->nullable();
            $table->string('db_endpoint')->nullable();
            $table->string('plan_code')->nullable();
            $table->string('status')->default('provisioning');
            $table->string('owner_email')->nullable();
            $table->string('owner_phone')->nullable();
            $table->string('suspend_reason')->nullable();
            $table->timestamp('provisioning_started_at')->nullable();
            $table->timestamp('provisioned_at')->nullable();
            $table->timestamp('archived_at')->nullable();
            $table->string('provisioned_by')->nullable();
            $table->timestamps();
        });
        Schema::create('school_invitations', function (Blueprint $table) {
            $table->string('id')->primary();
            $table->string('tenant_id');
            $table->string('email');
            $table->string('phone')->nullable();
            $table->string('token_hash');
            $table->dateTime('expires_at');
            $table->dateTime('accepted_at')->nullable();
            $table->dateTime('revoked_at')->nullable();
            $table->string('created_by')->nullable();
            $table->timestamps();
        });
        Schema::create('portal_settings', function (Blueprint $table) {
            $table->string('key')->primary();
            $table->string('value');
            $table->timestamp('updated_at')->nullable();
        });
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
        Schema::create('permissions', function (Blueprint $table) {
            $table->id();
            $table->string('name');
            $table->string('guard_name')->default('web');
            $table->timestamps();
            $table->unique(['name', 'guard_name']);
        });
        Schema::create('roles', function (Blueprint $table) {
            $table->id();
            $table->string('name');
            $table->string('guard_name')->default('web');
            $table->timestamps();
            $table->unique(['name', 'guard_name']);
        });
        Schema::create('model_has_permissions', function (Blueprint $table) {
            $table->unsignedBigInteger('permission_id');
            $table->string('model_type');
            $table->string('model_id');
            $table->primary(['permission_id', 'model_id', 'model_type']);
        });
        Schema::create('model_has_roles', function (Blueprint $table) {
            $table->unsignedBigInteger('role_id');
            $table->string('model_type');
            $table->string('model_id');
            $table->primary(['role_id', 'model_id', 'model_type']);
        });
        Schema::create('role_has_permissions', function (Blueprint $table) {
            $table->unsignedBigInteger('permission_id');
            $table->unsignedBigInteger('role_id');
            $table->primary(['permission_id', 'role_id']);
        });
        Schema::create('plans', function (Blueprint $table) {
            $table->string('code')->primary();
            $table->string('name')->nullable();
            $table->boolean('is_active')->default(true);
            $table->timestamps();
        });

        PortalSetting::query()->create(['key' => 'invitation_expiry_days', 'value' => '1']);
        PortalSetting::query()->create(['key' => 'max_operators', 'value' => '2']);

        foreach (['ViewAny:Tenant', 'View:Tenant', 'Update:Tenant', 'Create:Tenant'] as $name) {
            Permission::create(['name' => $name, 'guard_name' => 'web']);
        }
        $operatorRole = Role::create(['name' => 'operator', 'guard_name' => 'web']);
        $operatorRole->syncPermissions(Permission::all());

        $this->operator = User::forceCreate([
            'email' => 'operator@edulink.id',
            'password_hash' => Hash::driver('argon2id')->make('password'),
            'full_name' => 'Operator',
            'role' => 'operator',
            'is_active' => true,
        ]);
        $this->operator->assignRole('operator');

        $this->tenant = Tenant::forceCreate([
            'id' => (string) Str::uuid(),
            'subdomain' => 'sekolahuji',
            'name' => 'Yayasan Uji',
            'db_name' => 'edulink_org_sekolahuji',
            'plan_code' => 'standard',
            'status' => 'provisioning',
            'owner_email' => 'lama@sekolahuji.sch.id',
            'owner_phone' => '0811111111',
        ]);
    }

    public function test_change_admin_contact_updates_contacts_and_reissues_invitation(): void
    {
        Mail::fake();
        $service = app(SchoolInvitations::class);
        $old = $service->issue($this->tenant, 'lama@sekolahuji.sch.id', '0811111111', $this->operator->id);

        $this->actingAs($this->operator);
        Livewire::test(ListTenants::class)
            ->callTableAction('changeAdminContact', $this->tenant, data: [
                'email' => 'baru@sekolahuji.sch.id',
                'phone' => '0822222222',
            ])
            ->assertHasNoTableActionErrors();

        $this->tenant->refresh();
        $this->assertSame('baru@sekolahuji.sch.id', $this->tenant->owner_email);
        $this->assertSame('0822222222', $this->tenant->owner_phone);
        $this->assertNotNull($old->fresh()->revoked_at);
        $this->assertDatabaseHas('school_invitations', [
            'tenant_id' => $this->tenant->id,
            'email' => 'baru@sekolahuji.sch.id',
            'revoked_at' => null,
        ]);
        Mail::assertSentCount(2);
    }

    public function test_announce_sends_platform_announcement_to_tenant(): void
    {
        $this->tenant->update(['status' => Tenant::STATUS_ACTIVE]);

        Http::fake([
            '*' => Http::sequence()
                ->push(['data' => ['platformLogin' => 'token-uji']])
                ->push(['data' => ['createPlatformAnnouncement' => true]]),
        ]);

        $this->actingAs($this->operator);
        Livewire::test(ListTenants::class)
            ->callTableAction('announce', $this->tenant, data: [
                'title' => 'Pemeliharaan Ahad',
                'body' => 'Sistem offline 02.00–04.00',
                'is_pinned' => true,
            ])
            ->assertHasNoTableActionErrors();

        Http::assertSent(function ($request) {
            return str_contains($request->url(), '/admin/graphql')
                && str_contains($request['query'], 'createPlatformAnnouncement')
                && $request['variables']['ti'] === 'Pemeliharaan Ahad'
                && $request['variables']['t'] === $this->tenant->id;
        });
        $this->assertDatabaseHas('platform_audit_logs', ['action' => 'tenant.announcement_created']);
    }

    public function test_operator_limit_blocks_creation_at_max(): void
    {
        // Sudah ada 1 operator; turunkan batas ke 1 → pembuatan operator berikutnya ditolak.
        User::forceCreate([
            'email' => 'op2@edulink.id',
            'password_hash' => Hash::driver('argon2id')->make('password'),
            'full_name' => 'Operator 2',
            'role' => 'operator',
            'is_active' => true,
        ]);
        PortalSetting::query()->where('key', 'max_operators')->update(['value' => '1']);

        $page = new CreatePlatformUser;
        $method = new \ReflectionMethod($page, 'mutateFormDataBeforeCreate');

        $this->expectException(ValidationException::class);
        $method->invoke($page, ['role' => 'operator', 'email' => 'op3@edulink.id']);
    }
}
