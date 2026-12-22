<?php

namespace App\Filament\Pages;

use App\Filament\Resources\Tenants\TenantResource;
use Filament\Pages\Dashboard as BaseDashboard;

class Dashboard extends BaseDashboard
{
    public static function shouldRegisterNavigation(): bool
    {
        // Dashboard platform (termasuk MRR) hanya untuk operator — support
        // mendarat langsung ke daftar sekolah (homeUrl panel).
        return auth()->user()?->hasRole('operator') ?? false;
    }

    public function mount(): mixed
    {
        // Support tidak punya akses dashboard platform — langsung ke daftar sekolah.
        if (! (auth()->user()?->hasRole('operator') ?? false)) {
            return redirect(TenantResource::getUrl());
        }

        parent::mount();

        return null;
    }
}
