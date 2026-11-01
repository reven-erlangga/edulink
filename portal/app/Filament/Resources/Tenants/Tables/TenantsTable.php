<?php

namespace App\Filament\Resources\Tenants;

use App\Filament\Resources\Tenants\Actions\TenantActions;
use Filament\Tables\Columns\TextColumn;
use Filament\Tables\Table;

class TenantsTable
{
    public static function configure(Table $table): Table
    {
        return $table
            ->columns([
                TextColumn::make('subdomain')->label('Subdomain')->searchable()
                    ->url(fn ($record) => ViewTenant::getUrl(['record' => $record])),
                TextColumn::make('name')->searchable()->label('Nama yayasan'),
                TextColumn::make('plan_code')->badge()->label('Plan'),
                TextColumn::make('status')->badge()
                    ->formatStateUsing(fn ($state) => $state)
                    ->color(fn (string $state) => match ($state) {
                        'active' => 'success',
                        'provisioning' => 'info',
                        'suspended' => 'warning',
                        'failed' => 'danger',
                        'terminating', 'terminated' => 'gray',
                        default => 'gray',
                    }),
                TextColumn::make('owner_email')->label('Owner'),
                TextColumn::make('provisioned_at')->dateTime('d/m/Y H:i')->placeholder('—'),
            ])
            ->filters([
                //
            ])
            ->recordActions(TenantActions::forTable())
            ->toolbarActions([]);
    }
}
