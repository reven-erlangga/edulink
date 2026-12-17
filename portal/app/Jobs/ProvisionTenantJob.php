<?php

namespace App\Jobs;

use App\Models\Tenancy\Tenant\Tenant;
use App\Services\TenantProvisioner;
use Illuminate\Bus\Queueable;
use Illuminate\Foundation\Bus\Dispatchable;
use Illuminate\Queue\InteractsWithQueue;
use Illuminate\Queue\SerializesModels;

/**
 * ProvisionTenant — plans/22 §22.3.
 * queue 'tenant-provisioning'; dev pakai QUEUE_CONNECTION=sync.
 */
class ProvisionTenantJob
{
    use Dispatchable, InteractsWithQueue, Queueable, SerializesModels;

    public int $tries = 3; // per-attempt journal menjaga idempotency

    public function __construct(public Tenant $tenant, public string $ownerPassword)
    {
    }

    public function handle(TenantProvisioner $provisioner): void
    {
        $provisioner->provision($this->tenant, $this->ownerPassword);
    }
}
