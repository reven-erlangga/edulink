<?php

namespace App\Filament\Resources\PlatformUsers\Schemas;

use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexTextInput;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\SwitchField;
use Filament\Forms\Components\Select;
use Filament\Schemas\Components\Group;
use Filament\Schemas\Components\Section;
use Filament\Schemas\Schema;
use Illuminate\Support\Facades\Hash;

class PlatformUserForm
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
                    Section::make('Profil Staf Administrator')
                        ->description('Data identitas dan kredensial login administrator platform.')
                        ->columns(2)
                        ->schema([
                            FlexTextInput::make('full_name')
                                ->label('Nama Lengkap')
                                ->placeholder('Contoh: Ahmad Fauzi')
                                ->required(),

                            FlexTextInput::make('email')
                                ->label('Alamat Email')
                                ->email()
                                ->placeholder('admin@edulink.id')
                                ->required(),

                            FlexTextInput::make('password_hash')
                                ->label('Kata Sandi')
                                ->password()
                                ->placeholder('Masukkan kata sandi baru...')
                                ->dehydrateStateUsing(fn (string $state): string => Hash::make($state))
                                ->dehydrated(fn (?string $state): bool => filled($state))
                                ->required(fn (string $operation): bool => $operation === 'create')
                                ->helperText('Kosongkan saat mengedit jika tidak ingin mengubah kata sandi.')
                                ->columnSpanFull(),
                        ]),
                ])->columnSpan(['lg' => 2]),

                Group::make([
                    Section::make('Hak Akses & Status')
                        ->description('Pengaturan peran sistem dan keaktifan akun staf.')
                        ->schema([
                            Select::make('role')
                                ->label('Peran Akses (Role)')
                                ->options([
                                    'superadmin' => 'Superadmin (Akses Penuh)',
                                    'admin' => 'Admin Operasional',
                                    'support' => 'Tim Support & Helpdesk',
                                ])
                                ->default('admin')
                                ->required(),

                            SwitchField::make('is_active')
                                ->label('Status Akun Aktif')
                                ->default(true)
                                ->helperText('Hanya akun aktif yang diizinkan masuk ke panel platform.'),
                        ]),
                ])->columnSpan(['lg' => 1]),
            ]);
    }
}
