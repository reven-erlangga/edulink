<?php

namespace App\Filament\Resources\Plans\Tables;

use App\Models\Billing\Plan\Plan;
use Filament\Actions\BulkActionGroup;
use Filament\Actions\DeleteBulkAction;
use Filament\Actions\EditAction;
use Filament\Tables\Columns\IconColumn;
use Filament\Tables\Columns\TextColumn;
use Filament\Tables\Filters\TernaryFilter;
use Filament\Tables\Table;

class PlansTable
{
    public static function configure(Table $table): Table
    {
        return $table
            ->columns([
                TextColumn::make('sort_order')
                    ->label('#')
                    ->sortable(),

                TextColumn::make('name')
                    ->label('Nama Paket')
                    ->searchable()
                    ->sortable()
                    ->weight('bold')
                    ->description(fn (Plan $record): ?string => $record->description),

                TextColumn::make('code')
                    ->label('Kode')
                    ->badge()
                    ->color('gray')
                    ->searchable(),

                TextColumn::make('price_monthly')
                    ->label('Harga / Bulan')
                    ->formatStateUsing(function (?int $state): string {
                        if ($state === null || $state === 0) {
                            return 'Hubungi Admin';
                        }
                        return 'Rp ' . number_format($state, 0, ',', '.');
                    })
                    ->badge(fn (?int $state): bool => empty($state))
                    ->color(fn (?int $state): string => empty($state) ? 'warning' : 'gray')
                    ->sortable(),

                TextColumn::make('max_schools')
                    ->label('Batas Sekolah')
                    ->formatStateUsing(fn (?int $state): string => $state ? "{$state} Sekolah" : 'Unlimited')
                    ->badge(fn (?int $state): bool => empty($state))
                    ->color(fn (?int $state): string => empty($state) ? 'success' : 'gray')
                    ->sortable(),

                TextColumn::make('max_students')
                    ->label('Batas Siswa')
                    ->formatStateUsing(fn (?int $state): string => $state ? number_format($state, 0, ',', '.') . ' Siswa' : 'Unlimited')
                    ->badge(fn (?int $state): bool => empty($state))
                    ->color(fn (?int $state): string => empty($state) ? 'success' : 'gray')
                    ->sortable(),

                TextColumn::make('features')
                    ->label('Modul Aktif')
                    ->formatStateUsing(function ($state): string {
                        $total = count(Plan::AVAILABLE_MODULES);
                        if (! is_array($state)) {
                            return "0 / {$total} Modul";
                        }
                        $active = count(array_filter($state, fn ($val) => (bool) $val));
                        return "{$active} / {$total} Modul";
                    })
                    ->badge()
                    ->color('info'),

                IconColumn::make('is_active')
                    ->label('Aktif')
                    ->boolean()
                    ->sortable(),

                IconColumn::make('is_public')
                    ->label('Publik')
                    ->boolean()
                    ->sortable(),
            ])
            ->defaultSort('sort_order', 'asc')
            ->filters([
                TernaryFilter::make('is_active')
                    ->label('Status Aktif')
                    ->placeholder('Semua')
                    ->trueLabel('Hanya Paket Aktif')
                    ->falseLabel('Hanya Paket Nonaktif'),

                TernaryFilter::make('is_public')
                    ->label('Visibilitas Publik')
                    ->placeholder('Semua')
                    ->trueLabel('Tampil di Publik')
                    ->falseLabel('Disembunyikan'),
            ])
            ->recordActions([
                EditAction::make()
                    ->icon('heroicon-m-pencil-square'),
            ])
            ->toolbarActions([
                BulkActionGroup::make([
                    DeleteBulkAction::make(),
                ]),
            ]);
    }
}
