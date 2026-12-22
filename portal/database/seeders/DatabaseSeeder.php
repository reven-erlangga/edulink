<?php

namespace Database\Seeders;

use App\Models\Platform\User;
use Illuminate\Database\Console\Seeds\WithoutModelEvents;
use Illuminate\Database\Seeder;
use Illuminate\Support\Facades\Hash;

class DatabaseSeeder extends Seeder
{
    use WithoutModelEvents;

    /**
     * Seed the application's database.
     */
    public function run(): void
    {
        $this->call(ShieldRolesSeeder::class);

        User::firstOrCreate(
            ['email' => 'operator@edulink.id'],
            [
                'full_name' => 'Operator Platform',
                'password_hash' => Hash::driver('argon2id')->make(env('PORTAL_OPERATOR_PASSWORD', 'password')),
                'is_active' => true,
                'role' => 'operator',
            ]
        )->assignRole('operator');

        User::firstOrCreate(
            ['email' => 'support@edulink.id'],
            [
                'full_name' => 'Tim Dukungan',
                'password_hash' => Hash::driver('argon2id')->make(env('PORTAL_SUPPORT_PASSWORD', 'password')),
                'is_active' => true,
                'role' => 'support',
            ]
        )->assignRole('support');
    }
}
