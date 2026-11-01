<?php

namespace App\Console\Commands;

use App\Services\TenantBilling;
use Illuminate\Console\Command;

class TenantsDunning extends Command
{
    protected $signature = 'tenants:dunning';
    protected $description = 'PC-5: kirim email dunning D-7 / D-1 (Mailpit di dev)';

    public function handle(TenantBilling $b): int
    {
        $n = $b->dunning();
        $this->info('emails sent: ' . $n);
        return self::SUCCESS;
    }
}
