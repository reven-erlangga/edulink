<?php

declare(strict_types=1);

namespace App\Policies\Platform;

use App\Models\Platform\DpaVersion;
use Illuminate\Auth\Access\HandlesAuthorization;
use Illuminate\Foundation\Auth\User as AuthUser;

class DpaVersionPolicy
{
    use HandlesAuthorization;

    public function viewAny(AuthUser $authUser): bool
    {
        return $authUser->can('ViewAny:DpaVersion');
    }

    public function view(AuthUser $authUser, DpaVersion $dpaVersion): bool
    {
        return $authUser->can('View:DpaVersion');
    }

    public function create(AuthUser $authUser): bool
    {
        return $authUser->can('Create:DpaVersion');
    }

    public function update(AuthUser $authUser, DpaVersion $dpaVersion): bool
    {
        return $authUser->can('Update:DpaVersion');
    }

    public function delete(AuthUser $authUser, DpaVersion $dpaVersion): bool
    {
        return $authUser->can('Delete:DpaVersion');
    }

    public function deleteAny(AuthUser $authUser): bool
    {
        return $authUser->can('DeleteAny:DpaVersion');
    }

    public function restore(AuthUser $authUser, DpaVersion $dpaVersion): bool
    {
        return $authUser->can('Restore:DpaVersion');
    }

    public function forceDelete(AuthUser $authUser, DpaVersion $dpaVersion): bool
    {
        return $authUser->can('ForceDelete:DpaVersion');
    }

    public function forceDeleteAny(AuthUser $authUser): bool
    {
        return $authUser->can('ForceDeleteAny:DpaVersion');
    }

    public function restoreAny(AuthUser $authUser): bool
    {
        return $authUser->can('RestoreAny:DpaVersion');
    }

    public function replicate(AuthUser $authUser, DpaVersion $dpaVersion): bool
    {
        return $authUser->can('Replicate:DpaVersion');
    }

    public function reorder(AuthUser $authUser): bool
    {
        return $authUser->can('Reorder:DpaVersion');
    }
}
