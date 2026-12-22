<?php

namespace App\Filament\Resources\DpaVersions\Schemas;

use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexTextareaField;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexTextInput;
use Filament\Schemas\Schema;

class DpaVersionForm
{
    public static function configure(Schema $schema): Schema
    {
        return $schema
            ->components([
                FlexTextInput::make('version')
                    ->label('Versi DPA')
                    ->placeholder('1.1')
                    ->required()
                    ->unique(ignoreRecord: true),
                FlexTextInput::make('title')
                    ->label('Judul')
                    ->required(),
                FlexTextareaField::make('body')
                    ->label('Isi perjanjian')
                    ->required()
                    ->rows(14)
                    ->columnSpanFull(),
            ]);
    }
}
