<?php

namespace App\Filament\Resources\SupportTickets\Pages;

use App\Filament\Resources\SupportTickets\SupportTicketResource;
use App\Filament\Resources\SupportTickets\Widgets\SupportTicketStatsOverview;
use App\Models\Support\Ticket\Ticket;
use Filament\Resources\Pages\ListRecords;
use Filament\Schemas\Components\Tabs\Tab;
use Illuminate\Database\Eloquent\Builder;

class ListSupportTickets extends ListRecords
{
    protected static string $resource = SupportTicketResource::class;

    protected function getHeaderWidgets(): array
    {
        return [
            SupportTicketStatsOverview::class,
        ];
    }

    public function getTabs(): array
    {
        $openCount = Ticket::query()->open()->count();
        $urgentCount = Ticket::query()->urgent()->count();
        $resolvedCount = Ticket::query()->resolved()->count();

        return [
            'all' => Tab::make('Semua')
                ->badge(Ticket::count()),

            'open' => Tab::make('Aktif & Terbuka')
                ->badge($openCount > 0 ? (string) $openCount : null)
                ->badgeColor('warning')
                ->modifyQueryUsing(fn (Builder $query) => $query->open()),

            'urgent' => Tab::make('Mendesak (Urgent)')
                ->badge($urgentCount > 0 ? (string) $urgentCount : null)
                ->badgeColor('danger')
                ->modifyQueryUsing(fn (Builder $query) => $query->urgent()),

            'resolved' => Tab::make('Selesai / Ditutup')
                ->badge($resolvedCount > 0 ? (string) $resolvedCount : null)
                ->badgeColor('success')
                ->modifyQueryUsing(fn (Builder $query) => $query->resolved()),
        ];
    }

    public function getDefaultActiveTab(): string|int|null
    {
        return 'all';
    }

    protected function getHeaderActions(): array
    {
        return [];
    }
}
