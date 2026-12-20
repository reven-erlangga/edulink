<?php

namespace App\Console\Commands;

use App\Models\Billing\Plan\Plan;
use App\Models\Tenancy\Tenant\Tenant;
use App\Services\TenantProvisioner;
use Illuminate\Console\Command;
use Illuminate\Support\Str;

/**
 * tenants:provision "Yayasan Yadika" yadika owner@yadika.sch.id secret123 --plan=basic
 * Provider Wizard-A flow via CLI — dipakai PC-1 verification & ops testing.
 */
class TenantProvisionCommand extends Command
{
    protected $signature = 'tenants:provision {name} {subdomain} {email} {password} {--plan=basic}';

    protected $description = 'Provision 1 tenant (catalog row + dedicated DB clone + owner) — plans/22';

    public function handle(TenantProvisioner $provisioner): int
    {
        $name = $this->argument('name');
        $subdomain = strtolower($this->argument('subdomain'));
        $email = $this->argument('email');
        $password = $this->argument('password');
        $plan = $this->option('plan');

        // resolve plan code
        $exists = Plan::query()->where('code', $plan)->exists();
        if (! $exists) {
            $this->error("plan `$plan` tidak ditemukan di DB platform");

            return self::FAILURE;
        }

        // reuse jika sudah ada (provisioning/failed) — retry-safe
        $tenant = Tenant::query()->where('subdomain', $subdomain)->first();
        if ($tenant) {
            if (! in_array($tenant->status, [Tenant::STATUS_PROVISIONING, Tenant::STATUS_FAILED], true)) {
                $this->error("tenant `$subdomain` status={$tenant->status} — tidak bisa re-provision");

                return self::FAILURE;
            }
            $this->warn("reuse tenant row id={$tenant->id} (status={$tenant->status})");
        } else {
            $tenant = Tenant::query()->create([
                'id' => (string) Str::uuid(),
                'subdomain' => $subdomain,
                'name' => $name,
                'db_name' => $subdomain ? TenantProvisioner::generateDbName($subdomain) : null,
                'plan_code' => $plan,
                'status' => Tenant::STATUS_PROVISIONING,
                'owner_email' => $email,
                'provisioning_started_at' => now(),
                'provisioned_by' => null, // CLI ops
            ]);
        }

        try {
            $provisioner->provision($tenant, $password);
            $tenant->refresh();
            $this->info("PROVISIONED subdomain={$tenant->subdomain} db={$tenant->db_name} status={$tenant->status}");
            $steps = $tenant->provisioningJobs()->pluck('status', 'step_key')->all();
            foreach ($steps as $k => $v) {
                $this->line("    $k: $v");
            }

            return self::SUCCESS;
        } catch (\Throwable $e) {
            $this->error('FAILED: '.substr($e->getMessage(), 0, 500));

            return self::FAILURE;
        }
    }
}
