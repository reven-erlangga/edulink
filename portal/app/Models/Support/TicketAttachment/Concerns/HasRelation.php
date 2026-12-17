<?php

namespace App\Models\Support\TicketAttachment\Concerns;

use App\Models\Support\TicketMessage\TicketMessage;
use Illuminate\Database\Eloquent\Relations\BelongsTo;

trait HasRelation
{
    public function message(): BelongsTo
    {
        return $this->belongsTo(TicketMessage::class, 'message_id');
    }
}
