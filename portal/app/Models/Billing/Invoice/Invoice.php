<?php

namespace App\Models\Billing\Invoice;

use App\Models\Billing\Invoice\Concerns\HasRelation;
use App\Traits\Common\HasLog;
use Illuminate\Database\Eloquent\Concerns\HasUuids;
use Illuminate\Database\Eloquent\Model;

class Invoice extends Model
{
    use HasLog, HasRelation, HasUuids;

    protected $table = 'invoices';

    protected $guarded = [];

    protected $keyType = 'string';

    public $incrementing = false;

    public $timestamps = false; // created_at saja

    public const STATUS_OPEN = 'open';

    public const STATUS_PAID = 'paid';

    public const STATUS_VOID = 'void';

    protected $casts = [
        'amount' => 'integer',
        'due_at' => 'datetime',
        'paid_at' => 'datetime',
        'period_start' => 'datetime',
        'period_end' => 'datetime',
        'created_at' => 'datetime',
    ];
}
