<?php

namespace App\Filament\Pages\Auth;

use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexTextInput;
use Filament\Auth\Pages\EditProfile as BaseEditProfile;
use Filament\Forms\Components\ViewField;
use Filament\Schemas\Components\Group;
use Filament\Schemas\Components\Section;
use Filament\Schemas\Schema;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Facades\Hash;
use Illuminate\Validation\Rules\Password;

class EditProfile extends BaseEditProfile
{
    protected static ?string $title = 'Profil Saya';

    public function form(Schema $schema): Schema
    {
        return $schema
            ->columns([
                'default' => 1,
                'lg' => 3,
            ])
            ->components([
                Group::make([
                    Section::make('Informasi Akun')
                        ->description('Perbarui informasi profil dan kontak Anda.')
                        ->columns(2)
                        ->schema([
                            FlexTextInput::make('full_name')
                                ->label('Nama Lengkap')
                                ->required()
                                ->maxLength(255),

                            FlexTextInput::make('email')
                                ->label('Alamat Email')
                                ->email()
                                ->required()
                                ->maxLength(255)
                                ->unique(ignoreRecord: true),
                        ]),

                    Section::make('Keamanan & Kata Sandi')
                        ->description('Kosongkan kolom kata sandi jika Anda tidak ingin mengubahnya.')
                        ->columns(2)
                        ->schema([
                            FlexTextInput::make('password')
                                ->label('Kata Sandi Baru')
                                ->password()
                                ->rule(Password::default())
                                ->autocomplete('new-password')
                                ->dehydrated(fn (?string $state): bool => filled($state))
                                ->same('passwordConfirmation'),

                            FlexTextInput::make('passwordConfirmation')
                                ->label('Konfirmasi Kata Sandi Baru')
                                ->password()
                                ->autocomplete('new-password')
                                ->required(fn ($get): bool => filled($get('password')))
                                ->dehydrated(false),
                        ]),

                    Section::make('Preferensi Tema & Tampilan')
                        ->description('Pilih tema antarmuka panel dari 35 varian DaisyUI sesuai kenyamanan Anda.')
                        ->schema([
                            ViewField::make('theme_selector')
                                ->view('filament.pages.theme-selector')
                                ->hiddenLabel()
                                ->dehydrated(false),
                        ]),
                ])->columnSpan(['lg' => 2]),

                Group::make([
                    Section::make('Status Akun')
                        ->description('Informasi keamanan login.')
                        ->schema([
                            FlexTextInput::make('role')
                                ->label('Peran Akun')
                                ->disabled()
                                ->dehydrated(false),

                            FlexTextInput::make('last_login_at')
                                ->label('Terakhir Masuk')
                                ->disabled()
                                ->dehydrated(false),
                        ]),
                ])->columnSpan(['lg' => 1]),
            ]);
    }

    protected function handleRecordUpdate(Model $record, array $data): Model
    {
        if (filled($data['password'] ?? null)) {
            $data['password_hash'] = Hash::make($data['password']);
        }
        unset($data['password'], $data['passwordConfirmation']);

        $record->update($data);

        return $record;
    }
}
