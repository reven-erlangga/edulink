<?php

namespace App\Filament\Resources\Tenants\Pages;

use App\Filament\Resources\Tenants\TenantResource;
use App\Jobs\ProvisionTenantJob;
use App\Services\TenantProvisioner;
use Filament\Notifications\Notification;
use Filament\Resources\Pages\CreateRecord;

class CreateTenant extends CreateRecord
{
    protected static string $resource = TenantResource::class;

    protected ?bool $hasDatabaseTransactions = false;

    protected function mutateFormDataBeforeCreate(array $data): array
    {
        // UUID kita set manual supaya samakan dengan organization id di tenant DB
        $data['id'] = (string) \Illuminate\Support\Str::uuid();
        $data['db_name'] = 'edulink_org_' . $data['subdomain'];
        $data['status'] = \App\Models\Tenancy\Tenant\Tenant::STATUS_PROVISIONING;
        $data['provisioning_started_at'] = now();
        $this->ownerPassword = $data['owner_password'];
        unset($data['owner_password']); // tidak tersimpan di tenants table

        return $data;
    }

    protected \Closure|string|null $beforeCreate = null;

    public string $ownerPassword;

    protected function afterCreate(): void
    {
        $tenant = $this->record;

        try {
            // PC-1: sync (QUEUE_CONNECTION=sync) — job langsung jalan di sini
            ProvisionTenantJob::dispatch($tenant, $this->ownerPassword);
        } catch (\Throwable $e) {
            Notification::make()->title('Provisioning GAGAL')
                ->body(substr($e->getMessage(), 0, 300))
                ->danger()->send();
        }
    }
}
