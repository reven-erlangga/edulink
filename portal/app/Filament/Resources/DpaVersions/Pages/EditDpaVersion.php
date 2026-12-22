<?php

namespace App\Filament\Resources\DpaVersions\Pages;

use App\Filament\Resources\DpaVersions\DpaVersionResource;
use Filament\Actions\DeleteAction;
use Filament\Resources\Pages\EditRecord;

class EditDpaVersion extends EditRecord
{
    protected static string $resource = DpaVersionResource::class;

    protected function getHeaderActions(): array
    {
        return [
            DeleteAction::make(),
        ];
    }
}
