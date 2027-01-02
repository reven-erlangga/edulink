//! Application use cases for RBAC management.
//!
//! These are the business-logic services that the API endpoints call.
//! They coordinate between the domain model and the repository port.

use std::sync::Arc;

use async_trait::async_trait;
use uuid::Uuid;

use crate::error::AccessError;
use crate::features::access::domain::{
    check_permissions, check_role_permission, default_role_definitions, PermissionCheck, Role,
    RoleDefinition,
};

/// Repository port for role/user persistence operations.
///
/// Implementations: PostgreSQL (`PostgresRoleRepository`) and in-memory
/// (`MemoryRoleRepository`) used by tests.
#[async_trait]
pub trait RoleRepository: Send + Sync + 'static {
    /// Idempotently seed the default role catalog (student, teacher, parent,
    /// owner) with their permission sets.
    async fn seed_default_roles(&self) -> Result<(), AccessError>;

    /// List role definitions from the role catalog.
    async fn list_role_definitions(&self) -> Result<Vec<RoleDefinition>, AccessError>;

    /// Assign a role to a user within a foundation (idempotent).
    async fn assign_role(
        &self,
        foundation_id: Uuid,
        user_id: Uuid,
        role: Role,
        assigned_by: Uuid,
    ) -> Result<(), AccessError>;

    /// Revoke a role from a user within a foundation (idempotent).
    async fn revoke_role(
        &self,
        foundation_id: Uuid,
        user_id: Uuid,
        role: Role,
        revoked_by: Uuid,
    ) -> Result<(), AccessError>;

    /// All roles currently assigned to a user within a foundation.
    async fn get_user_roles(
        &self,
        foundation_id: Uuid,
        user_id: Uuid,
    ) -> Result<Vec<Role>, AccessError>;

    /// List users holding a role within a foundation.
    async fn list_users_by_role(
        &self,
        foundation_id: Uuid,
        role: Role,
    ) -> Result<Vec<Uuid>, AccessError>;

    /// Count users holding a role within a foundation.
    async fn count_users_by_role(
        &self,
        foundation_id: Uuid,
        role: Role,
    ) -> Result<usize, AccessError>;

    /// Readiness probe for the underlying store.
    async fn ping(&self) -> Result<(), AccessError>;
}

/// Use case: assign a role to a user.
pub async fn assign_role(
    repo: &dyn RoleRepository,
    foundation_id: Uuid,
    user_id: Uuid,
    role: Role,
    actor: Uuid,
) -> Result<(), AccessError> {
    let actor_roles = repo.get_user_roles(foundation_id, actor).await?;
    if !check_permissions(&actor_roles, "role.assign") {
        return Err(AccessError::PermissionDenied {
            message: "Hanya owner yang dapat menugaskan role".to_string(),
        });
    }

    // Only an owner may grant the owner role.
    if role == Role::Owner && !actor_roles.contains(&Role::Owner) {
        return Err(AccessError::PermissionDenied {
            message: "Hanya owner yang dapat menugaskan role owner".to_string(),
        });
    }

    repo.assign_role(foundation_id, user_id, role, actor).await
}

/// Use case: revoke a role from a user.
pub async fn revoke_role(
    repo: &dyn RoleRepository,
    foundation_id: Uuid,
    user_id: Uuid,
    role: Role,
    actor: Uuid,
) -> Result<(), AccessError> {
    let actor_roles = repo.get_user_roles(foundation_id, actor).await?;
    if !check_permissions(&actor_roles, "role.revoke") {
        return Err(AccessError::PermissionDenied {
            message: "Hanya owner yang dapat membatalkan role".to_string(),
        });
    }

    // An owner cannot revoke their own owner role.
    if user_id == actor && role == Role::Owner {
        return Err(AccessError::BadRequest {
            message: "Tidak dapat membatalkan role owner Anda sendiri".to_string(),
        });
    }

    repo.revoke_role(foundation_id, user_id, role, actor).await
}

