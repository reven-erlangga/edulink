<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

/**
 * Paket langganan — `plans` (plans/17 §17.4). Harga = BARIS DATABASE,
 * diedit superadmin lewat Filament (Plan Builder), bukan hardcode.
 */
class Plan extends Model
{
    protected $table = 'plans';

    protected $keyType = 'string';

    public $incrementing = false;

    protected $casts = [
        'price_monthly' => 'integer',
        'price_yearly' => 'integer',
        'trial_days' => 'integer',
        'trial_max_students' => 'integer',
        'max_schools' => 'integer',
        'max_students' => 'integer',
        'max_storage_gb' => 'integer',
        'max_admin_users' => 'integer',
        'max_teacher_users' => 'integer',
        'retention_days_after_terminate' => 'integer',
        'is_active' => 'boolean',
    ];
}
