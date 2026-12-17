<?php

namespace App\Models\Tenancy\Tenant\Concerns;

use Illuminate\Database\Eloquent\Casts\Attribute;

trait HasAttribute
{
    protected function dbName(): Attribute
    {
        return Attribute::make(
            get: fn (): ?string => $this->attributes['db_name'] ?? null,
        );
    }
}
