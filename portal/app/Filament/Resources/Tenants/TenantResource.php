<?php

namespace App\Filament\Resources\Tenants;

use App\Filament\Resources\Tenants\Pages\CreateTenant;
use App\Filament\Resources\Tenants\Pages\ListTenants;
use App\Filament\Resources\Tenants\Pages\ViewTenant;
use App\Filament\Resources\Tenants\Tables\TenantsTable;
use App\Filament\Resources\Tenants\Schemas\TenantForm;
use App\Models\Tenancy\Tenant\Tenant;
use BackedEnum;
use Filament\Resources\Resource;
use Filament\Schemas\Schema;
use Filament\Support\Icons\Heroicon;
use Filament\Tables\Table;

use UnitEnum;

class TenantResource extends Resource
{
    protected static ?string $model = Tenant::class;

    protected static string|UnitEnum|null $navigationGroup = 'Klien & Tenancy';

    protected static ?string $navigationLabel = 'Yayasan & Klien';

    protected static ?string $modelLabel = 'Yayasan & Klien';

    protected static ?string $pluralModelLabel = 'Yayasan & Klien';

    protected static string|BackedEnum|null $navigationIcon = Heroicon::OutlinedBuildingOffice2;

    protected static ?int $navigationSort = 1;

    protected static ?string $slug = 'tenants';

    public static function getNavigationBadge(): ?string
    {
        $count = Tenant::query()->where('status', 'active')->count();
        return $count > 0 ? (string) $count : null;
    }

    public static function getNavigationBadgeColor(): ?string
    {
        return 'success';
    }

    public static function form(Schema $schema): Schema
    {
        return TenantForm::configure($schema, isCreate: true);
    }

    public static function table(Table $table): Table
    {
        return TenantsTable::configure($table);
    }

    public static function getPages(): array
    {
        return [
            'index' => ListTenants::route('/'),
            'create' => CreateTenant::route('/create'),
            'view' => ViewTenant::route('/{record}'),
        ];
    }

    /** Wizard A — hanya superadmin (plans/22 §22.4). */
    public static function canCreate(): bool
    {
        $r = auth()->user()?->role;
        return 'superadmin' === $r;
    }

    /** edit dihapus — perubahan harus via actions (suspend/activate/retry). */
    public static function canEdit($record): bool
    {
        return false;
    }

    /** delete jangan — pakai terminate (10 §10.6). */
    public static function canDelete($record): bool
    {
        return false;
    }
}
