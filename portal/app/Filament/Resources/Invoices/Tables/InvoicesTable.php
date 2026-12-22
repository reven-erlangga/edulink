<?php

namespace App\Filament\Resources\Invoices\Tables;

use App\Models\Billing\Invoice\Invoice;
use App\Models\Tenancy\Tenant\Tenant;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexTextInput;
use Filament\Actions\Action;
use Filament\Actions\BulkActionGroup;
use Filament\Actions\DeleteBulkAction;
use Filament\Actions\EditAction;
use Filament\Notifications\Notification;
use Filament\Tables\Columns\TextColumn;
use Filament\Tables\Filters\SelectFilter;
use Filament\Tables\Table;

class InvoicesTable
{
    public static function configure(Table $table): Table
    {
        return $table
            ->columns([
                TextColumn::make('id')
                    ->label('No. Tagihan')
                    ->formatStateUsing(fn ($state) => 'INV-'.strtoupper(substr((string) $state, 0, 8)))
                    ->badge()
                    ->color('gray')
                    ->copyable()
                    ->sortable(),

                TextColumn::make('tenant.name')
                    ->label('Yayasan / Klien')
                    ->searchable()
                    ->sortable()
                    ->weight('bold'),

                TextColumn::make('amount')
                    ->label('Nominal')
                    ->formatStateUsing(fn ($state) => 'Rp '.number_format($state, 0, ',', '.'))
                    ->weight('bold')
                    ->color('primary')
                    ->sortable(),

                TextColumn::make('status')
                    ->label('Status')
                    ->badge()
                    ->formatStateUsing(fn ($state) => match ($state) {
                        'paid' => 'Lunas',
                        'open' => 'Belum Lunas',
                        'void' => 'Dibatalkan',
                        default => ucfirst($state),
                    })
                    ->color(fn (string $state) => match ($state) {
                        'paid' => 'success',
                        'open' => 'warning',
                        'void' => 'danger',
                        default => 'gray',
                    })
                    ->sortable(),

                TextColumn::make('due_at')
                    ->label('Jatuh Tempo')
                    ->dateTime('d/m/Y')
                    ->sortable(),

                TextColumn::make('paid_at')
                    ->label('Tanggal Lunas')
                    ->dateTime('d/m/Y H:i')
                    ->placeholder('—')
                    ->sortable(),

                TextColumn::make('paid_via')
                    ->label('Metode Bayar')
                    ->placeholder('—')
                    ->badge()
                    ->color('gray'),

                TextColumn::make('created_at')
                    ->label('Diterbitkan')
                    ->dateTime('d/m/Y')
                    ->sortable()
                    ->toggleable(isToggledHiddenByDefault: true),
            ])
            ->defaultSort('created_at', 'desc')
            ->filters([
                SelectFilter::make('status')
                    ->label('Status Pembayaran')
                    ->options([
                        'open' => 'Belum Lunas (Open)',
                        'paid' => 'Lunas (Paid)',
                        'void' => 'Dibatalkan (Void)',
                    ]),

                SelectFilter::make('tenant_id')
                    ->label('Yayasan / Klien')
                    ->options(fn () => Tenant::pluck('name', 'id')->toArray()),
            ])
            ->recordActions([
                Action::make('markAsPaid')
                    ->label('Tandai Lunas')
                    ->icon('heroicon-m-check-badge')
                    ->color('success')
                    ->visible(fn (Invoice $record) => $record->status === 'open')
                    ->requiresConfirmation()
                    ->form([
                        FlexTextInput::make('paid_via')
                            ->label('Metode Pembayaran')
                            ->default('Bank Transfer (Manual)')
                            ->required(),
                    ])
                    ->action(function (Invoice $record, array $data) {
                        $record->update([
                            'status' => 'paid',
                            'paid_at' => now(),
                            'paid_via' => $data['paid_via'],
                        ]);
                        Notification::make()->title("Invoice #{$record->id} berhasil ditandai Lunas")->success()->send();
                    }),
                EditAction::make(),
            ])
            ->toolbarActions([
                BulkActionGroup::make([
                    DeleteBulkAction::make(),
                ]),
            ]);
    }
}
