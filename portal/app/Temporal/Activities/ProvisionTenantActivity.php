<?php

declare(strict_types=1);

namespace App\Temporal\Activities;

use App\Models\Tenancy\Tenant\Tenant;
use App\Services\TenantProvisioner;
use InvalidArgumentException;
use Temporal\Activity\ActivityInterface;
use Temporal\Activity\ActivityMethod;

/**
 * Activity provisioning tenant: seluruh step dibuatkan oleh
 * TenantProvisioner yang sudah ada (journal per-step, resume-safe),
 * sehingga retry Temporal melanjutkan dari step yang belum done.
 */
#[ActivityInterface]
class ProvisionTenantActivity
{
    #[ActivityMethod]
    public function provision(array $registration): array
    {
        $tenantId = $registration['tenant_id'] ?? null;
        $passwordHash = $registration['owner_password_hash'] ?? null;
        if (! $tenantId || ! $passwordHash) {
            throw new InvalidArgumentException('tenant_id dan owner_password_hash wajib untuk activity provisioning');
        }

        /** @var Tenant $tenant */
        $tenant = Tenant::query()->findOrFail($tenantId);

        app(TenantProvisioner::class)->provision($tenant, '', $passwordHash);

        $tenant->refresh();

        return [
            'status' => 'completed',
            'tenant_id' => $tenant->id,
            'subdomain' => $tenant->subdomain,
            'db_name' => $tenant->db_name,
            'tenant_status' => $tenant->status,
        ];
    }
}
