<?php

namespace App\Filament\Resources\SupportTickets\Schemas;

use App\Models\Platform\User;
use App\Models\Tenancy\Tenant\Tenant;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexTextareaField;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexTextInput;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\SelectField;
use Filament\Schemas\Components\Group;
use Filament\Schemas\Components\Section;
use Filament\Schemas\Schema;

class SupportTicketForm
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
                    Section::make('Rincian Kendala & Bantuan')
                        ->description('Laporan kendala operasional atau permintaan bantuan teknis yayasan.')
                        ->columns(2)
                        ->schema([
                            FlexTextInput::make('subject')
                                ->label('Subjek Permasalahan')
                                ->placeholder('Contoh: Sinkronisasi database gagal pada jam presensi')
                                ->required()
                                ->columnSpanFull(),

                            SelectField::make('tenant_id')
                                ->label('Yayasan / Klien')
                                ->options(fn () => Tenant::pluck('name', 'id')->toArray())
                                ->searchable()
                                ->required(),

                            SelectField::make('category')
                                ->label('Kategori Kendala')
                                ->options([
                                    'technical' => 'Kendala Teknis',
                                    'billing' => 'Keuangan & Tagihan',
                                    'account' => 'Akun & Akses',
                                    'feature_request' => 'Permintaan Fitur Baru',
                                ])
                                ->default('technical')
                                ->required(),

                            FlexTextareaField::make('description')
                                ->label('Deskripsi Lengkap Kendala')
                                ->placeholder('Jelaskan detail permasalahan, langkah-langkah yang dilakukan, atau pesan error...')
                                ->rows(5)
                                ->required()
                                ->columnSpanFull(),
                        ]),

                    Section::make('Tindak Lanjut & Penyelesaian')
                        ->description('Catatan penanganan dan solusi penyelesaian masalah.')
                        ->schema([
                            FlexTextareaField::make('resolution_notes')
                                ->label('Catatan Penyelesaian (Resolution Notes)')
                                ->placeholder('Tuliskan solusi atau langkah perbaikan yang telah dilakukan...')
                                ->rows(4)
                                ->columnSpanFull(),
                        ]),
                ])->columnSpan(['lg' => 2]),

                Group::make([
                    Section::make('Status & Penugasan')
                        ->description('Parameter operasional penanganan tiket.')
                        ->schema([
                            FlexTextInput::make('ticket_number')
                                ->label('Nomor Tiket')
                                ->default(fn () => 'TCK-'.date('Ym').'-'.str_pad((string) rand(10, 999), 3, '0', STR_PAD_LEFT))
                                ->disabled()
                                ->dehydrated()
                                ->required(),

                            SelectField::make('status')
                                ->label('Status Tiket')
                                ->options([
                                    'open' => 'Terbuka (Open)',
                                    'in_progress' => 'Sedang Dikerjakan (In Progress)',
                                    'resolved' => 'Terselesaikan (Resolved)',
                                    'closed' => 'Ditutup (Closed)',
                                ])
                                ->default('open')
                                ->required(),

                            SelectField::make('priority')
                                ->label('Tingkat Prioritas')
                                ->options([
                                    'low' => 'Rendah (Low)',
                                    'normal' => 'Normal',
                                    'high' => 'Tinggi (High)',
                                    'urgent' => 'Mendesak (Urgent)',
                                ])
                                ->default('normal')
                                ->required(),

                            SelectField::make('assigned_to')
                                ->label('Petugas Penanggung Jawab')
                                ->options(fn () => User::pluck('full_name', 'id')->toArray())
                                ->searchable()
                                ->placeholder('Pilih staf admin...'),
                        ]),
                ])->columnSpan(['lg' => 1]),
            ]);
    }
}
