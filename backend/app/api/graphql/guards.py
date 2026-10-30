"""Guards API — `08` §8.8 (deny by action, allow by scope).

require_permission dipanggil di ENTRY resolver, sebelum sana ada query DB.
Error dibawa ke GraphQL dengan code (extensions) — tidak bocor stack."""
from __future__ import annotations

from strawberry.exceptions import GraphQLError

from app.core.permissions import Permission
from app.domains.tenant.services.scope import Access


def denied(permission: str) -> GraphQLError:
    return GraphQLError(
        "Akses ditolak — Anda tidak memiliki izin ini",
        extensions={
            "code": "PERMISSION_DENIED",
            "permission": permission,
        },
    )


def require_permission(access: Access, permission: str) -> None:
    """Selector @permission('xxx') — throw GraphQLError bila tidak memegang."""
    if not access.permissions or permission not in access.permissions:
        raise denied(permission)
