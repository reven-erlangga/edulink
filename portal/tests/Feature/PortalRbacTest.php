<?php

namespace Tests\Feature;

use Database\Seeders\ShieldRolesSeeder;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;
use Spatie\Permission\Models\Permission;
use Spatie\Permission\Models\Role;
use Tests\TestCase;

class PortalRbacTest extends TestCase
{
    protected function setUp(): void
    {
        parent::setUp();

        foreach (['role_has_permissions', 'model_has_roles', 'model_has_permissions', 'roles', 'permissions'] as $t) {
            Schema::dropIfExists($t);
        }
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
        Schema::create('platform_users', function (Blueprint $table) {
            $table->string('id')->primary();
            $table->string('email');
            $table->string('password_hash')->nullable();
            $table->string('full_name')->nullable();
            $table->string('role')->nullable();
            $table->boolean('is_active')->default(true);
            $table->timestamp('last_login_at')->nullable();
            $table->timestamps();
        });

        foreach (['ViewAny:Tenant', 'View:Tenant', 'Create:Tenant', 'Update:Tenant', 'Delete:Tenant', 'ViewAny:PlatformUser'] as $name) {
            Permission::create(['name' => $name, 'guard_name' => 'web']);
        }
    }

    public function test_operator_gets_all_support_gets_only_tenant_read(): void
    {
        (new ShieldRolesSeeder)->run();

        $operator = Role::where('name', 'operator')->firstOrFail();
        $support = Role::where('name', 'support')->firstOrFail();

        $this->assertSame(Permission::count(), $operator->permissions()->count());
        $this->assertTrue($support->hasPermissionTo('ViewAny:Tenant'));
        $this->assertTrue($support->hasPermissionTo('View:Tenant'));
        $this->assertFalse($support->hasPermissionTo('Create:Tenant'));
        $this->assertFalse($support->hasPermissionTo('ViewAny:PlatformUser'));
    }
}
