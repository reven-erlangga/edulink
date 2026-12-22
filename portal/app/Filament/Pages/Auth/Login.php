<?php

namespace App\Filament\Pages\Auth;

use Filament\Actions\Action;
use Filament\Auth\Pages\Login as BaseLogin;
use Filament\Schemas\Components\Actions;
use Filament\Schemas\Components\Text;
use Filament\Schemas\Schema;

class Login extends BaseLogin
{
    public function form(Schema $schema): Schema
    {
        return $schema
            ->components([
                $this->getEmailFormComponent(),
                $this->getPasswordFormComponent(),
                $this->getRememberFormComponent(),
                Text::make('googleDivider')
                    ->content('atau lanjutkan dengan'),
                Actions::make([
                    Action::make('google')
                        ->label('Masuk dengan Google')
                        ->color('gray')
                        ->url(route('auth.google'))
                        ->openUrlInNewTab(false),
                ])->fullWidth(),
            ]);
    }
}
