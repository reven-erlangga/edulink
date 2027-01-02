<?php

namespace App\Filament\Pages\Auth;

use App\Support\Audit\AuthAuditLogger;
use DanHarrin\LivewireRateLimiting\Exceptions\TooManyRequestsException;
use Filament\Actions\Action;
use Filament\Auth\Pages\Login as BaseLogin;
use Filament\Notifications\Notification;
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

    protected function getRateLimitedNotification(TooManyRequestsException $exception): ?Notification
    {
        app(AuthAuditLogger::class)->record(AuthAuditLogger::LOGIN_RATE_LIMITED, null, [
            'guard' => 'web',
            'ip' => request()->ip(),
            'user_agent' => request()->userAgent(),
            'reason' => 'too_many_attempts',
            'retry_after' => $exception->secondsUntilAvailable,
        ]);

        return parent::getRateLimitedNotification($exception);
    }
}
