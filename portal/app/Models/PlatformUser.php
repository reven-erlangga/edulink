<?php

namespace App\Models;

use Filament\Models\Contracts\FilamentUser;
use Filament\Panel;
use Illuminate\Foundation\Auth\User as Authenticatable;
use Illuminate\Notifications\Notifiable;

/**
 * Superadmin/support internal — tabel `platform_users` (plans/04 §4.2).
 *
 * DB ini = `edulink_platform` (bukan tenant!). Skema DIBUAT ALEMBIC — Laravel
 * tidak pernah migrate di sini (migrations default dibuang).
 */
class PlatformUser extends Authenticatable implements FilamentUser
{
    use Notifiable;

    protected $table = 'platform_users';

    protected $keyType = 'string';

    public $incrementing = false;

    protected $casts = [
        'is_active' => 'boolean',
        'last_login_at' => 'datetime',
    ];

    protected $hidden = ['password_hash', 'totp_secret'];

    /** Filamen: hanya user aktif yang boleh masuk panel. */
    public function canAccessPanel(Panel $panel): bool
    {
        return (bool) $this->is_active;
    }

    public function getFilamentName(): string
    {
        return $this->full_name ?? $this->email;
    }

    public function getAuthPassword()
    {
        return $this->password_hash;
    }

    public function getFilamentAvatarUrl(): ?string
    {
        return null;
    }
}
