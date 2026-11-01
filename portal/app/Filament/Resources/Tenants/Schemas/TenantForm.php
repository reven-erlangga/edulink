<?php

namespace App\Filament\Resources\Tenants\Schemas;

use App\Models\Plan;
use App\Models\Tenant;
use Filament\Forms\Components\Select;
use Filament\Forms\Components\Textarea;
use Filament\Forms\Components\TextInput;
use Filament\Forms\Components\Toggle;
use Filament\Schemas\Schema;
use Illuminate\Support\Str;

class TenantForm
{
    public static function configure(Schema $schema, bool $isCreate = true): Schema
    {
        return $schema
            ->components([
                TextInput::make('name')
                    ->label('Nama yayasan')
                    ->required()
                    ->live()
                    ->afterStateUpdated(fn (string $operation, $state, callable $set) => $operation === 'create' ? $set('subdomain', Str::slug($state)) : null),
                TextInput::make('subdomain')
                    ->label('Subdomain (slug)')
                    ->required()
                    ->unique(ignoreRecord: true)
                    ->rules(['regex:/^[a-z][a-z0-9-]{2,40}$/'])
                    ->hint(function ($state) {
                        $reserved = ['api', 'www', 'app', 'admin', 'portal', 'mail', 'docs', 'platform', 'edulink', 'demo'];
                        return in_array((string) $state, $reserved, true)
                            ? '⚠️ RESERVED WORD'
                            : "db: edulink_org_{$state}";
                    })
                    ->disabledOn('edit'),
                Select::make('plan_code')
                    ->label('Paket')
                    ->options(fn () => Plan::query()->pluck('name', 'code')->toArray())
                    ->default('basic')
                    ->required(),
                TextInput::make('owner_email')
                    ->label('Email owner')
                    ->email()
                    ->required(),
                TextInput::make('owner_password')
                    ->label('Password owner awal')
                    ->password()
                    ->minLength(8)
                    ->required($isCreate)
                    ->dehydrated($isCreate),
                Toggle::make('trial')
                    ->label('Trial 14 hari')
                    ->inline(false)
                    ->default(true)
                    ->dehydrated(false),
            ]);
    }
}
