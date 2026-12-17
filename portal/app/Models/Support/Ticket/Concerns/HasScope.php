<?php

namespace App\Models\Support\Ticket\Concerns;

use App\Models\Support\Ticket\Ticket;
use Illuminate\Database\Eloquent\Builder;

trait HasScope
{
    public function scopeOpen(Builder $query): Builder
    {
        return $query->whereIn('status', [Ticket::STATUS_OPEN, Ticket::STATUS_IN_PROGRESS]);
    }

    public function scopeUrgent(Builder $query): Builder
    {
        return $query->where('priority', Ticket::PRIORITY_URGENT)->open();
    }

    public function scopeResolved(Builder $query): Builder
    {
        return $query->whereIn('status', [Ticket::STATUS_RESOLVED, Ticket::STATUS_CLOSED]);
    }
}
