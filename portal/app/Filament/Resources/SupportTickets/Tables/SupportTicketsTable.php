<?php

namespace App\Filament\Resources\SupportTickets\Tables;

use App\Models\Platform\User;
use App\Models\Support\Ticket\Ticket;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\SelectField;
use Filament\Actions\Action;
use Filament\Actions\BulkActionGroup;
use Filament\Actions\DeleteBulkAction;
use Filament\Actions\ViewAction;
use Filament\Notifications\Notification;
use Filament\Tables\Columns\TextColumn;
use Filament\Tables\Filters\SelectFilter;
use Filament\Tables\Table;

class SupportTicketsTable
{
    public static function configure(Table $table): Table
    {
        return $table
            ->columns([
                TextColumn::make('ticket_number')
                    ->label('No. Tiket')
                    ->badge()
                    ->color('gray')
                    ->searchable()
                    ->sortable(),

                TextColumn::make('tenant.name')
                    ->label('Yayasan / Klien')
                    ->searchable()
                    ->sortable()
                    ->weight('bold')
                    ->placeholder('Umum / Non-Tenant'),

                TextColumn::make('subject')
                    ->label('Subjek Kendala')
                    ->searchable()
                    ->limit(40)
                    ->tooltip(fn ($record) => $record->subject),

                TextColumn::make('category')
                    ->label('Kategori')
                    ->badge()
                    ->formatStateUsing(fn ($state) => match ($state) {
                        'technical' => 'Teknis',
                        'billing' => 'Keuangan',
                        'account' => 'Akun',
                        'feature_request' => 'Fitur Baru',
                        default => ucfirst($state),
                    })
                    ->color('info')
                    ->sortable(),

                TextColumn::make('priority')
                    ->label('Prioritas')
                    ->badge()
                    ->formatStateUsing(fn ($state) => match ($state) {
                        'low' => 'Rendah',
                        'normal' => 'Normal',
                        'high' => 'Tinggi',
                        'urgent' => 'Mendesak',
                        default => ucfirst($state),
                    })
                    ->color(fn (string $state) => match ($state) {
                        'low' => 'gray',
                        'normal' => 'info',
                        'high' => 'warning',
                        'urgent' => 'danger',
                        default => 'gray',
                    })
                    ->sortable(),

                TextColumn::make('status')
                    ->label('Status')
                    ->badge()
                    ->formatStateUsing(fn ($state) => match ($state) {
                        'open' => 'Terbuka',
                        'in_progress' => 'Dikerjakan',
                        'resolved' => 'Selesai',
                        'closed' => 'Ditutup',
                        default => ucfirst($state),
                    })
                    ->color(fn (string $state) => match ($state) {
                        'open' => 'danger',
                        'in_progress' => 'warning',
                        'resolved' => 'success',
                        'closed' => 'gray',
                        default => 'gray',
                    })
                    ->sortable(),

                TextColumn::make('last_message_at')
                    ->label('Respon Terakhir')
                    ->dateTime('d/m/Y H:i')
                    ->placeholder('Belum ada')
                    ->sortable()
                    ->toggleable(),

                TextColumn::make('assignee.full_name')
                    ->label('Ditugaskan Ke')
                    ->placeholder('Belum ditugaskan')
                    ->toggleable(),

                TextColumn::make('created_at')
                    ->label('Waktu Masuk')
                    ->dateTime('d/m/Y H:i')
                    ->sortable(),
            ])
            ->defaultSort('created_at', 'desc')
            ->filters([
                SelectFilter::make('status')
                    ->label('Status Tiket')
                    ->options([
                        'open' => 'Terbuka (Open)',
                        'in_progress' => 'Sedang Dikerjakan',
                        'resolved' => 'Terselesaikan',
                        'closed' => 'Ditutup',
                    ]),

                SelectFilter::make('priority')
                    ->label('Tingkat Prioritas')
                    ->options([
                        'low' => 'Rendah',
                        'normal' => 'Normal',
                        'high' => 'Tinggi',
                        'urgent' => 'Mendesak (Urgent)',
                    ]),

                SelectFilter::make('category')
                    ->label('Kategori Kendala')
                    ->options([
                        'technical' => 'Teknis',
                        'billing' => 'Keuangan & Tagihan',
                        'account' => 'Akun & Akses',
                        'feature_request' => 'Permintaan Fitur',
                    ]),
            ])
            ->recordActions([
                ViewAction::make()
                    ->label('Chat')
                    ->icon('heroicon-o-chat-bubble-left-right')
                    ->color('primary'),

                Action::make('assign')
                    ->label('Tugaskan')
                    ->icon('heroicon-m-user-plus')
                    ->color('gray')
                    ->form([
                        SelectField::make('assigned_to')
                            ->label('Pilih Petugas Staf')
                            ->options(fn () => User::pluck('full_name', 'id')->toArray())
                            ->searchable()
                            ->required(),
                    ])
                    ->action(function (Ticket $record, array $data) {
                        $record->update(['assigned_to' => $data['assigned_to']]);
                        Notification::make()->title('Staf berhasil ditugaskan')->success()->send();
                    }),

                Action::make('resolve')
                    ->label('Selesaikan')
                    ->icon('heroicon-m-check-circle')
                    ->color('success')
                    ->visible(fn (Ticket $record) => in_array($record->status, ['open', 'in_progress'], true))
                    ->requiresConfirmation()
                    ->action(function (Ticket $record) {
                        $record->update([
                            'status' => 'resolved',
                            'resolved_at' => now(),
                            'closed_at' => now(),
                        ]);
                        Notification::make()->title("Tiket {$record->ticket_number} ditandai selesai")->success()->send();
                    }),
            ])
            ->toolbarActions([
                BulkActionGroup::make([
                    DeleteBulkAction::make(),
                ]),
            ]);
    }
}
