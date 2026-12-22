<?php

namespace App\Services;

use App\Mail\SchoolInvitationMail;
use App\Models\Platform\AuditLog\AuditLog;
use App\Models\Platform\PortalSetting;
use App\Models\Platform\SchoolInvitation;
use App\Models\Tenancy\Tenant\Tenant;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Str;

/**
 * Siklus undangan admin sekolah: terbit (undangan lama hangus), kedaluwarsa
 * dari portal_settings (default 1 hari dari seeder), kirim via email.
 */
class SchoolInvitations
{
    public function issue(Tenant $tenant, string $email, ?string $phone, ?string $actorId): SchoolInvitation
    {
        SchoolInvitation::query()
            ->where('tenant_id', $tenant->id)
            ->whereNull('accepted_at')
            ->whereNull('revoked_at')
            ->update(['revoked_at' => now()]);

        $plain = Str::random(64);
        $invitation = SchoolInvitation::create([
            'id' => (string) Str::uuid(),
            'tenant_id' => $tenant->id,
            'email' => $email,
            'phone' => $phone,
            'token_hash' => hash('sha256', $plain),
            'expires_at' => now()->addDays(PortalSetting::invitationExpiryDays()),
            'created_by' => $actorId,
        ]);

        $subdomain = $tenant->subdomain;
        $host = request()->getHost();
        $tenantHost = str_contains($host, '.') && $host !== 'localhost' && $host !== '127.0.0.1'
            ? str_replace(explode('.', $host)[0], $subdomain, $host, 1)
            : $subdomain.'.localhost';
        $scheme = request()->getScheme();
        $url = "{$scheme}://{$tenantHost}:4321/auth/activate-school?token={$plain}";

        AuditLog::query()->create([
            'id' => (string) Str::uuid(),
            'actor_platform_user_id' => $actorId,
            'action' => 'tenant.invitation_sent',
            'target_type' => 'tenant',
            'target_id' => $tenant->id,
            'payload' => json_encode(['email' => $email, 'expires_at' => $invitation->expires_at->toIso8601String()]),
            'created_at' => now(),
        ]);

        try {
            Mail::to($email)->send(new SchoolInvitationMail(
                $tenant->name,
                $url,
                PortalSetting::invitationExpiryDays().' hari',
            ));
        } catch (\Throwable) {
            // Gagal kirim tidak menggagalkan pembuatan undangan; operator dapat kirim ulang.
        }

        return $invitation;
    }
}
