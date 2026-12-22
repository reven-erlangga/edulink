<?php

namespace Database\Seeders;

use App\Models\Platform\User;
use Illuminate\Database\Seeder;
use Spatie\Permission\Models\Permission;
use Spatie\Permission\Models\Role;
use Spatie\Permission\PermissionRegistrar;

/**
 * RBAC portal (Filament Shield): dua role dari seeder.
 * - operator: semua permission (kelola sekolah penuh).
 * - support: HANYA daftar sekolah + ringkasan sekolah (ViewAny/View Tenant).
 *
 * Prasyarat: `php artisan shield:generate --all` sudah membuat permission.
 */
class ShieldRolesSeeder extends Seeder
{
    public function run(): void
    {
        app()[PermissionRegistrar::class]->forgetCachedPermissions();

        $operator = Role::firstOrCreate(['name' => 'operator', 'guard_name' => 'web']);
        $operator->syncPermissions(Permission::all());

        $support = Role::firstOrCreate(['name' => 'support', 'guard_name' => 'web']);
        $supportPerms = Permission::query()
            ->whereIn('name', ['ViewAny:Tenant', 'View:Tenant'])
            ->pluck('id');
        $support->syncPermissions($supportPerms);

        // Akun lama ber-role superadmin (FastAPI seed) → operator.
        User::query()
            ->where('role', 'superadmin')
            ->each(fn (User $u) => $u->assignRole('operator'));

        app()[PermissionRegistrar::class]->forgetCachedPermissions();
    }
}
