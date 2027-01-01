//! Application use cases for RBAC management.
//!
//! These are the business-logic services that the API endpoints call.
//! They coordinate between the domain model and the infrastructure repositories.

#[allow(unused_imports)]
use std::sync::Arc;
use uuid::Uuid;
use crate::features::access::domain::{Role, PermissionSet, check_role_permission, validate_role};
use crate::error::AccessError;

/// Repository trait for role/user persistence operations.
pub trait RoleRepository: Send + Sync + 'static {
    async fn assign_role(&self, user_id: Uuid, role: Role, assigned_by: Uuid) -> Result<(), AccessError>;
    async fn revoke_role(&self, user_id: Uuid, role: Role, revoked_by: Uuid) -> Result<(), AccessError>;
    async fn get_user_role(&self, user_id: Uuid) -> Result<Option<Role>, AccessError>;
    async fn list_users_by_role(&self, role: Role) -> Result<Vec<Uuid>, AccessError>;
    async fn count_users_by_role(&self, role: Role) -> Result<usize, AccessError>;
}

/// Use case: assign a role to a user.
pub async fn assign_role<R: RoleRepository + ?Sized>(
    repo: &R,
    user_id: Uuid,
    role: Role,
    actor: Uuid,
) -> Result<(), AccessError> {
    // Role is already validated by the enum type system
    // validate_role is for string inputs from APIs, skipped here

    // Check actor has permission to assign roles
    // Get actor role
    // Get actor role
    let actor_role_match = repo.get_user_role(actor).await?;
    let actor_role = match actor_role_match {
        Ok(role) => role,
        Err(e) => return Err(AccessError::InternalError { message: format!("Gagal membaca role actor: {}", e) }),
    };

    // Only owner and teacher can assign roles
    if actor_role != Role::Owner && actor_role != Role::Teacher {
        return Err(AccessError::PermissionDenied {
            message: "Hanya owner atau guru yang dapat menugas role".to_string(),
        });
    }

    // Owner cannot be assigned by non-owner
    if actor_role != Role::Owner && role == Role::Owner {
        return Err(AccessError::PermissionDenied {
            message: "Hanya owner yang dapat menugas role owner".to_string(),
        });
    }

    repo.assign_role(user_id, role, actor).await
}

/// Use case: revoke a role from a user.
pub async fn revoke_role<R: RoleRepository + ?Sized>(
    repo: &R,
    user_id: Uuid,
    role: Role,
    actor: Uuid,
) -> Result<(), AccessError> {
    // Get actor role
    // Get actor role
    let actor_role_match = repo.get_user_role(actor).await?;
    let actor_role = match actor_role_match {
        Ok(role) => role,
        Err(e) => return Err(AccessError::InternalError { message: format!("Gagal membaca role actor: {}", e) }),
    };

    // Only owner can revoke roles
    if actor_role != Role::Owner {
        return Err(AccessError::PermissionDenied {
            message: "Hanya owner yang dapat membatalkan role".to_string(),
        });
    }

    // Cannot revoke own owner role
    if user_id == actor && role == Role::Owner {
        return Err(AccessError::BadRequest {
            message: "Tidak dapat membatalkan role owner Anda sendiri".to_string(),
        });
    }

    repo.revoke_role(user_id, role, actor).await
}

/// Use case: check if a user has a specific permission/action.
pub async fn check_permission<R: RoleRepository + ?Sized>(
    repo: &R,
    user_id: Uuid,
    action: &str,
) -> Result<crate::features::access::domain::PermissionCheck, AccessError> {
    // Get user role
    // Get user role
    let user_role_match = repo.get_user_role(user_id).await?;
    let user_role = match user_role_match {
        Ok(role) => role,
        Err(e) => return Err(AccessError::InternalError { message: format!("Gagal membaca role: {}", e) }),
    };

    let allowed = check_role_permission(&user_role, action);
    let missing: Vec<String> = if !allowed {
        vec![action.to_string()]
    } else {
        vec![]
    };

    Ok(crate::features::access::domain::PermissionCheck {
        allowed,
        reason: if allowed {
            None
        } else {
            Some("Permission tidak dimiliki".to_string())
        },
        missing,
    })
}

/// Use case: list users with a specific role.
pub async fn list_users_by_role<R: RoleRepository + ?Sized>(
    repo: &R,
    role: Role,
) -> Result<Vec<Uuid>, AccessError> {
    repo.list_users_by_role(role).await
}

/// Use case: seed default roles for a new foundation.
pub async fn seed_default_roles<R: RoleRepository + ?Sized>(
    repo: &R,
    _foundation_id: Uuid,
) -> Result<(), AccessError> {
    // Check if roles already exist
    let existing_count = repo.count_users_by_role(Role::Student).await?;

    if existing_count > 0 {
        // Roles already seeded, skip
        return Ok(());
    }

    // Create default role assignments for the foundation
    let owner_id = Uuid::new_v4();
    repo.assign_role(owner_id, Role::Owner, owner_id).await?;

    // Assign teacher role (assigned by owner)
    let teacher_id = Uuid::new_v4();
    repo.assign_role(teacher_id, Role::Teacher, owner_id).await?;

    // Assign parent role (assigned by owner)
    let parent_id = Uuid::new_v4();
    repo.assign_role(parent_id, Role::Parent, owner_id).await?;

    // Assign student role (assigned by owner)
    let student_id = Uuid::new_v4();
    repo.assign_role(student_id, Role::Student, owner_id).await?;

    Ok(())
}
