<?php

namespace App\Models\Billing\Invoice\Concerns;

use App\Models\Billing\Subscription\Subscription;
use App\Models\Tenancy\Tenant\Tenant;
use Illuminate\Database\Eloquent\Relations\BelongsTo;

trait HasRelation
{
    public function tenant(): BelongsTo
    {
        return $this->belongsTo(Tenant::class, 'tenant_id');
    }

    public function subscription(): BelongsTo
    {
        return $this->belongsTo(Subscription::class, 'subscription_id');
    }
}
