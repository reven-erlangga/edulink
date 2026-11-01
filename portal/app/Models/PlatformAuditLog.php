<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;
use App\Models\PlatformUser;

/**
 * Audit portal — `platform_audit_logs` (plans/04/§10.5). Append-only;
 * SUPERADMIN CRUD via Filament = read-only (tidak ada edit/delete actions).
 */
class PlatformAuditLog extends Model
{
    protected $table = 'platform_audit_logs';

    protected $guarded = [];

    protected $keyType = 'string';

    public $incrementing = false;

    public $timestamps = false; // created_at saja

    protected $casts = [
        'created_at' => 'datetime',
        'payload' => 'array',
    ];

    public function actor()
    {
        return $this->belongsTo(PlatformUser::class, 'actor_platform_user_id');
    }
}
