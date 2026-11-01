<?php

namespace App\Console\Commands;

use App\Services\TenantBilling;
use Illuminate\Console\Command;

class TenantsSuspendOverdue extends Command
{
    protected $signature = 'tenants:suspend-overdue';
    protected $description = 'PC-5: past_due lebih dari grace (5d) → suspend tenant + email';

    public function handle(TenantBilling $b): int
    {
        $changed = $b->suspendOverdue();
        $this->info('suspended subscriptions: ' . count($changed));
        return self::SUCCESS;
    }
}
