<?php

namespace App\Filament\Resources\DpaVersions;

use App\Filament\Resources\DpaVersions\Pages\CreateDpaVersion;
use App\Filament\Resources\DpaVersions\Pages\EditDpaVersion;
use App\Filament\Resources\DpaVersions\Pages\ListDpaVersions;
use App\Filament\Resources\DpaVersions\Schemas\DpaVersionForm;
use App\Filament\Resources\DpaVersions\Tables\DpaVersionsTable;
use App\Models\Platform\DpaVersion;
use BackedEnum;
use Filament\Resources\Resource;
use Filament\Schemas\Schema;
use Filament\Support\Icons\Heroicon;
use Filament\Tables\Table;

class DpaVersionResource extends Resource
{
    protected static ?string $model = DpaVersion::class;

    protected static string|BackedEnum|null $navigationIcon = Heroicon::OutlinedShieldCheck;

    protected static string|\UnitEnum|null $navigationGroup = 'Keamanan & Tata Kelola';

    protected static ?string $navigationLabel = 'Kelola DPA';

    protected static ?string $modelLabel = 'Versi DPA';

    protected static ?string $pluralModelLabel = 'Versi DPA';

    protected static ?int $navigationSort = 80;

    public static function form(Schema $schema): Schema
    {
        return DpaVersionForm::configure($schema);
    }

    public static function table(Table $table): Table
    {
        return DpaVersionsTable::configure($table);
    }

    public static function getRelations(): array
    {
        return [
            //
        ];
    }

    public static function getPages(): array
    {
        return [
            'index' => ListDpaVersions::route('/'),
            'create' => CreateDpaVersion::route('/create'),
            'edit' => EditDpaVersion::route('/{record}/edit'),
        ];
    }
}
