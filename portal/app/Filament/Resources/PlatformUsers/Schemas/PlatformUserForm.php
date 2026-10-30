<?php

namespace App\Filament\Resources\PlatformUsers\Schemas;

use Filament\Forms\Components\DateTimePicker;
use Filament\Forms\Components\Select;
use Filament\Forms\Components\TextInput;
use Filament\Forms\Components\Toggle;
use Filament\Schemas\Schema;

class PlatformUserForm
{
    public static function configure(Schema $schema): Schema
    {
        return $schema
            ->components([
                TextInput::make('email')
                    ->label('Email')
                    ->email()
                    ->required(),
                TextInput::make('password_hash')
                    ->label('Password')
                    ->password()
                    ->required()
                    ->hashed(),   // Hash::make — login tetap jalan (Hash::check)
                TextInput::make('full_name')
                    ->label('Nama lengkap')
                    ->required(),
                Select::make('role')
                    ->options([
                        'superadmin' => 'superadmin',
                        'support' => 'support',
                    ])
                    ->required(),
                Toggle::make('is_active'),
                DateTimePicker::make('last_login_at')
                    ->disabled(),
            ]);
    }
}
