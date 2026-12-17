<?php

declare(strict_types=1);

namespace App\Filament\Resources\SupportTickets\Widgets;

use App\Models\Support\Ticket\Ticket;
use Filament\Widgets\StatsOverviewWidget as BaseWidget;
use Filament\Widgets\StatsOverviewWidget\Stat;

class SupportTicketStatsOverview extends BaseWidget
{
    protected static bool $isLazy = false;

    protected function getStats(): array
    {
        $total = Ticket::query()->count();
        $open = Ticket::query()->open()->count();
        $urgent = Ticket::query()->urgent()->count();
        $resolved = Ticket::query()->resolved()->count();

        return [
            Stat::make('Total Tiket Masuk', (string) $total)
                ->description('Seluruh tiket kendala yayasan')
                ->descriptionIcon('heroicon-m-ticket')
                ->color('primary')
                ->chart([2, 3, 5, 4, 6, $total]),

            Stat::make('Tiket Aktif / Terbuka', (string) $open)
                ->description($urgent > 0 ? "{$urgent} berstatus mendesak (urgent)" : 'Membutuhkan respon tim teknis')
                ->descriptionIcon('heroicon-m-chat-bubble-left-ellipsis')
                ->color($urgent > 0 ? 'danger' : ($open > 0 ? 'warning' : 'gray'))
                ->chart([1, 2, 2, 3, 2, $open]),

            Stat::make('Tiket Selesai / Ditutup', (string) $resolved)
                ->description('Telah terselesaikan tuntas')
                ->descriptionIcon('heroicon-m-check-badge')
                ->color('success')
                ->chart([0, 1, 2, 3, 4, $resolved]),
        ];
    }
}
