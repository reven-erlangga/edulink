<?php

namespace App\Filament\Resources\Tenants\Pages;

use App\Filament\Resources\Tenants\Actions\TenantActions;
use App\Filament\Resources\Tenants\TenantResource;
use App\Models\Billing\Plan\Plan;
use App\Models\Billing\Subscription\Subscription;
use App\Models\Tenancy\Tenant\Tenant;
use App\Services\TenantSummary;
use Filament\Infolists\Components\TextEntry;
use Filament\Resources\Pages\ViewRecord;
use Filament\Schemas\Components\Group;
use Filament\Schemas\Components\Section;
use Filament\Schemas\Schema;

class ViewTenant extends ViewRecord
{
    protected static string $resource = TenantResource::class;

    public function getHeaderActions(): array
    {
        return TenantActions::forTable();
    }

    public function infolist(Schema $schema): Schema
    {
        return $schema
            ->columns([
                'default' => 1,
                'lg' => 3,
            ])
            ->components([
                Group::make([
                    Section::make('Identitas Yayasan & Akses Klien')
                        ->description('Informasi organisasi dan alamat akses sistem tenant.')
                        ->columns(2)
                        ->schema([
                            TextEntry::make('name')
                                ->label('Nama Yayasan / Klien')
                                ->weight('bold'),

                            TextEntry::make('subdomain')
                                ->label('Subdomain & URL')
                                ->icon('heroicon-m-globe-alt')
                                ->formatStateUsing(fn ($state) => "https://{$state}.edulink.id"),

                            TextEntry::make('owner_email')
                                ->label('Email Penanggung Jawab (Owner)')
                                ->copyable(),

                            TextEntry::make('db_name')
                                ->label('Database Terisolasi')
                                ->badge()
                                ->color('gray'),
                        ]),

                    Section::make('Ringkasan Sekolah')
                        ->description('Jumlah pengguna & aktivitas terakhir (tanpa isi pelajaran).')
                        ->columns(2)
                        ->schema([
                            TextEntry::make('summary_teachers')
                                ->label('Jumlah Guru')
                                ->state(fn ($record) => app(TenantSummary::class)->for($record)['teachers'] ?? '—'),
                            TextEntry::make('summary_students')
                                ->label('Jumlah Siswa')
                                ->state(fn ($record) => app(TenantSummary::class)->for($record)['students'] ?? '—'),
                            TextEntry::make('summary_guardians')
                                ->label('Jumlah Wali')
                                ->state(fn ($record) => app(TenantSummary::class)->for($record)['guardians'] ?? '—'),
                            TextEntry::make('summary_admins')
                                ->label('Jumlah Admin')
                                ->state(fn ($record) => app(TenantSummary::class)->for($record)['admins'] ?? '—'),
                            TextEntry::make('summary_created')
                                ->label('Tanggal Dibuat')
                                ->state(fn ($record) => $record->created_at?->format('d/m/Y H:i') ?? '—'),
                            TextEntry::make('summary_last_activity')
                                ->label('Aktivitas Terakhir')
                                ->state(fn ($record) => app(TenantSummary::class)->for($record)['last_activity'] ?? '—'),
                        ]),

                    Section::make('Jurnal Tahapan Provisioning Database')
                        ->description('Status riwayat eksekusi 7-langkah otomatisasi provisioning isolasi database.')
                        ->collapsible()
                        ->schema([
                            TextEntry::make('steps_status')
                                ->label('Log Langkah Eksekusi')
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
                        ]),
                ])->columnSpan(['lg' => 2]),

                Group::make([
                    Section::make('Paket Langganan & Status')
                        ->description('Status operasional dan limit kuota.')
                        ->schema([
                            TextEntry::make('status')
                                ->label('Status Operasional')
                                ->badge()
                                ->formatStateUsing(fn ($state) => match ($state) {
                                    'active' => 'Aktif',
                                    'provisioning' => 'Sedang Diproses...',
                                    'suspended' => 'Ditangguhkan (Suspended)',
                                    'failed' => 'Gagal',
                                    default => ucfirst($state),
                                })
                                ->color(fn (string $state) => match ($state) {
                                    'active' => 'success',
                                    'provisioning' => 'info',
                                    'suspended' => 'warning',
                                    'failed' => 'danger',
                                    default => 'gray',
                                }),

                            TextEntry::make('plan_code')
                                ->label('Paket Langganan')
                                ->badge()
                                ->formatStateUsing(fn ($state) => strtoupper($state))
                                ->color(fn (string $state) => match (strtolower($state)) {
                                    'basic' => 'gray',
                                    'standard' => 'info',
                                    'pro' => 'primary',
                                    'enterprise' => 'warning',
                                    default => 'gray',
                                }),

                            TextEntry::make('provisioned_at')
                                ->label('Aktif Sejak')
                                ->dateTime('d/m/Y H:i')
                                ->placeholder('—'),

                            TextEntry::make('max_schools')
                                ->label('Batas Unit Sekolah')
                                ->formatStateUsing(function ($record) {
                                    /** @var Tenant $record */
                                    $plan = Plan::query()->where('code', $record->plan_code)->first();

                                    return $plan?->max_schools ? $plan->max_schools.' Unit Sekolah' : 'Unlimited (Tanpa Batas)';
                                }),

                            TextEntry::make('max_students')
                                ->label('Batas Siswa (Total)')
                                ->formatStateUsing(function ($record) {
                                    /** @var Tenant $record */
                                    $plan = Plan::query()->where('code', $record->plan_code)->first();

                                    return $plan?->max_students ? number_format($plan->max_students, 0, ',', '.').' Siswa' : 'Unlimited';
                                }),

                            TextEntry::make('trial_info')
                                ->label('Periode Langganan')
                                ->formatStateUsing(function ($record) {
                                    /** @var Tenant $record */
                                    $sub = Subscription::query()->where('tenant_id', $record->id)->orderByDesc('created_at')->first();
                                    if (! $sub) {
                                        return 'Belum tercatat';
                                    }
                                    $status = ucfirst($sub->status);
                                    $end = $sub->current_period_end ? $sub->current_period_end->format('d/m/Y') : '-';

                                    return "{$status} (hingga {$end})";
                                }),
                        ]),
                ])->columnSpan(['lg' => 1]),
            ]);
    }
}
