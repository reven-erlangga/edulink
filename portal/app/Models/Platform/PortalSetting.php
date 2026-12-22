<?php

namespace App\Models\Platform;

use Illuminate\Database\Eloquent\Model;

class PortalSetting extends Model
{
    protected $table = 'portal_settings';

    protected $primaryKey = 'key';

    public $incrementing = false;

    protected $keyType = 'string';

    protected $guarded = [];

    /** Tabel hanya punya updated_at (tanpa created_at). */
    const CREATED_AT = null;

    public static function getValue(string $key, mixed $default = null): mixed
    {
        $row = static::query()->where('key', $key)->first();

        return $row?->value ?? $default;
    }

    public static function invitationExpiryDays(): int
    {
        return max(1, (int) static::getValue('invitation_expiry_days', 1));
    }

    public static function maxOperators(): int
    {
        return max(1, (int) static::getValue('max_operators', 25));
    }
}
