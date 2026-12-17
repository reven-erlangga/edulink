<?php

namespace App\Models\Support\TicketAttachment;

use App\Models\Support\TicketAttachment\Concerns\HasRelation;
use Illuminate\Database\Eloquent\Concerns\HasUuids;
use Illuminate\Database\Eloquent\Model;

class TicketAttachment extends Model
{
    use HasRelation, HasUuids;

    protected $table = 'ticket_attachments';

    protected $guarded = [];

    public $timestamps = false; // created_at saja (server-side)

    protected $casts = [
        'file_size' => 'integer',
        'created_at' => 'datetime',
    ];
}
