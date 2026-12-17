<?php

namespace App\Models\Tenancy;

use Illuminate\Database\Eloquent\Model;

/**
 * Journal provisioning — plans/22 §22.3. UNIQUE(tenant_id, step_key);
 * status: pending|running|done|failed.
 */
class TenantProvisioningJob extends Model
{
    protected $table = 'tenant_provisioning_jobs';

    protected $guarded = [];

    public $timestamps = false; // created_at server-side

    protected $casts = [
        'context' => 'array',
        'created_at' => 'datetime',
        'started_at' => 'datetime',
        'finished_at' => 'datetime',
    ];
}
