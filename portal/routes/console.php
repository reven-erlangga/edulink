<?php

use App\Console\Commands;
use App\Services\TenantBilling;
use Illuminate\Support\Facades\Schedule;

// PC-5 — billing gates (daily cron; prod: artisan schedule:run via cron)
Schedule::call(fn () => app(TenantBilling::class)->rollover())->name('tenants-rollover')->daily()->at('02:00');
Schedule::call(fn () => app(TenantBilling::class)->dunning())->name('tenants-dunning')->daily()->at('02:05');
Schedule::call(fn () => app(TenantBilling::class)->suspendOverdue())->name('tenants-suspend-overdue')->daily()->at('02:10');
