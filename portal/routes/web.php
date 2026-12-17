<?php

use App\Models\Billing\Plan\Plan;
use Barryvdh\DomPDF\Facade\Pdf;
use Illuminate\Support\Facades\Route;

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

        return $pdf->download('Katalog-Paket-Edulink-' . date('Ymd') . '.pdf');
    })->name('admin.plans.export-pdf');
});
