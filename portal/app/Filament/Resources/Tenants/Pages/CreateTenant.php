<?php

namespace App\Filament\Resources\Tenants\Pages;

use App\Filament\Resources\Tenants\TenantResource;
use App\Jobs\ProvisionTenantJob;
use App\Models\Tenancy\Tenant\Tenant;
use App\Services\SchoolInvitations;
use App\Services\TemporalRegistration;
use App\Services\TenantProvisioner;
use Filament\Notifications\Notification;
use Filament\Resources\Pages\CreateRecord;
use Illuminate\Support\Facades\Hash;
use Illuminate\Support\Str;

class CreateTenant extends CreateRecord
{
    protected static string $resource = TenantResource::class;

    protected ?bool $hasDatabaseTransactions = false;

    protected function mutateFormDataBeforeCreate(array $data): array
    {
        // UUID kita set manual supaya samakan dengan organization id di tenant DB
        $data['id'] = (string) Str::uuid();
        $data['db_name'] = TenantProvisioner::generateDbName($data['subdomain']);
        $data['status'] = Tenant::STATUS_PROVISIONING;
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

        // Undangan aktivasi ke email admin pertama (token sekali pakai; lama hangus).
        try {
            app(SchoolInvitations::class)->issue(
                $tenant,
                $tenant->owner_email,
                $tenant->owner_phone ?? null,
                auth()->id(),
            );
            Notification::make()->title('Undangan aktivasi terkirim ke '.$tenant->owner_email)->success()->send();
        } catch (\Throwable) {
            // Provisioning tetap jalan; operator dapat mengirim ulang dari daftar sekolah.
        }

        try {
            // Jalur utama: workflow Temporal PHP (pembuatan database tenant
            // dilakukan activity Temporal). Fallback ke job Laravel lama
            // bila workflow tidak dapat dimulai.
            $started = app(TemporalRegistration::class)->start([
                'tenant_id' => $tenant->id,
                'yayasan_name' => $tenant->name,
                'subdomain' => $tenant->subdomain,
                'db_name' => $tenant->db_name,
                'plan_code' => $tenant->plan_code,
                'owner_email' => $tenant->owner_email,
                'owner_name' => $tenant->name.' Owner',
                'owner_password_hash' => Hash::make($this->ownerPassword),
            ]);
            if (! $started) {
                ProvisionTenantJob::dispatch($tenant, $this->ownerPassword);
                Notification::make()->title('Workflow Temporal tidak terjangkau — fallback ke provisioning Laravel')
                    ->warning()->send();
            }
        } catch (\Throwable $e) {
            try {
                ProvisionTenantJob::dispatch($tenant, $this->ownerPassword);
            } catch (\Throwable) {
                // notification di bawah tetap menunjukkan kegagalan awal
            }
            Notification::make()->title('Provisioning GAGAL')
                ->body(substr($e->getMessage(), 0, 300))
                ->danger()->send();
        }
    }
}
