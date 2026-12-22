<?php

namespace App\Filament\Resources\DpaVersions\Tables;

use App\Mail\DpaUpdatedMail;
use App\Models\Platform\AuditLog\AuditLog;
use App\Models\Platform\DpaVersion;
use App\Models\Tenancy\Tenant\Tenant;
use Filament\Actions\Action;
use Filament\Actions\BulkActionGroup;
use Filament\Actions\DeleteBulkAction;
use Filament\Notifications\Notification;
use Filament\Tables\Columns\TextColumn;
use Filament\Tables\Table;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Str;

class DpaVersionsTable
{
    public static function configure(Table $table): Table
    {
        return $table
            ->columns([
                TextColumn::make('version')
                    ->label('Versi')
                    ->badge()
                    ->sortable(),
                TextColumn::make('title')
                    ->label('Judul')
                    ->searchable(),
                TextColumn::make('status')
                    ->label('Status')
                    ->badge()
                    ->color(fn (string $state): string => match ($state) {
                        'active' => 'success',
                        'archived' => 'gray',
                        default => 'warning',
                    }),
                TextColumn::make('effective_at')
                    ->label('Berlaku Sejak')
                    ->dateTime('d/m/Y H:i')
                    ->placeholder('— (draf)')
                    ->sortable(),
                TextColumn::make('created_at')
                    ->label('Dibuat')
                    ->dateTime('d/m/Y H:i')
                    ->sortable(),
            ])
            ->defaultSort('created_at', 'desc')
            ->recordActions([
                Action::make('publish')
                    ->label('Terbitkan')
                    ->icon('heroicon-o-megaphone')
                    ->color('success')
                    ->visible(fn (DpaVersion $record): bool => $record->status === 'draft')
                    ->requiresConfirmation()
                    ->modalHeading('Terbitkan versi DPA ini?')
                    ->modalDescription('Versi aktif sebelumnya diarsipkan. Semua owner yayasan aktif diberi tahu via email dan wajib menerima ulang di Pengaturan Yayasan sebelum DPA ini berlaku bagi sekolah mereka.')
                    ->action(function (DpaVersion $record) {
                        DB::transaction(function () use ($record) {
                            DpaVersion::query()->where('status', 'active')->update(['status' => 'archived']);
                            $record->update([
                                'status' => 'active',
                                'effective_at' => now(),
                            ]);
                        });

                        $recipients = Tenant::query()
                            ->where('status', Tenant::STATUS_ACTIVE)
                            ->whereNotNull('owner_email')
                            ->pluck('owner_email');
                        foreach ($recipients as $email) {
                            try {
                                Mail::to($email)->send(new DpaUpdatedMail(
                                    $record->version,
                                    $record->title,
                                    url('/legal/dpa'),
                                ));
                            } catch (\Throwable) {
                                // Best effort — kegagalan satu email tidak membatalkan penerbitan.
                            }
                        }

                        AuditLog::query()->create([
                            'id' => (string) Str::uuid(),
                            'actor_platform_user_id' => auth()->id(),
                            'action' => 'dpa.version_published',
                            'target_type' => 'dpa_version',
                            'target_id' => $record->id,
                            'payload' => json_encode([
                                'version' => $record->version,
                                'effective_at' => $record->effective_at?->toIso8601String(),
                                'notified' => $recipients->count(),
                            ]),
                            'created_at' => now(),
                        ]);

                        Notification::make()
                            ->title("DPA v{$record->version} diterbitkan — {$recipients->count()} owner diberi tahu")
                            ->success()
                            ->send();
                    }),
            ])
            ->toolbarActions([
                BulkActionGroup::make([
                    DeleteBulkAction::make(),
                ]),
            ]);
    }
}
