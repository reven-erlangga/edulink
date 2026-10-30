<?php

namespace App\Filament\Resources\PlatformAuditLogs\Schemas;

use Filament\Infolists\Components\TextEntry;
use Filament\Schemas\Schema;

class PlatformAuditLogInfolist
{
    public static function configure(Schema $schema): Schema
    {
        return $schema->components([
            TextEntry::make('action'),
            TextEntry::make('actor.email')->label('Aktor platform'),
            TextEntry::make('target_type')->label('Target tipe'),
            TextEntry::make('target_id')->copyable(),
            TextEntry::make('reason')->label('Alasan'),
            TextEntry::make('payload')
                ->formatStateUsing(fn ($state) => json_encode($state, JSON_PRETTY_PRINT | JSON_UNESCAPED_UNICODE))
                ->columnSpanFull(),
            TextEntry::make('created_at')->label('Waktu')->dateTime('d/m/Y H:i'),
        ]);
    }
}
