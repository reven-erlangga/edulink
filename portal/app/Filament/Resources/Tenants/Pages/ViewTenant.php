<?php

namespace App\Filament\Resources\Tenants\Pages;

use App\Filament\Resources\Tenants\TenantResource;
use Filament\Resources\Pages\ViewRecord;
use Filament\Schemas\Schema;
use Filament\Infolists\Components\TextEntry;
use App\Models\Tenant;

class ViewTenant extends ViewRecord
{
    protected static string $resource = TenantResource::class;

    public function getHeaderActions(): array
    {
        return \App\Filament\Resources\Tenants\Actions\TenantActions::forTable();
    }

    public function infolist(Schema $schema): Schema
    {
        return $schema->components([
            TextEntry::make('subdomain')->label('Subdomain'),
            TextEntry::make('db_name')->label('Database'),
            TextEntry::make('status')->badge(),
            TextEntry::make('plan_code'),
            TextEntry::make('owner_email'),
            TextEntry::make('provisioned_at')->dateTime('d/m/Y H:i')
                ->placeholder('—'),
            TextEntry::make('steps_status')
                ->label('Provisioning steps')
                ->formatStateUsing(function ($record) {
                    /** @var Tenant $record */
                    return $record->provisioningJobs
                        ->map(fn ($j) => $j->status === 'failed'
                            ? sprintf('✗ %s (x%d): %s', $j->step_key, $j->attempt, substr((string) $j->error, 0, 120))
                            : sprintf('%s %s', $j->status === 'done' ? '✓' : '…', $j->step_key))
                        ->implode("\n");
                })
                ->columnSpanFull()
                ->listWithLineBreaks()
                ->copyable(false),
        ]);
    }
}
