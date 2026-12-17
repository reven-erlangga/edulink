<?php

namespace App\Models\Support\TicketMessage;

use App\Models\Support\TicketMessage\Concerns\HasRelation;
use Illuminate\Database\Eloquent\Concerns\HasUuids;
use Illuminate\Database\Eloquent\Model;

class TicketMessage extends Model
{
    use HasRelation, HasUuids;

    protected $table = 'ticket_messages';

    protected $guarded = [];

    public $timestamps = false; // created_at saja (server-side)

    protected $casts = [
        'created_at' => 'datetime',
    ];
}
