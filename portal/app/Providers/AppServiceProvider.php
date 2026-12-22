<?php

namespace App\Providers;

use App\Telemetry\Telemetry;
use BezhanSalleh\FilamentShield\FilamentShield;
use Illuminate\Support\ServiceProvider;

class AppServiceProvider extends ServiceProvider
{
    /**
     * Register any application services.
     */
    public function register(): void
    {
        $this->app->singleton(Telemetry::class);
    }

    /**
     * Bootstrap any application services.
     */
    public function boot(): void
    {
        // Kebijakan yang digenerate Shield berada di luar discovery Laravel.
        app(FilamentShield::class)->enforcePolicies();
    }
}
