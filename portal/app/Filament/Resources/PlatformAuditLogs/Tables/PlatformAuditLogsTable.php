<?php

namespace App\Filament\Resources\PlatformAuditLogs\Tables;

use Filament\Tables\Columns\TextColumn;
use Filament\Tables\Table;

class PlatformAuditLogsTable
{
    public static function configure(Table $table): Table
    {
        return $table
            ->columns([
                TextColumn::make('created_at')
                    ->label('Waktu')
                    ->dateTime('d/m/Y H:i')
                    ->sortable(),
                TextColumn::make('actor.email')
                    ->label('Aktor')
                    ->placeholder('—'),
                TextColumn::make('action')
                    ->badge()
                    ->searchable(),
                TextColumn::make('target_type')
                    ->label('Target')
                    ->searchable(),
                TextColumn::make('reason')
                    ->placeholder('—')
                    ->wrap(),
            ])
            ->defaultSort('created_at', 'desc')
            ->recordActions([])  // no edit actions
            ->toolbarActions([]);
    }
}
