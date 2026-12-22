<?php

namespace App\Filament\Resources\DpaVersions\Pages;

use App\Filament\Resources\DpaVersions\DpaVersionResource;
use Filament\Actions\CreateAction;
use Filament\Resources\Pages\ListRecords;

class ListDpaVersions extends ListRecords
{
    protected static string $resource = DpaVersionResource::class;

    protected function getHeaderActions(): array
    {
        return [
            CreateAction::make(),
        ];
    }
}
