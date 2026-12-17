<?php

namespace App\Filament\Resources\Plans\Pages;

use App\Filament\Resources\Plans\PlanResource;
use Filament\Actions\Action;
use Filament\Actions\CreateAction;
use Filament\Resources\Pages\ListRecords;

class ListPlans extends ListRecords
{
    protected static string $resource = PlanResource::class;

    protected function getHeaderActions(): array
    {
        return [
            Action::make('exportPdf')
                ->label('Export Brosur PDF')
                ->icon('heroicon-o-arrow-down-tray')
                ->color('success')
                ->url(route('admin.plans.export-pdf'))
                ->openUrlInNewTab(),
            CreateAction::make()
                ->label('Buat Paket Baru'),
        ];
    }
}
