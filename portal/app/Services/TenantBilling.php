<?php

namespace App\Services;

use App\Models\Billing\Subscription\Subscription;
use App\Models\Platform\AuditLog\AuditLog;
use App\Models\Tenancy\Tenant\Tenant;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Str;

/**
 * Billing gates — plans/22 §22.3 (PC-5).
 *
 *   trial → past_due     : trial_ends_at terlewati  /  rollover tanpa bayar
 *   past_due → suspended : grace 5 hari lewat → tenants.suspended juga
 *   dunning email D-7 / D-1 (Mailpit di dev)
 *
 * Manual: markPaid (Filament) → active + perpanjang periode.
 */
class TenantBilling
{
    public const GRACE_DAYS = 5;

    /** trial → past_due (dipanggil `tenants:rollover`). */
    public function rollover(): array
    {
        $now = now();
        $changed = [];
        $subs = Subscription::query()->whereIn('status', ['trial', 'active'])->where('current_period_end', '<', $now)->get();
        foreach ($subs as $sub) {
            $sub->update(['status' => 'past_due']);
            $this->audit($sub, 'subscription.rollover.past_due', ['tenant' => $sub->tenant_id]);
            $changed[] = $sub->id;
        }
        return $changed;
    }

    /** email pengingat (D-7 / D-1) — dipanggil `tenants:dunning`. */
    public function dunning(): int
    {
        $now = now();
        $count = 0;
        $subs = Subscription::query()->where('status', 'past_due')->where('current_period_end', '>=', $now)->get();
        foreach ($subs as $sub) {
            $hoursLeft = $now->diffInHours($sub->current_period_end, false);
            foreach ([168, 24] as $target) {
                if (abs($hoursLeft - $target) <= 12) {
                    $days = (int) round($target / 24);
                    $this->email($sub, "Tagihan EduLink ({$days} hari lagi)", "Periode berakhir " . $sub->current_period_end->toDayDateTimeString());
                    $count++;
                }
            }
        }
        return $count;
    }

    /** past_due lewat grace → suspend (dipanggil `tenants:suspend-overdue`). */
    public function suspendOverdue(): array
    {
        $now = now();
        $deadline = $now->copy()->subDays(self::GRACE_DAYS);
        $subs = Subscription::query()->where('status', 'past_due')->where('current_period_end', '<', $deadline)->get();
        $changed = [];
        $fast = app(FastApi::class);
        foreach ($subs as $sub) {
            $sub->update(['status' => 'suspended']);
            $tenant = Tenant::query()->where('id', $sub->tenant_id)->first();
            if ($tenant) {
                $tenant->update(['status' => Tenant::STATUS_SUSPENDED]);
            }
            $this->audit($sub, 'tenant.suspended_overdue', ['tenant' => $sub->tenant_id]);
            if ($tenant) {
                if ($tenant->owner_email) {
                    $this->email($sub, 'Akses EduLink ditangguhkan', 'Masa tenggang berakhir. Aktifkan kembali pembayaran untuk memulihkan.');
                }
                $fast->invalidateTenantCache($tenant->id);
            }
            $changed[] = $sub->id;
        }
        return $changed;
    }

    /** PC-5 markPaid — manual (Filament action) atau CLI. */
    public function markPaid(Subscription $sub, ?string $via = 'manual'): void
    {
        $sub->update([
            'status' => 'active',
            'current_period_start' => now(),
            'current_period_end' => $sub->billing_cycle === 'yearly' ? now()->addYear() : now()->addMonth(),
        ]);
        $this->audit($sub, 'subscription.marked_paid', ['via' => $via]);
        $tenant = Tenant::query()->where('id', $sub->tenant_id)->first();
        if ($tenant) {
            $tenant->update(['status' => Tenant::STATUS_ACTIVE]);
            app(FastApi::class)->invalidateTenantCache($tenant->id);
        }
    }

    /** dipakai provisioning step_finalize — trial sesuai plans.trial_days. */
    public function ensureTrialSubscription(string $tenantId, string $planCode, ?\DateTime $provisionedAt = null): Subscription
    {
        $sub = Subscription::query()->where('tenant_id', $tenantId)->first();
        if ($sub) {
            return $sub;
        }
        $plan = \App\Models\Billing\Plan\Plan::query()->where('code', $planCode)->first();
        $trialDays = $plan?->trial_days ?? 14;
        return Subscription::query()->create([
            'tenant_id' => $tenantId,
            'plan_code' => $planCode,
            'status' => $planCode === 'enterprise' ? 'active' : 'trial',
            'billing_cycle' => 'monthly',
            'trial_ends_at' => now()->addDays($trialDays),
            'current_period_end' => now()->addDays($trialDays),
        ]);
    }

    private function email(Subscription $sub, string $subject, string $body): void
    {
        $tenant = Tenant::query()->where('id', $sub->tenant_id)->first();
        $to = $tenant?->owner_email;
        if (! $to) {
            return;
        }
        Mail::raw($body, function ($m) use ($to, $subject) {
            $m->to($to)->subject($subject);
        });
        $this->audit($sub, 'billing.email.sent', ['to' => $to, 'subject' => $subject]);
    }

    private function audit(Subscription $sub, string $action, array $payload): void
    {
        AuditLog::query()->create([
            'id' => (string) Str::uuid(),
            'actor_platform_user_id' => auth()->id(),
            'action' => $action,
            'target_type' => 'subscription',
            'target_id' => $sub->id,
            'payload' => json_encode($payload),
            'created_at' => now(),
        ]);
    }
}
