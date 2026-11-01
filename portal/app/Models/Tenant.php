<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\HasMany;

/**
 * Tenant catalog — plans/22 §22.2. Sumber kebenaran tenant→db.
 * Satu organization (yayasan) = satu database dedicated `edulink_org_<slug>`.
 *
 * Skema dibuat Alembic (migration platform 0003) — model ini HANYA baca/tulis
 * data, bukan migration.
 */
class Tenant extends Model
{
    protected $table = 'tenants';

    protected $guarded = [];

    protected $keyType = 'string';

    public $incrementing = false;

    public const STATUS_PROVISIONING = 'provisioning';
    public const STATUS_ACTIVE = 'active';
    public const STATUS_SUSPENDED = 'suspended';
    public const STATUS_TERMINATED = 'terminated';
    public const STATUS_FAILED = 'failed';

    protected $casts = [
        'provisioning_started_at' => 'datetime',
        'provisioned_at' => 'datetime',
        'archived_at' => 'datetime',
    ];

    public function provisioningJobs(): HasMany
    {
        return $this->hasMany(TenantProvisioningJob::class, 'tenant_id', 'id');
    }

    public function getDbNameAttribute(): string
    {
        return $this->attributes['db_name'];
    }

    /** util create draft model tanpa menulis DB (dipakai register service). */
    public static function newTenantId(): string
    {
        return (string) \Illuminate\Support\Str::uuid();
    }
}
