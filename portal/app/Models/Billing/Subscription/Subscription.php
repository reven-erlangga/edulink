<?php

namespace App\Models\Billing\Subscription;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

/**
 * Langganan tenant — plans/22 §22.3 (PC-5). Skema dari migration platform 0006.
 */
class Subscription extends Model
{
    protected $table = 'subscriptions';

    protected $guarded = [];

    protected $keyType = 'string';

    public $incrementing = false;

    protected $casts = [
        'trial_ends_at' => 'datetime',
        'current_period_start' => 'datetime',
        'current_period_end' => 'datetime',
        'canceled_at' => 'datetime',
    ];

    protected static function booted(): void
    {
        static::creating(function ($m) {
            // id uuid — tidak auto dari postgres (migration id tanpa default)
            $m->id = $m->id ?? (string) Str::uuid();
        });
    }
}
