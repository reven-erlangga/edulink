<?php

namespace App\Filament\Resources\Invoices\Schemas;

use App\Models\Tenancy\Tenant\Tenant;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexDatePicker;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexTextareaField;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexTextInput;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\SelectField;
use Filament\Schemas\Components\Group;
use Filament\Schemas\Components\Section;
use Filament\Schemas\Schema;

class InvoiceForm
{
    public static function configure(Schema $schema): Schema
    {
        return $schema
            ->columns([
                'default' => 1,
                'lg' => 3,
            ])
            ->components([
                Group::make([
                    Section::make('Rincian Tagihan & Periode')
                        ->description('Informasi klien yayasan, nominal langganan, dan jangka waktu penagihan.')
                        ->columns(2)
                        ->schema([
                            SelectField::make('tenant_id')
                                ->label('Yayasan / Klien')
                                ->options(fn () => Tenant::pluck('name', 'id')->toArray())
                                ->searchable()
                                ->required(),

                            FlexTextInput::make('amount')
                                ->label('Nominal Tagihan')
                                ->prefix('Rp')
                                ->numeric()
                                ->required()
                                ->helperText('Nominal sebelum PPN / diskon.'),

                            FlexDatePicker::make('due_at')
                                ->label('Jatuh Tempo')
                                ->default(fn () => now()->addDays(7))
                                ->required()
                                ->columnSpanFull(),

                            FlexDatePicker::make('period_start')
                                ->label('Awal Periode')
                                ->default(fn () => now()->startOfMonth()),

                            FlexDatePicker::make('period_end')
                                ->label('Akhir Periode')
                                ->default(fn () => now()->endOfMonth()),
                        ]),

                    Section::make('Catatan & Pembatalan')
                        ->description('Informasi tambahan atau alasan pembatalan jika tagihan dibatalkan (void).')
                        ->schema([
                            FlexTextareaField::make('void_reason')
                                ->label('Alasan Pembatalan (Jika Void)')
                                ->placeholder('Tuliskan alasan jika tagihan dibatalkan...')
                                ->rows(3)
                                ->columnSpanFull(),
                        ]),
                ])->columnSpan(['lg' => 2]),

                Group::make([
                    Section::make('Status & Realisasi Pembayaran')
                        ->description('Pelacakan realisasi pelunasan tagihan.')
                        ->schema([
                            SelectField::make('status')
                                ->label('Status Tagihan')
                                ->options([
                                    'open' => 'Belum Lunas (Open)',
                                    'paid' => 'Lunas (Paid)',
                                    'void' => 'Dibatalkan (Void)',
                                ])
                                ->default('open')
                                ->required(),

                            FlexDatePicker::make('paid_at')
                                ->label('Tanggal Lunas')
                                ->placeholder('Pilih tanggal lunas...'),

                            FlexTextInput::make('paid_via')
                                ->label('Metode Pembayaran')
                                ->placeholder('Contoh: Bank BCA, Midtrans QRIS'),
                        ]),
                ])->columnSpan(['lg' => 1]),
            ]);
    }
}
