<?php

namespace App\Filament\Resources\Plans\Schemas;

use App\Models\Billing\Plan\Plan;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\ChoiceCheckboxCards;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexTextareaField;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexTextInput;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\NumberStepper;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\SwitchField;
use Filament\Schemas\Components\Group;
use Filament\Schemas\Components\Section;
use Filament\Schemas\Schema;

class PlanForm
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
                    Section::make('Informasi Dasar Paket')
                        ->description('Nama resmi paket dan identifikasi kode sistem.')
                        ->columns(2)
                        ->schema([
                            FlexTextInput::make('name')
                                ->label('Nama Paket')
                                ->placeholder('Contoh: Paket Pro Yayasan')
                                ->required(),

                            FlexTextInput::make('code')
                                ->label('Kode / Slug')
                                ->placeholder('Contoh: pro')
                                ->required()
                                ->alphaDash()
                                ->unique(Plan::class, 'code', ignoreRecord: true),

                            FlexTextareaField::make('description')
                                ->label('Deskripsi Paket')
                                ->placeholder('Jelaskan peruntukan paket ini (misal: Cocok untuk yayasan dengan multi unit sekolah)...')
                                ->rows(3)
                                ->columnSpanFull(),
                        ]),

                    Section::make('Tarif & Biaya Langganan')
                        ->description('Biaya resmi paket. Kosongkan jika paket ini memerlukan negosiasi khusus (Hubungi Sales).')
                        ->columns(2)
                        ->schema([
                            FlexTextInput::make('price_monthly')
                                ->label('Harga Bulanan')
                                ->prefix('Rp')
                                ->numeric()
                                ->placeholder('Kosongkan = Hubungi Admin')
                                ->helperText('Tarif per bulan.'),

                            FlexTextInput::make('price_yearly')
                                ->label('Harga Tahunan')
                                ->prefix('Rp')
                                ->numeric()
                                ->placeholder('Kosongkan = Hubungi Admin')
                                ->helperText('Tarif tahunan (diskon langganan tahunan).'),
                        ]),

                    Section::make('Kapasitas & Batasan Kuota')
                        ->description('Atur limit kuota unit sekolah dan kapasitas total siswa yayasan.')
                        ->columns(2)
                        ->schema([
                            NumberStepper::make('max_schools')
                                ->label('Maksimal Unit Sekolah')
                                ->nullable()
                                ->nullLabel('Unlimited (Enterprise)')
                                ->minValue(1)
                                ->step(1)
                                ->helperText('Jumlah sekolah per yayasan.'),

                            FlexTextInput::make('max_students')
                                ->label('Maksimal Siswa (Total Pooled)')
                                ->numeric()
                                ->placeholder('Unlimited (Enterprise)')
                                ->helperText('Total gabungan seluruh siswa yayasan.'),

                            NumberStepper::make('max_storage_gb')
                                ->label('Penyimpanan Berkas')
                                ->nullable()
                                ->nullLabel('Unlimited')
                                ->suffix('GB')
                                ->step(5),

                            NumberStepper::make('max_admin_users')
                                ->label('Maksimal Staf Admin')
                                ->nullable()
                                ->nullLabel('Unlimited')
                                ->step(1),

                            NumberStepper::make('max_teacher_users')
                                ->label('Maksimal Akun Guru')
                                ->nullable()
                                ->nullLabel('Unlimited')
                                ->step(5)
                                ->columnSpanFull(),
                        ]),

                    Section::make('Modul & Fitur yang Disertakan')
                        ->description('Pilih modul-modul sistem yang aktif untuk sekolah yang berlangganan paket ini.')
                        ->schema([
                            ChoiceCheckboxCards::make('features')
                                ->label('Daftar Modul Sistem')
                                ->options(Plan::MODULE_DETAILS)
                                ->gridColumns([
                                    'default' => 1,
                                    'sm' => 2,
                                ])
                                ->afterStateHydrated(function ($component, $state) {
                                    if (is_array($state)) {
                                        $active = array_keys(array_filter($state, fn ($val) => (bool) $val));
                                        $component->state($active);
                                    }
                                })
                                ->dehydrateStateUsing(function ($state) {
                                    $selected = is_array($state) ? $state : [];
                                    $result = [];
                                    foreach (array_keys(Plan::AVAILABLE_MODULES) as $moduleKey) {
                                        $result[$moduleKey] = in_array($moduleKey, $selected, true);
                                    }
                                    return $result;
                                })
                                ->columnSpanFull(),
                        ]),
                ])->columnSpan(['lg' => 2]),

                Group::make([
                    Section::make('Status & Visibilitas')
                        ->description('Pengaturan status keaktifan paket.')
                        ->schema([
                            SwitchField::make('is_active')
                                ->label('Paket Aktif')
                                ->default(true)
                                ->helperText('Hanya paket aktif yang dapat didaftarkan.'),

                            SwitchField::make('is_public')
                                ->label('Tampilkan di Brosur Publik')
                                ->default(true)
                                ->helperText('Tampilkan di lembar brosur penawaran.'),

                            NumberStepper::make('sort_order')
                                ->label('Urutan Tampilan Katalog')
                                ->minValue(0)
                                ->step(1)
                                ->default(0)
                                ->helperText('Angka lebih kecil tampil lebih awal.'),
                        ]),

                    Section::make('Kebijakan Uji Coba & Retensi')
                        ->description('Durasi masa trial dan proteksi retensi data.')
                        ->schema([
                            NumberStepper::make('trial_days')
                                ->label('Durasi Trial')
                                ->minValue(1)
                                ->step(1)
                                ->default(14)
                                ->suffix('Hari')
                                ->required(),

                            NumberStepper::make('trial_max_students')
                                ->label('Batas Siswa Saat Trial')
                                ->minValue(10)
                                ->step(10)
                                ->default(100)
                                ->suffix('Siswa')
                                ->required(),

                            NumberStepper::make('retention_days_after_terminate')
                                ->label('Masa Retensi Data')
                                ->minValue(30)
                                ->step(30)
                                ->default(90)
                                ->suffix('Hari')
                                ->required(),
                        ]),
                ])->columnSpan(['lg' => 1]),
            ]);
    }
}
