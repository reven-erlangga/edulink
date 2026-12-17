<?php

namespace App\Models\Support\Ticket\Concerns;

use App\Models\Platform\User;
use App\Models\Support\TicketMessage\TicketMessage;
use App\Models\Tenancy\Tenant\Tenant;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Database\Eloquent\Relations\HasMany;

trait HasRelation
{
    public function tenant(): BelongsTo
    {
        return $this->belongsTo(Tenant::class, 'tenant_id');
    }

    public function assignee(): BelongsTo
    {
        return $this->belongsTo(User::class, 'assigned_to');
    }

    public function messages(): HasMany
    {
        return $this->hasMany(TicketMessage::class, 'ticket_id')
            ->orderBy('created_at');
    }
}
