<?php

namespace App\Models\Platform;

use App\Traits\Common\HasLog;
use Database\Factories\Platform\UserFactory;
use Filament\Models\Contracts\FilamentUser;
use Filament\Models\Contracts\HasAvatar;
use Filament\Models\Contracts\HasName;
use Filament\Panel;
use Illuminate\Auth\Passwords\CanResetPassword;
use Illuminate\Database\Eloquent\Concerns\HasUuids;
use Illuminate\Database\Eloquent\Factories\HasFactory;
use Illuminate\Foundation\Auth\User as Authenticatable;
use Illuminate\Notifications\Notifiable;
use Spatie\Permission\Traits\HasRoles;

/**
 * Superadmin/support internal — tabel `platform_users` (plans/04 §4.2).
 *
 * DB ini = `edulink_platform` (bukan tenant!). Skema DIBUAT ALEMBIC — Laravel
 * tidak pernah migrate di sini (migrations default dibuang).
 */
class User extends Authenticatable implements FilamentUser, HasAvatar, HasName
{
    /** @use HasFactory<UserFactory> */
    use CanResetPassword, HasFactory, HasLog, HasRoles, HasUuids, Notifiable;

    /** Broker reset menulis atribut `password`; kolom aslinya `password_hash`. */
    public function setPasswordAttribute(mixed $value): void
    {
        $this->attributes[$this->authPasswordName] = $value;
    }

    protected $table = 'platform_users';

    protected $guarded = [];

    protected $keyType = 'string';

    public $incrementing = false;

    protected $authPasswordName = 'password_hash';

    protected $rememberTokenName = null;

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
