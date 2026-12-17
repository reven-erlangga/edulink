<?php

namespace App\Models\Tenancy\Tenant;

use App\Models\Tenancy\Tenant\Concerns\HasAttribute;
use App\Models\Tenancy\Tenant\Concerns\HasRelation;
use App\Traits\Common\HasLog;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

/**
 * Tenant catalog — plans/22 §22.2. Sumber kebenaran tenant→db.
 * Satu organization (yayasan) = satu database dedicated `edulink_org_<slug>`.
 *
 * Skema dibuat Alembic (migration platform 0003) — model ini HANYA baca/tulis
 * data, bukan migration.
 */
class Tenant extends Model
{
    use HasAttribute, HasLog, HasRelation;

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

    /** util create draft model tanpa menulis DB (dipakai register service). */
    public static function newTenantId(): string
    {
        return (string) Str::uuid();
    }
}
