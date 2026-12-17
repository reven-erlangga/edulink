<?php

namespace App\Models\Tenancy\Tenant\Concerns;

use App\Models\Tenancy\TenantProvisioningJob;
use Illuminate\Database\Eloquent\Relations\HasMany;

trait HasRelation
{
    public function provisioningJobs(): HasMany
    {
        return $this->hasMany(TenantProvisioningJob::class, 'tenant_id', 'id');
    }
}
