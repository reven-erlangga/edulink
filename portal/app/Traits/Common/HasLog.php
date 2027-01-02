<?php

namespace App\Traits\Common;

use App\Models\Platform\AuditLog\AuditLog;
use App\Support\Audit\PiiMasker;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\HasMany;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Facades\Event;
use Illuminate\Support\Str;

/**
 * Trait HasLog — Mengadopsi pola audit log otomatis & mudah dipakai seperti project Sutomo.
 * Merekam lifecycle event (created, updated, deleted) dan menyediakan helper logActivity().
 */
trait HasLog
{
    public static function bootHasLog(): void
    {
        $class = static::class;

        Event::listen("eloquent.created: {$class}", function (Model $model): void {
            $name = $model->name ?? $model->title ?? $model->subdomain ?? class_basename($model);
            $model->logActivity('created', class_basename($model)." [{$name}] berhasil dibuat.");
        });

        Event::listen("eloquent.updated: {$class}", function (Model $model): void {
            $dirty = $model->getDirty();

            // Abaikan kolom timestamp & token agar tidak memicu log berisik
            unset($dirty['updated_at'], $dirty['remember_token']);

            if (empty($dirty)) {
                return;
            }

            $original = array_intersect_key($model->getRawOriginal(), $dirty);
            $name = $model->name ?? $model->title ?? $model->subdomain ?? class_basename($model);

            $model->logActivity(
                'updated',
                class_basename($model)." [{$name}] diperbarui.",
                [
                    'old' => $original,
                    'new' => $dirty,
                ]
            );
        });

        Event::listen("eloquent.deleted: {$class}", function (Model $model): void {
            $name = $model->name ?? $model->title ?? $model->subdomain ?? class_basename($model);
            $model->logActivity('deleted', class_basename($model)." [{$name}] dihapus dari sistem.");
        });
    }

    /**
     * Relasi ke riwayat log audit untuk model ini.
     */
    public function auditLogs(): HasMany
    {
        return $this->hasMany(AuditLog::class, 'target_id', $this->getKeyName())
            ->where('target_type', class_basename($this));
    }

    /**
     * Helper manual untuk mencatat aktivitas / audit log pada model ini.
     */
    public function logActivity(string $action, ?string $reason = null, ?array $payload = null): AuditLog
    {
        $prefix = strtolower(class_basename($this));
        $fullAction = str_contains($action, '.') ? $action : "{$prefix}.{$action}";

        return AuditLog::query()->create([
            'id' => (string) Str::uuid(),
            'actor_platform_user_id' => Auth::id(),
            'target_type' => class_basename($this),
            'target_id' => $this->getKey(),
            'action' => $fullAction,
            'reason' => $reason,
            'payload' => PiiMasker::mask($payload ?? []) ?? [],
            'created_at' => now(),
        ]);
    }
}
