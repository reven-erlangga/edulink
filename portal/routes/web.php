<?php

use App\Models\Billing\Plan\Plan;
use App\Models\Platform\User;
use Barryvdh\DomPDF\Facade\Pdf;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Facades\Route;
use Laravel\Socialite\Facades\Socialite;

Route::get('/', function () {
    return view('welcome');
});

Route::middleware(['web', 'auth'])->group(function () {
    Route::get('/admin/plans/export-pdf', function () {
        $plans = Plan::query()
            ->where('is_active', true)
            ->orderBy('sort_order', 'asc')
            ->get();

        $modules = Plan::MODULE_DETAILS;

        $pdf = Pdf::loadView('pdf.rate-card', compact('plans', 'modules'))
            ->setPaper('a4', 'portrait')
            ->setOption('isHtml5ParserEnabled', true)
            ->setOption('isRemoteEnabled', true);

        return $pdf->download('Katalog-Paket-Edulink-'.date('Ymd').'.pdf');
    })->name('admin.plans.export-pdf');
});

Route::get('/auth/google', function () {
    if (! config('services.google.client_id')) {
        return redirect('/admin/login')->with('error', 'Login Google belum dikonfigurasi.');
    }

    return Socialite::driver('google')->redirect();
})->name('auth.google');

Route::get('/auth/google/callback', function () {
    try {
        $googleUser = Socialite::driver('google')->user();
    } catch (Throwable) {
        return redirect('/admin/login')->with('error', 'Gagal masuk dengan Google.');
    }
    $user = User::query()
        ->where('email', $googleUser->getEmail())
        ->where('is_active', true)
        ->first();
    if (! $user) {
        return redirect('/admin/login')->with('error', 'Akun Google ini tidak terdaftar sebagai operator.');
    }
    Auth::login($user);

    return redirect('/admin');
})->name('auth.google.callback');
