<?php

namespace App\Filament\Resources\Tenants\Tables;

use App\Filament\Resources\Tenants\Actions\TenantActions;
use App\Filament\Resources\Tenants\Pages\ViewTenant;
use App\Models\Billing\Plan\Plan;
use Filament\Tables\Columns\TextColumn;
use Filament\Tables\Filters\SelectFilter;
use Filament\Tables\Table;

class TenantsTable
{
    public static function configure(Table $table): Table
    {
        return $table
            ->columns([
                TextColumn::make('subdomain')
                    ->label('Subdomain')
                    ->icon('heroicon-m-globe-alt')
                    ->searchable()
                    ->sortable()
                    ->url(fn ($record) => ViewTenant::getUrl(['record' => $record])),

                TextColumn::make('name')
                    ->label('Nama Yayasan')
                    ->searchable()
                    ->sortable()
                    ->weight('bold'),

                TextColumn::make('plan_code')
                    ->label('Paket')
                    ->badge()
                    ->formatStateUsing(fn ($state) => strtoupper($state))
                    ->color(fn (string $state) => match (strtolower($state)) {
                        'basic' => 'gray',
                        'standard' => 'info',
                        'pro' => 'primary',
                        'enterprise' => 'warning',
                        default => 'gray',
                    })
                    ->sortable(),

                TextColumn::make('status')
                    ->label('Status')
                    ->badge()
                    ->formatStateUsing(fn ($state) => match ($state) {
                        'active' => 'Aktif',
                        'provisioning' => 'Proses...',
                        'suspended' => 'Ditangguhkan',
                        'failed' => 'Gagal',
                        'terminating' => 'Menghapus',
                        'terminated' => 'Dihapus',
                        default => ucfirst($state),
                    })
                    ->color(fn (string $state) => match ($state) {
                        'active' => 'success',
                        'provisioning' => 'info',
                        'suspended' => 'warning',
                        'failed' => 'danger',
                        'terminating', 'terminated' => 'gray',
                        default => 'gray',
                    })
                    ->sortable(),

                TextColumn::make('owner_email')
                    ->label('Email Owner')
                    ->copyable()
                    ->searchable(),

                TextColumn::make('provisioned_at')
                    ->label('Aktif Sejak')
                    ->dateTime('d/m/Y H:i')
                    ->placeholder('—')
                    ->sortable(),
            ])
            ->defaultSort('created_at', 'desc')
            ->filters([
                SelectFilter::make('status')
                    ->label('Status Operasional')
                    ->options([
                        'active' => 'Aktif',
                        'suspended' => 'Ditangguhkan (Suspended)',
                        'provisioning' => 'Sedang Diproses',
                        'failed' => 'Gagal',
                    ]),

                SelectFilter::make('plan_code')
                    ->label('Paket Langganan')
                    ->options(fn () => Plan::query()->pluck('name', 'code')->toArray()),
            ])
            ->recordActions(TenantActions::forTable())
            ->toolbarActions([]);
    }
}
