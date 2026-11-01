<?php

namespace App\Filament\Resources\Tenants\Actions;

use App\Jobs\ProvisionTenantJob;
use App\Models\Plan;
use App\Models\Tenant;
use Filament\Actions\Action;
use Filament\Notifications\Notification;
use Illuminate\Database\Eloquent\Model;

class TenantActions
{
    public static function forTable(): array
    {
        return [
            // retry — hanya jika status failed
            Action::make('retry')
                ->label('Retry provisioning')
                ->color('warning')
                ->icon('heroicon-s-arrow-path')
                ->visible(fn (Tenant $record) => $record->status === Tenant::STATUS_FAILED)
                ->requiresConfirmation()
                ->form([
                    \Filament\Forms\Components\TextInput::make('owner_password')
                        ->label('Password owner (ulangi)')
                        ->password()
                        ->required()
                        ->minLength(8),
                ])
                ->action(function (Tenant $record, array $data) {
                    Tenant::query()
                        ->where('id', $record->id)
                        ->update([
                            'status' => Tenant::STATUS_PROVISIONING,
                            'provisioning_started_at' => now(),
                        ]);
                    ProvisionTenantJob::dispatch($record, $data['owner_password']);
                    Notification::make()->title('Provisioning jalan — cek halaman tenant')->success()->send();
                }),

            // suspend / activate
            Action::make('suspend tenant')
                ->label('Suspend')
                ->color('danger')
                ->visible(fn (Tenant $record) => $record->status === Tenant::STATUS_ACTIVE)
                ->requiresConfirmation()
                ->action(function (Tenant $record) {
                    self::setStatus($record, Tenant::STATUS_SUSPENDED, 'tenant.suspended', 'Suspended — tenant app akan menolak request (403)');
                    \App\Models\Subscription::query()->where('tenant_id', $record->id)
                        ->whereIn('status', ['trial', 'active'])->update(['status' => 'suspended']);
                    app(\App\Services\FastApi::class)->invalidateTenantCache($record->id);
                }),
            Action::make('activate')
                ->label('Activate')
                ->color('success')
                ->visible(fn (Tenant $record) => in_array($record->status, [Tenant::STATUS_SUSPENDED, Tenant::STATUS_FAILED], true))
                ->requiresConfirmation()
                ->action(function (Tenant $record) {
                    self::setStatus($record, Tenant::STATUS_ACTIVE, 'tenant.activated');
                    \App\Models\Subscription::query()->where('tenant_id', $record->id)
                        ->where('status', 'suspended')->update(['status' => 'active']);
                    app(\App\Services\FastApi::class)->invalidateTenantCache($record->id);
                }),

            // markPaid (P1 quick operations — sebelum payment gateway)
            Action::make('markPaid')
                ->label('Mark paid')
                ->visible(fn (Tenant $record) => $record->status === Tenant::STATUS_ACTIVE)
                ->action(function (Tenant $record) {
                    $sub = \App\Models\Subscription::query()
                        ->where('tenant_id', $record->id)->orderByDesc('created_at')->first();
                    if ($sub) {
                        app(\App\Services\TenantBilling::class)->markPaid($sub, 'manual');
                        \App\Models\PlatformAuditLog::query()->create([
                            'id' => (string) \Illuminate\Support\Str::uuid(),
                            'actor_platform_user_id' => auth()->id(),
                            'action' => 'subscription.marked_paid',
                            'target_type' => 'tenant',
                            'target_id' => $record->id,
                            'payload' => json_encode(['tenant' => $record->subdomain]),
                            'created_at' => now(),
                        ]);
                        Notification::make()->title('Invoice ditandai lunas (manual)')->success()->send();
                    } else {
                        app(\App\Services\TenantBilling::class)
                            ->ensureTrialSubscription($record->id, $record->plan_code);
                        app(\App\Services\TenantBilling::class)
                            ->markPaid(\App\Models\Subscription::query()->where('tenant_id', $record->id)->firstOrFail(), 'manual');
                        Notification::make()->title('Subscription dibuat + dibayar')->success()->send();
                    }
                }),
        ];
    }

    private static function setStatus(Model $record, string $status, string $action, ?string $notice = null): void
    {
        $record->update(['status' => $status]);
        \App\Models\PlatformAuditLog::query()->create([
            'id' => (string) \Illuminate\Support\Str::uuid(),
            'actor_platform_user_id' => auth()->id(),
            'action' => $action,
            'target_type' => 'tenant',
            'target_id' => $record->id,
            'payload' => json_encode(['status' => $status]),
            'created_at' => now(),
        ]);
        Notification::make()->title($notice ?? $action)->success()->send();
    }

    private static function auditAllMap(Model $record, string $action): void
    {
        \App\Models\PlatformAuditLog::query()->create([
            'id' => (string) \Illuminate\Support\Str::uuid(),
            'actor_platform_user_id' => auth()->id(),
            'action' => $action,
            'target_type' => 'tenant',
            'target_id' => $record->id,
            'payload' => json_encode(['tenant' => $record->subdomain]),
            'created_at' => now(),
        ]);
    }
}
