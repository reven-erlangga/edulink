<?php

namespace App\Filament\Resources\Tenants\Tables;

use App\Filament\Resources\Tenants\Actions\TenantActions;
use App\Filament\Resources\Tenants\Pages\ViewTenant;
use App\Models\Billing\Plan\Plan;
use App\Models\Tenancy\Tenant\Tenant;
use Filament\Tables\Columns\TextColumn;
use Filament\Tables\Filters\SelectFilter;
use Filament\Tables\Table;
use Illuminate\Database\Eloquent\Builder;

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

                TextColumn::make('display_status')
                    ->label('Status')
                    ->badge()
                    ->formatStateUsing(fn ($state) => Tenant::displayStatusLabel((string) $state))
                    ->color(fn ($state) => match ($state) {
                        'ready' => 'success',
                        'waiting_admin' => 'warning',
                        'suspended' => 'danger',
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
                SelectFilter::make('display_status')
                    ->label('Status Sekolah')
                    ->options([
                        'waiting_admin' => 'Menunggu admin sekolah',
                        'ready' => 'Siap dipakai',
                        'suspended' => 'Dihentikan sementara',
                    ])
                    ->query(function (Builder $query, array $data) {
                        if (! ($data['value'] ?? null)) {
                            return $query;
                        }

                        return $query->whereIn('status', match ($data['value']) {
                            'ready' => ['active'],
                            'suspended' => ['suspended'],
                            'waiting_admin' => ['provisioning', 'failed'],
                            default => [],
                        });
                    }),

                SelectFilter::make('plan_code')
                    ->label('Paket Langganan')
                    ->options(fn () => Plan::query()->pluck('name', 'code')->toArray()),
            ])
            ->recordActions(TenantActions::forTable())
            ->toolbarActions([]);
    }
}
