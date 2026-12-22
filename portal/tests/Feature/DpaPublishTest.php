<?php

namespace Tests\Feature;

use App\Filament\Resources\Platform\DpaVersions\Pages\ListDpaVersions;
use App\Models\Platform\DpaVersion;
use App\Models\Platform\User;
use App\Models\Tenancy\Tenant\Tenant;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Hash;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Facades\Schema;
use Illuminate\Support\Str;
use Livewire\Livewire;
use Spatie\Permission\Models\Permission;
use Spatie\Permission\Models\Role;
use Tests\TestCase;

class DpaPublishTest extends TestCase
{
    protected function setUp(): void
    {
        parent::setUp();

        foreach (['role_has_permissions', 'model_has_roles', 'model_has_permissions', 'roles', 'permissions', 'dpa_versions', 'tenants', 'platform_audit_logs', 'platform_users'] as $t) {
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
            $table->string('plan_code')->nullable();
            $table->string('status')->default('active');
            $table->string('owner_email')->nullable();
            $table->string('owner_phone')->nullable();
            $table->string('suspend_reason')->nullable();
            $table->timestamps();
        });
        Schema::create('dpa_versions', function (Blueprint $table) {
            $table->string('id')->primary();
            $table->string('version')->unique();
            $table->string('title');
            $table->text('body');
            $table->string('status')->default('draft');
            $table->timestamp('effective_at')->nullable();
            $table->string('created_by')->nullable();
            $table->timestamps();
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

        foreach (['ViewAny:DpaVersion', 'View:DpaVersion', 'Create:DpaVersion', 'Update:DpaVersion', 'Delete:DpaVersion'] as $name) {
            Permission::create(['name' => $name, 'guard_name' => 'web']);
        }
        Role::create(['name' => 'operator', 'guard_name' => 'web'])
            ->syncPermissions(Permission::all());
    }

    public function test_publish_archives_previous_and_emails_owners(): void
    {
        Mail::fake();
        $operator = User::forceCreate([
            'email' => 'operator@edulink.id',
            'password_hash' => Hash::driver('argon2id')->make('password'),
            'full_name' => 'Operator',
            'role' => 'operator',
            'is_active' => true,
        ]);
        $operator->assignRole('operator');

        $v1 = DpaVersion::forceCreate([
            'id' => (string) Str::uuid(), 'version' => '1.0', 'title' => 'DPA v1',
            'body' => 'isi v1', 'status' => 'active', 'effective_at' => now()->subDay(),
        ]);
        $v2 = DpaVersion::forceCreate([
            'id' => (string) Str::uuid(), 'version' => '1.1', 'title' => 'DPA v1.1',
            'body' => 'isi v1.1', 'status' => 'draft',
        ]);
        Tenant::forceCreate([
            'id' => (string) Str::uuid(), 'subdomain' => 'aktif', 'name' => 'Aktif',
            'status' => 'active', 'owner_email' => 'owner@aktif.sch.id',
        ]);
        Tenant::forceCreate([
            'id' => (string) Str::uuid(), 'subdomain' => 'mati', 'name' => 'Mati',
            'status' => 'suspended', 'owner_email' => 'owner@mati.sch.id',
        ]);

        $this->actingAs($operator);
        Livewire::test(ListDpaVersions::class)
            ->callTableAction('publish', $v2)
            ->assertHasNoTableActionErrors();

        $this->assertSame('archived', $v1->fresh()->status);
        $this->assertSame('active', $v2->fresh()->status);
        $this->assertNotNull($v2->fresh()->effective_at);
        Mail::assertSent(\App\Mail\DpaUpdatedMail::class, function ($mail) {
            return $mail->hasTo('owner@aktif.sch.id') && $mail->version === '1.1';
        });
        Mail::assertNotSent(\App\Mail\DpaUpdatedMail::class, fn ($mail) => $mail->hasTo('owner@mati.sch.id'));
        $this->assertDatabaseHas('platform_audit_logs', ['action' => 'dpa.version_published']);
    }
}
