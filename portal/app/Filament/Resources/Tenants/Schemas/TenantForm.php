<?php

namespace App\Filament\Resources\Tenants\Schemas;

use App\Models\Billing\Plan\Plan;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexTextInput;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\SelectField;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\SwitchField;
use Filament\Schemas\Components\Group;
use Filament\Schemas\Components\Section;
use Filament\Schemas\Schema;
use Illuminate\Support\Str;

class TenantForm
{
    public static function configure(Schema $schema, bool $isCreate = true): Schema
    {
        return $schema
            ->columns([
                'default' => 1,
                'lg' => 3,
            ])
            ->components([
                Group::make([
                    Section::make('Identitas Yayasan & Subdomain')
                        ->description('Nama organisasi resmi dan alamat subdomain sistem mandiri.')
                        ->columns(2)
                        ->schema([
                            FlexTextInput::make('name')
                                ->label('Nama Yayasan / Klien')
                                ->placeholder('Contoh: Yayasan Al-Azhar Indonesia')
                                ->required()
                                ->live(onBlur: true)
                                ->afterStateUpdated(fn (string $operation, $state, callable $set) => $operation === 'create' ? $set('subdomain', Str::slug($state)) : null)
                                ->columnSpanFull(),

                            FlexTextInput::make('subdomain')
                                ->label('Subdomain Sistem (Slug)')
                                ->placeholder('alazhar')
                                ->prefix('https://')
                                ->suffix('.edulink.id')
                                ->required()
                                ->unique(ignoreRecord: true)
                                ->rules(['regex:/^[a-z][a-z0-9-]{2,40}$/'])
                                ->helperText(function ($state) {
                                    $reserved = ['api', 'www', 'app', 'admin', 'portal', 'mail', 'docs', 'platform', 'edulink', 'demo'];

                                    return in_array((string) $state, $reserved, true)
                                        ? '⚠️ Subdomain ini adalah reserved word dan tidak boleh digunakan.'
                                        : ($state ? "Database terisolasi: edulink_org_{$state}" : null);
                                })
                                ->disabledOn('edit')
                                ->columnSpanFull(),
                        ]),

                    Section::make('Akun Administrator Pertama (Owner)')
                        ->description('Kredensial login akun pengelola yayasan pertama untuk onboarding.')
                        ->columns(2)
                        ->schema([
                            FlexTextInput::make('owner_email')
                                ->label('Alamat Email Owner')
                                ->placeholder('owner@yayasan.sch.id')
                                ->email()
                                ->required(),

                            FlexTextInput::make('owner_phone')
                                ->label('Nomor Ponsel Owner (opsional)')
                                ->tel()
                                ->placeholder('0812...'),

                            FlexTextInput::make('owner_password')
                                ->label('Kata Sandi Awal')
                                ->password()
                                ->minLength(8)
                                ->placeholder('Minimal 8 karakter...')
                                ->required($isCreate)
                                ->dehydrated($isCreate)
                                ->helperText('Kredensial sementara untuk aktivasi awal yayasan.'),
                        ]),
                ])->columnSpan(['lg' => 2]),

                Group::make([
                    Section::make('Paket & Opsi Langganan')
                        ->description('Konfigurasi paket kuota dan akses.')
                        ->schema([
                            SelectField::make('plan_code')
                                ->label('Pilihan Paket')
                                ->options(fn () => Plan::query()->where('is_active', true)->pluck('name', 'code')->toArray())
                                ->default('basic')
                                ->required(),

                            SwitchField::make('trial')
                                ->label('Uji Coba Gratis 14 Hari')
                                ->default(true)
                                ->dehydrated(false)
                                ->helperText('Tenant mendapatkan akses penuh selama 14 hari sebelum masa tagihan.'),
                        ]),
                ])->columnSpan(['lg' => 1]),
            ]);
    }
}
