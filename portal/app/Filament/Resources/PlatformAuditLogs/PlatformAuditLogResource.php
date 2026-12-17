<?php

namespace App\Filament\Resources\PlatformAuditLogs;

use App\Filament\Resources\PlatformAuditLogs\Pages\ListPlatformAuditLogs;
use App\Filament\Resources\PlatformAuditLogs\Schemas\PlatformAuditLogInfolist;
use App\Filament\Resources\PlatformAuditLogs\Tables\PlatformAuditLogsTable;
use App\Models\Platform\AuditLog\AuditLog;
use BackedEnum;
use Filament\Resources\Resource;
use Filament\Schemas\Schema;
use Filament\Support\Icons\Heroicon;
use Filament\Tables\Table;

use UnitEnum;

/**
 * Audit portal — APPEND-ONLY (plans/08 §8.7 / devobs).
 * Tidak ada create/edit/delete — superadmin hanya membaca.
 */
class PlatformAuditLogResource extends Resource
{
    protected static ?string $model = AuditLog::class;

    protected static string|UnitEnum|null $navigationGroup = 'Keamanan & Tata Kelola';

    protected static ?string $navigationLabel = 'Audit Log Aktivitas';

    protected static ?string $modelLabel = 'Audit Log';

    protected static ?string $pluralModelLabel = 'Audit Log';

    protected static string|BackedEnum|null $navigationIcon = Heroicon::OutlinedClipboardDocumentCheck;

    protected static ?int $navigationSort = 1;

    public static function canCreate(): bool
    {
        return false;
    }

    public static function table(Table $table): Table
    {
        return PlatformAuditLogsTable::configure($table);
    }

    public static function infolist(Schema $schema): Schema
    {
        return PlatformAuditLogInfolist::configure($schema);
    }

    public static function getPages(): array
    {
        return [
            'index' => ListPlatformAuditLogs::route('/'),
        ];
    }
}
