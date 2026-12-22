<?php

namespace App\Filament\Resources\PlatformUsers\Pages;

use App\Filament\Resources\PlatformUsers\PlatformUserResource;
use App\Models\Platform\PortalSetting;
use App\Models\Platform\User;
use Filament\Resources\Pages\CreateRecord;
use Illuminate\Validation\ValidationException;

class CreatePlatformUser extends CreateRecord
{
    protected static string $resource = PlatformUserResource::class;

    /** Batas jumlah operator dari portal_settings (default seeder 25) — RBAC #9. */
    protected function mutateFormDataBeforeCreate(array $data): array
    {
        $isOperator = in_array($data['role'] ?? null, ['operator', 'superadmin'], true);

        if ($isOperator) {
            $max = PortalSetting::maxOperators();
            $current = User::query()->where('role', 'operator')->count();
            if ($current >= $max) {
                throw ValidationException::withMessages([
                    'role' => "Jumlah operator sudah mencapai batas ({$max}). Nonaktifkan operator lain dulu.",
                ]);
            }
        }

        return $data;
    }

    protected function afterCreate(): void
    {
        $role = $this->record->role === 'superadmin' ? 'operator' : $this->record->role;
        if (in_array($role, ['operator', 'support'], true)) {
            $this->record->syncRoles([$role]);
        }
    }
}
