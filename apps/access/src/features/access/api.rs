//! HTTP API for the access feature (Rocket routes and DTOs).
//!
//! All `/api/v1/access` routes require a bearer token verified by
//! [`crate::auth::TokenVerifier`]. The caller identity (`sub`) and foundation
//! (`org`) come from the verified token; the actor is never taken from the
//! request body.

use std::sync::Arc;

use rocket::serde::json::Json;
use rocket::State;
use serde::{Deserialize, Serialize};
use uuid::Uuid;

use crate::auth::{sync_roles_to_auth, AccessAuth};
use crate::config::AuthConfig;
use crate::error::AccessError;
use crate::features::access::application::AccessService;
use crate::features::access::domain::{validate_role, PermissionCheck, RoleDefinition};

#[derive(Clone)]
pub struct AppState {
    pub service: Arc<AccessService>,
    pub auth: AuthConfig,
}

#[derive(Debug, Serialize, Deserialize)]
pub struct HealthResponse {
    pub status: &'static str,
}

#[rocket::get("/healthz")]
pub async fn health(state: &State<AppState>) -> Result<Json<HealthResponse>, AccessError> {
    state.service.ping().await?;
    Ok(Json(HealthResponse { status: "ok" }))
}

#[rocket::get("/api/v1/access/roles")]
pub async fn list_roles(
    state: &State<AppState>,
    auth: AccessAuth,
) -> Result<Json<Vec<RoleDefinition>>, AccessError> {
    auth.user()?;
    Ok(Json(state.service.list_roles().await?))
}

#[rocket::get("/api/v1/access/roles/default")]
pub async fn default_roles(
    state: &State<AppState>,
    auth: AccessAuth,
) -> Result<Json<Vec<RoleDefinition>>, AccessError> {
    auth.user()?;
    Ok(Json(state.service.default_roles()))
}

#[derive(Debug, Deserialize)]
pub struct RoleAssignmentRequest {
    pub user_id: Uuid,
    pub role: String,
}

#[derive(Debug, Serialize, Deserialize)]
pub struct RoleAssignmentResponse {
    pub success: bool,
    pub message: String,
}

#[rocket::post("/api/v1/access/roles/assign", data = "<req>")]
pub async fn assign_role(
    state: &State<AppState>,
    auth: AccessAuth,
    req: Json<RoleAssignmentRequest>,
) -> Result<Json<RoleAssignmentResponse>, AccessError> {
    let actor = auth.user()?;
    let role =
        validate_role(&req.role).map_err(|message| AccessError::ValidationFailed { message })?;
    state
        .service
        .assign_role(actor.org_id, req.user_id, role, actor.user_id)
        .await?;
    if let Err(err) = sync_user_roles(&state, actor.org_id, req.user_id).await {
        return Err(err);
    }
    Ok(Json(RoleAssignmentResponse {
        success: true,
        message: "Role berhasil ditugaskan".to_string(),
    }))
}

#[rocket::post("/api/v1/access/roles/revoke", data = "<req>")]
pub async fn revoke_role(
    state: &State<AppState>,
    auth: AccessAuth,
    req: Json<RoleAssignmentRequest>,
) -> Result<Json<RoleAssignmentResponse>, AccessError> {
    let actor = auth.user()?;
    let role =
        validate_role(&req.role).map_err(|message| AccessError::ValidationFailed { message })?;
    state
        .service
        .revoke_role(actor.org_id, req.user_id, role, actor.user_id)
        .await?;
    if let Err(err) = sync_user_roles(&state, actor.org_id, req.user_id).await {
        return Err(err);
    }
    Ok(Json(RoleAssignmentResponse {
        success: true,
        message: "Role berhasil dibatalkan".to_string(),
    }))
}

async fn sync_user_roles(
    state: &AppState,
    foundation_id: Uuid,
    user_id: Uuid,
) -> Result<(), AccessError> {
    if state.auth.auth_sync_url.trim().is_empty() {
        return Ok(());
    }
    let roles = state.service.get_user_roles(foundation_id, user_id).await?;
    let role_names: Vec<String> = roles.iter().map(|r| r.as_str().to_string()).collect();
    sync_roles_to_auth(&state.auth, user_id, foundation_id, role_names)
        .await
        .map_err(|message| AccessError::ServiceUnavailable { message })
}

#[derive(Debug, Serialize, Deserialize)]
pub struct PermissionCheckResponse {
    pub user_id: Uuid,
    pub action: String,
    pub allowed: bool,
    pub reason: Option<String>,
    pub missing: Vec<String>,
}

#[rocket::get("/api/v1/access/permissions/check?<user_id>&<action>")]
pub async fn check_permission(
    state: &State<AppState>,
    auth: AccessAuth,
    user_id: String,
    action: String,
) -> Result<Json<PermissionCheckResponse>, AccessError> {
    let actor = auth.user()?;
    let target = Uuid::parse_str(user_id.trim()).map_err(|_| AccessError::ValidationFailed {
        message: "user_id harus berupa UUID yang valid".to_string(),
    })?;
    let check: PermissionCheck = state
        .service
        .check_permission(actor.org_id, target, &action)
        .await?;
    Ok(Json(PermissionCheckResponse {
        user_id: target,
        action,
        allowed: check.allowed,
        reason: check.reason,
        missing: check.missing,
    }))
}

#[derive(Debug, Serialize, Deserialize)]
pub struct UserRoleResponse {
    pub user_id: Uuid,
}

#[rocket::get("/api/v1/access/users/by-role/<role>")]
pub async fn users_by_role(
    state: &State<AppState>,
    auth: AccessAuth,
    role: String,
) -> Result<Json<Vec<UserRoleResponse>>, AccessError> {
    let actor = auth.user()?;
    let role = validate_role(&role).map_err(|message| AccessError::ValidationFailed { message })?;
    let users = state.service.list_users_by_role(actor.org_id, role).await?;
    Ok(Json(
        users
            .into_iter()
            .map(|user_id| UserRoleResponse { user_id })
            .collect(),
    ))
}

#[rocket::post("/api/v1/access/seed/default")]
pub async fn seed_default(
    state: &State<AppState>,
    auth: AccessAuth,
) -> Result<Json<RoleAssignmentResponse>, AccessError> {
    let actor = auth.user()?;
    state
        .service
        .seed_default_roles(actor.org_id, actor.user_id, &actor.roles)
        .await?;
    Ok(Json(RoleAssignmentResponse {
        success: true,
        message: "Role default berhasil disemai".to_string(),
    }))
}
