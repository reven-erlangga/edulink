<?php

namespace App\Models\Platform\AuditLog;

use App\Models\Platform\AuditLog\Concerns\HasRelation;
use Illuminate\Database\Eloquent\Model;

/**
 * Audit portal — `platform_audit_logs` (plans/04/§10.5). Append-only;
 * SUPERADMIN CRUD via Filament = read-only (tidak ada edit/delete actions).
 */
class AuditLog extends Model
{
    use HasRelation;

    protected $table = 'platform_audit_logs';

    protected $guarded = [];

    protected $keyType = 'string';

    public $incrementing = false;

    public $timestamps = false; // created_at saja

    protected $casts = [
        'created_at' => 'datetime',
        'payload' => 'array',
    ];
}
