<?php

namespace App\Filament\Pages;

use App\Models\Platform\AuditLog\AuditLog;
use App\Models\Platform\PortalSetting;
use Bjanczak\FilamentFlexFields\Filament\Forms\Components\FlexTextInput;
use Filament\Actions\Action;
use Filament\Forms\Concerns\InteractsWithForms;
use Filament\Forms\Contracts\HasForms;
use Filament\Notifications\Notification;
use Filament\Pages\Page;
use Filament\Schemas\Components\Section;
use Filament\Schemas\Schema;
use Illuminate\Contracts\Support\Htmlable;
use Illuminate\Support\Str;

class PortalSettings extends Page implements HasForms
{
    use InteractsWithForms;

    protected string $view = 'filament.pages.portal-settings';

    protected static string|\UnitEnum|null $navigationGroup = 'Keamanan & Tata Kelola';

    protected static ?string $navigationLabel = 'Pengaturan Portal';

    protected static ?int $navigationSort = 90;

    public function getTitle(): string|Htmlable
    {
        return 'Pengaturan Portal';
    }

    public function form(Schema $schema): Schema
    {
        return $schema
            ->components([
                Section::make('Undangan Sekolah')
                    ->description('Masa berlaku tautan undangan admin sekolah.')
                    ->schema([
                        FlexTextInput::make('invitation_expiry_days')
                            ->label('Masa berlaku undangan (hari)')
                            ->numeric()
                            ->minValue(1)
                            ->maxValue(30)
                            ->required()
                            ->helperText('Default dari seeder: 1 hari. Undangan lama hangus setiap pengiriman ulang.'),
                    ]),
                Section::make('Akun Operator')
                    ->schema([
                        FlexTextInput::make('max_operators')
                            ->label('Jumlah maksimum operator')
                            ->numeric()
                            ->minValue(1)
                            ->maxValue(500)
                            ->required()
                            ->helperText('Pembuatan operator baru ditolak bila batas ini tercapai.'),
                    ]),
            ])
            ->statePath('data')
            ->model(PortalSetting::class);
    }

    /** @var array<string, mixed> */
    public array $data = [];

    public static function shouldRegisterNavigation(): bool
    {
        return auth()->user()?->hasRole('operator') ?? false;
    }

    public function mount(): void
    {
        abort_unless(auth()->user()?->hasRole('operator'), 403);

        $this->form->fill([
            'invitation_expiry_days' => PortalSetting::invitationExpiryDays(),
            'max_operators' => PortalSetting::maxOperators(),
        ]);
    }

    protected function getHeaderActions(): array
    {
        return [
            Action::make('save')
                ->label('Simpan Pengaturan')
                ->submit('save')
                ->color('primary'),
        ];
    }

    public function save(): void
    {
        $data = $this->form->getState();

        foreach (['invitation_expiry_days', 'max_operators'] as $key) {
            PortalSetting::query()->updateOrCreate(
                ['key' => $key],
                ['value' => (string) $data[$key]],
            );
        }

        AuditLog::query()->create([
            'id' => (string) Str::uuid(),
            'actor_platform_user_id' => auth()->id(),
            'action' => 'portal_settings.updated',
            'target_type' => 'portal_settings',
            'target_id' => null,
            'payload' => json_encode([
                'invitation_expiry_days' => (int) $data['invitation_expiry_days'],
                'max_operators' => (int) $data['max_operators'],
            ]),
            'created_at' => now(),
        ]);

        Notification::make()->title('Pengaturan portal tersimpan')->success()->send();
    }
}
