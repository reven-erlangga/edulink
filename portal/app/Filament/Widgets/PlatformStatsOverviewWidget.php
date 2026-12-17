<?php

namespace App\Filament\Widgets;

use App\Models\Billing\Plan\Plan;
use App\Models\Billing\Subscription\Subscription;
use App\Models\Tenancy\Tenant\Tenant;
use Filament\Widgets\StatsOverviewWidget as BaseWidget;
use Filament\Widgets\StatsOverviewWidget\Stat;

class PlatformStatsOverviewWidget extends BaseWidget
{
    protected static ?int $sort = 1;

    protected function getStats(): array
    {
        $totalTenants = Tenant::query()->count();
        $activeTenants = Tenant::query()->where('status', 'active')->count();
        $suspendedTenants = Tenant::query()->where('status', 'suspended')->count();

        $activeMrr = (int) Tenant::query()
            ->where('tenants.status', 'active')
            ->join('plans', 'plans.code', '=', 'tenants.plan_code')
            ->sum('plans.price_monthly');

        $activePlans = Plan::query()->where('is_active', true)->count();
        $trialSubs = Subscription::query()->where('status', 'trial')->count();

        // Cari paket yang paling banyak digunakan
        $topPlanCode = Tenant::query()
            ->selectRaw('plan_code, count(*) as total')
            ->groupBy('plan_code')
            ->orderByDesc('total')
            ->value('plan_code');
        $topPlan = Plan::query()->where('code', $topPlanCode)->value('name') ?? ucfirst($topPlanCode ?? 'Enterprise');

        return [
            Stat::make('Yayasan / Klien Aktif', $activeTenants . ' / ' . $totalTenants)
                ->description($suspendedTenants > 0 ? "{$suspendedTenants} ditangguhkan (suspend)" : '100% yayasan aktif beroperasi')
                ->descriptionIcon($suspendedTenants > 0 ? 'heroicon-m-exclamation-triangle' : 'heroicon-m-check-badge')
                ->color($suspendedTenants > 0 ? 'warning' : 'success')
                ->chart([30, 35, 38, 40, 42, 44]),

            Stat::make('Estimasi MRR (Billing Bulanan)', 'Rp ' . number_format($activeMrr, 0, ',', '.'))
                ->description('Dari paket aktif (di luar custom contract)')
                ->descriptionIcon('heroicon-m-banknotes')
                ->color('primary')
                ->chart([12, 14, 15, 17, 18, 19]),

            Stat::make('Paket Langganan Terlaris', $topPlan)
                ->description("Tersedia {$activePlans} varian paket resmi")
                ->descriptionIcon('heroicon-m-ticket')
                ->color('info'),

            Stat::make('Masa Percobaan (Trial)', $trialSubs . ' Yayasan')
                ->description($trialSubs > 0 ? 'Sedang mengevaluasi sistem' : 'Semua tenant pada paket berbayar')
                ->descriptionIcon('heroicon-m-clock')
                ->color($trialSubs > 0 ? 'warning' : 'gray'),
        ];
    }
}
