<?php

namespace App\Filament\Resources\Tenants\Actions;

use App\Jobs\ProvisionTenantJob;
use App\Models\Billing\Plan\Plan;
use App\Models\Billing\Subscription\Subscription;
use App\Models\Platform\AuditLog\AuditLog;
use App\Models\Tenancy\Tenant\Tenant;
use App\Services\FastApi;
use App\Services\TemporalRegistration;
use App\Services\TenantBilling;
use Filament\Actions\Action;
use Filament\Forms\Components\Select;
use Filament\Forms\Components\TextInput;
use Filament\Notifications\Notification;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Facades\Hash;
use Illuminate\Support\Str;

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
                    TextInput::make('owner_password')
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
                    $started = app(TemporalRegistration::class)->start([
                        'tenant_id' => $record->id,
                        'yayasan_name' => $record->name,
                        'subdomain' => $record->subdomain,
                        'db_name' => $record->db_name,
                        'plan_code' => $record->plan_code,
                        'owner_email' => $record->owner_email,
                        'owner_name' => $record->name.' Owner',
                        'owner_password_hash' => Hash::make($data['owner_password']),
                    ]);
                    if (! $started) {
                        ProvisionTenantJob::dispatch($record, $data['owner_password']);
                    }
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
                    Subscription::query()->where('tenant_id', $record->id)
                        ->whereIn('status', ['trial', 'active'])->update(['status' => 'suspended']);
                    app(FastApi::class)->invalidateTenantCache($record->id);
                }),
            Action::make('activate')
                ->label('Activate')
                ->color('success')
                ->visible(fn (Tenant $record) => in_array($record->status, [Tenant::STATUS_SUSPENDED, Tenant::STATUS_FAILED], true))
                ->requiresConfirmation()
                ->action(function (Tenant $record) {
                    self::setStatus($record, Tenant::STATUS_ACTIVE, 'tenant.activated');
                    Subscription::query()->where('tenant_id', $record->id)
                        ->where('status', 'suspended')->update(['status' => 'active']);
                    app(FastApi::class)->invalidateTenantCache($record->id);
                }),

            // markPaid (P1 quick operations — sebelum payment gateway)
            Action::make('markPaid')
                ->label('Mark paid')
                ->visible(fn (Tenant $record) => $record->status === Tenant::STATUS_ACTIVE)
                ->action(function (Tenant $record) {
                    $sub = Subscription::query()
                        ->where('tenant_id', $record->id)->orderByDesc('created_at')->first();
                    if ($sub) {
                        app(TenantBilling::class)->markPaid($sub, 'manual');
                        AuditLog::query()->create([
                            'id' => (string) Str::uuid(),
                            'actor_platform_user_id' => auth()->id(),
                            'action' => 'subscription.marked_paid',
                            'target_type' => 'tenant',
                            'target_id' => $record->id,
                            'payload' => json_encode(['tenant' => $record->subdomain]),
                            'created_at' => now(),
                        ]);
                        Notification::make()->title('Invoice ditandai lunas (manual)')->success()->send();
                    } else {
                        app(TenantBilling::class)
                            ->ensureTrialSubscription($record->id, $record->plan_code);
                        app(TenantBilling::class)
                            ->markPaid(Subscription::query()->where('tenant_id', $record->id)->firstOrFail(), 'manual');
                        Notification::make()->title('Subscription dibuat + dibayar')->success()->send();
                    }
                }),

            // Ganti / Upgrade Paket Langganan
            Action::make('changePlan')
                ->label('Ganti Paket')
                ->icon('heroicon-o-ticket')
                ->color('info')
                ->visible(fn (Tenant $record) => in_array($record->status, [Tenant::STATUS_ACTIVE, Tenant::STATUS_SUSPENDED], true))
                ->form([
                    Select::make('plan_code')
                        ->label('Pilih Paket Baru')
                        ->options(fn () => Plan::query()->where('is_active', true)->pluck('name', 'code')->toArray())
                        ->default(fn (Tenant $record) => $record->plan_code)
                        ->required()
                        ->helperText('Perubahan paket akan langsung memperbarui batasan kuota sekolah & akses fitur tenant.'),
                ])
                ->action(function (Tenant $record, array $data) {
                    $oldPlanCode = $record->plan_code;
                    $newPlanCode = $data['plan_code'];

                    if ($oldPlanCode === $newPlanCode) {
                        Notification::make()->title('Paket tidak berubah')->info()->send();

                        return;
                    }

                    $newPlan = Plan::query()->where('code', $newPlanCode)->firstOrFail();

                    // Validasi batas kuota sekolah jika paket baru memiliki batasan max_schools
                    if ($newPlan->max_schools !== null) {
                        try {
                            $adminUrl = config('portal.provisioning_admin_url');
                            $p = parse_url($adminUrl);
                            $dbName = $record->db_name;
                            $dsn = sprintf('pgsql:host=%s;port=%d;dbname=%s', $p['host'] ?? '127.0.0.1', $p['port'] ?? 5432, $dbName);
                            $pdo = new \PDO($dsn, $p['user'] ?? 'postgres', $p['pass'] ?? 'postgres', [\PDO::ATTR_ERRMODE => \PDO::ERRMODE_EXCEPTION]);
                            $schoolCount = (int) $pdo->query('SELECT count(*) FROM schools')->fetchColumn();

                            if ($schoolCount > $newPlan->max_schools) {
                                Notification::make()
                                    ->title('Downgrade Ditolak')
                                    ->body("Tenant saat ini memiliki {$schoolCount} sekolah aktif, sedangkan paket {$newPlan->name} hanya mengizinkan maksimal {$newPlan->max_schools} sekolah.")
                                    ->danger()
                                    ->send();

                                return;
                            }
                        } catch (\Throwable $e) {
                            // Abaikan error koneksi DB tenant jika belum exist
                        }
                    }

                    $record->update(['plan_code' => $newPlanCode]);
                    Subscription::query()->where('tenant_id', $record->id)
                        ->update(['plan_code' => $newPlanCode]);

                    AuditLog::query()->create([
                        'id' => (string) Str::uuid(),
                        'actor_platform_user_id' => auth()->id(),
                        'action' => 'tenant.plan_changed',
                        'target_type' => 'tenant',
                        'target_id' => $record->id,
                        'payload' => json_encode(['from' => $oldPlanCode, 'to' => $newPlanCode]),
                        'created_at' => now(),
                    ]);

                    app(FastApi::class)->invalidateTenantCache($record->id);
                    Notification::make()->title("Paket tenant berhasil diubah menjadi {$newPlan->name}")->success()->send();
                }),
        ];
    }

    private static function setStatus(Model $record, string $status, string $action, ?string $notice = null): void
    {
        $record->update(['status' => $status]);
        AuditLog::query()->create([
            'id' => (string) Str::uuid(),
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
        AuditLog::query()->create([
            'id' => (string) Str::uuid(),
            'actor_platform_user_id' => auth()->id(),
            'action' => $action,
            'target_type' => 'tenant',
            'target_id' => $record->id,
            'payload' => json_encode(['tenant' => $record->subdomain]),
            'created_at' => now(),
        ]);
    }
}