/// Use case: check if a user has a specific permission/action.
pub async fn check_permission(
    repo: &dyn RoleRepository,
    foundation_id: Uuid,
    user_id: Uuid,
    action: &str,
) -> Result<PermissionCheck, AccessError> {
    let roles = repo.get_user_roles(foundation_id, user_id).await?;
    if roles.is_empty() {
        return Ok(PermissionCheck {
            allowed: false,
            reason: Some("Pengguna belum memiliki role".to_string()),
            missing: vec![action.to_string()],
        });
    }

    let allowed = roles.iter().any(|role| check_role_permission(role, action));
    let missing = if allowed {
        Vec::new()
    } else {
        vec![action.to_string()]
    };
    let reason = if allowed {
        None
    } else {
        Some("Permission tidak dimiliki".to_string())
    };

    Ok(PermissionCheck {
        allowed,
        reason,
        missing,
    })
}

/// Use case: list users with a specific role in a foundation.
pub async fn list_users_by_role(
    repo: &dyn RoleRepository,
    foundation_id: Uuid,
    role: Role,
) -> Result<Vec<Uuid>, AccessError> {
    repo.list_users_by_role(foundation_id, role).await
}

/// Use case: list role definitions from the catalog.
pub async fn list_roles(repo: &dyn RoleRepository) -> Result<Vec<RoleDefinition>, AccessError> {
    repo.list_role_definitions().await
}

/// Use case: seed default roles for a foundation.
///
/// Seeds the role catalog (student, teacher, parent, owner) idempotently. When
/// the foundation has no owner yet, the authenticated actor is recorded as the
/// first owner — allowed only when the auth token carries an owner role.
pub async fn seed_default_roles(
    repo: &dyn RoleRepository,
    foundation_id: Uuid,
    actor: Uuid,
    actor_token_roles: &[String],
) -> Result<(), AccessError> {
    repo.seed_default_roles().await?;

    let owners = repo.list_users_by_role(foundation_id, Role::Owner).await?;
    if owners.is_empty() {
        let token_is_owner = actor_token_roles
            .iter()
            .any(|r| matches!(r.to_lowercase().as_str(), "owner" | "superadmin"));
        if !token_is_owner {
            return Err(AccessError::PermissionDenied {
                message: "Hanya owner yang dapat menyemai role default yayasan".to_string(),
            });
        }
        repo.assign_role(foundation_id, actor, Role::Owner, actor)
            .await?;
    }

    Ok(())
}

/// Application service injected into the Rocket state.
pub struct AccessService {
    repo: Arc<dyn RoleRepository>,
}

impl AccessService {
    pub fn new(repo: Arc<dyn RoleRepository>) -> Self {
        Self { repo }
    }

    pub fn repository(&self) -> &Arc<dyn RoleRepository> {
        &self.repo
    }

    pub async fn ping(&self) -> Result<(), AccessError> {
        self.repo.ping().await
    }

    pub async fn list_roles(&self) -> Result<Vec<RoleDefinition>, AccessError> {
        list_roles(self.repo.as_ref()).await
    }

    pub fn default_roles(&self) -> Vec<RoleDefinition> {
        default_role_definitions()
    }

    pub async fn assign_role(
        &self,
        foundation_id: Uuid,
        user_id: Uuid,
        role: Role,
        actor: Uuid,
    ) -> Result<(), AccessError> {
        assign_role(self.repo.as_ref(), foundation_id, user_id, role, actor).await
    }

    pub async fn revoke_role(
        &self,
        foundation_id: Uuid,
        user_id: Uuid,
        role: Role,
        actor: Uuid,
    ) -> Result<(), AccessError> {
        revoke_role(self.repo.as_ref(), foundation_id, user_id, role, actor).await
    }

    pub async fn check_permission(
        &self,
        foundation_id: Uuid,
        user_id: Uuid,
        action: &str,
    ) -> Result<PermissionCheck, AccessError> {
        check_permission(self.repo.as_ref(), foundation_id, user_id, action).await
    }

    pub async fn list_users_by_role(
        &self,
        foundation_id: Uuid,
        role: Role,
    ) -> Result<Vec<Uuid>, AccessError> {
        list_users_by_role(self.repo.as_ref(), foundation_id, role).await
    }

    pub async fn get_user_roles(
        &self,
        foundation_id: Uuid,
        user_id: Uuid,
    ) -> Result<Vec<Role>, AccessError> {
        self.repo.get_user_roles(foundation_id, user_id).await
    }

    pub async fn seed_default_roles(
        &self,
        foundation_id: Uuid,
        actor: Uuid,
        actor_token_roles: &[String],
    ) -> Result<(), AccessError> {
        seed_default_roles(self.repo.as_ref(), foundation_id, actor, actor_token_roles).await
    }
}
