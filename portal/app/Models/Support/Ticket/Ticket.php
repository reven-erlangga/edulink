<?php

namespace App\Models\Support\Ticket;

use App\Models\Support\Ticket\Concerns\HasRelation;
use App\Models\Support\Ticket\Concerns\HasScope;
use App\Traits\Common\HasLog;
use Illuminate\Database\Eloquent\Concerns\HasUuids;
use Illuminate\Database\Eloquent\Model;

class Ticket extends Model
{
    use HasLog, HasRelation, HasScope, HasUuids;

    protected $table = 'tickets';

    protected $guarded = [];

    protected $keyType = 'string';

    public $incrementing = false;

    public const CATEGORY_TECHNICAL = 'technical';

    public const CATEGORY_BILLING = 'billing';

    public const CATEGORY_FEATURE_REQUEST = 'feature_request';

    public const CATEGORY_ACCOUNT = 'account';

    public const PRIORITY_LOW = 'low';

    public const PRIORITY_NORMAL = 'normal';

    public const PRIORITY_HIGH = 'high';

    public const PRIORITY_URGENT = 'urgent';

    public const STATUS_OPEN = 'open';

    public const STATUS_IN_PROGRESS = 'in_progress';

    public const STATUS_RESOLVED = 'resolved';

    public const STATUS_CLOSED = 'closed';

    protected $casts = [
        'resolved_at' => 'datetime',
        'closed_at' => 'datetime',
        'last_message_at' => 'datetime',
        'created_at' => 'datetime',
        'updated_at' => 'datetime',
    ];
}
