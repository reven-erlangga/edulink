<?php

namespace App\Console\Commands;

use App\Services\TenantBilling;
use Illuminate\Console\Command;

class TenantsRollover extends Command
{
    protected $signature = 'tenants:rollover';
    protected $description = 'PC-5: trial/period lewat tanpa bayar → past_due (pengganti webhook payment)';

    public function handle(TenantBilling $b): int
    {
        $changed = $b->rollover();
        $this->info('moved to past_due: ' . count($changed));
        return self::SUCCESS;
    }
}
