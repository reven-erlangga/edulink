<?php

namespace App\Models\Platform\AuditLog\Concerns;

use App\Models\Platform\User;
use Illuminate\Database\Eloquent\Relations\BelongsTo;

trait HasRelation
{
    public function actor(): BelongsTo
    {
        return $this->belongsTo(User::class, 'actor_platform_user_id');
    }
}
