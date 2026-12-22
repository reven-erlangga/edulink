<?php

namespace App\Filament\Resources\DpaVersions\Schemas;

use Filament\Forms\Components\Textarea;
use Filament\Forms\Components\TextInput;
use Filament\Schemas\Schema;

class DpaVersionForm
{
    public static function configure(Schema $schema): Schema
    {
        return $schema
            ->components([
                TextInput::make('version')
                    ->label('Versi DPA')
                    ->placeholder('1.1')
                    ->required()
                    ->unique(ignoreRecord: true),
                TextInput::make('title')
                    ->label('Judul')
                    ->required(),
                Textarea::make('body')
                    ->label('Isi perjanjian')
                    ->required()
                    ->rows(14)
                    ->columnSpanFull(),
            ]);
    }
}
