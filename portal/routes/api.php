<?php

use App\Http\Controllers\Api\TenantSupportTicketController;
use Illuminate\Support\Facades\Route;

Route::prefix('tenant/tickets')->group(function () {
    Route::post('/', [TenantSupportTicketController::class, 'store']);
    Route::post('/{ticket}/reply', [TenantSupportTicketController::class, 'reply']);
});
