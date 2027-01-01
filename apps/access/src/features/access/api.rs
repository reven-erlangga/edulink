//! API endpoints for RBAC management.
//!
//! Rocket routes, guards, and state for the Access service.
//!
//! ## Routes (all under `/api/v1/access`)
//!
//! - `GET /roles` — list all roles and their permission summaries
//! - `GET /roles/default` — get default role configuration for new foundations
//! - `POST /roles/assign` — assign a role to a user
//! - `POST /roles/revoke` — revoke a role from a user
//! - `GET /permissions/check` — check if a user has a specific permission
//! - `GET /users/by-role/{role}` — list users with a specific role
//! - `POST /seed/default` — seed default roles for a new foundation

use rocket::response::status;
use rocket::serde::json::{Json, serde::Json as JsonSerde};
use uuid::Uuid;

use crate::features::access::application::{assign_role, revoke_role, check_permission, list_users_by_role, seed_default_roles};
use crate::features::access::error::AccessError;
use crate::features::access::domain::Role;
use crate::features::access::infrastructure::PostgresRoleRepository;
use crate::config::AppConfig;

/// Rocket state (configured at app build time).
pub struct AppState {
    pub db_pool: deadpool_postgres::Pool,
    pub jwt_secret: String,
    pub jwt_issuer: String,
    pub frontend_url: String,
    pub use_memory_store: bool,
}

/// Rocket stage: wire routes and guards
pub fn stage(rocket: rocket::Rocket<rocket::Build>) -> rocket::Rocket<rocket::Build> {
    rocket
        .mount("/api/v1/access", routes![
            list_roles,
            default_roles_config,
            assign_role_endpoint,
            revoke_role_endpoint,
            check_permission_endpoint,
            users_by_role,
            seed_default,
        ])
        .attach(jwt_auth_guard)
}

/// Rocket guard: validates JWT and extracts user_id from the token.
#[rocket::async_together]
async fn jwt_auth_guard(
    rocket: rocket::Request,
) -> Result<Uuid, rocket::async::Error> {
    // Placeholder JWT auth guard - in production would validate the JWT token
    // and extract the user_id from the claims.
    // For now, return a mock user_id.
    let user_id_str = "00000000-0000-0000-0000-000000000001";
    user_id_str.parse::<Uuid>()
        .map_err(|e| rocket::async::Error::from(rocket::http::Status::BAD_REQUEST))
}

#[rocket::get("/roles")]
async fn list_roles(state: rocket::State<AppState>) -> Json<Vec<RoleApiResponse>> {
    let roles = Role::all().iter().map(|r| RoleApiResponse {
        role: r.clone(),
        name: r.name().to_string(),
        // permissions summary - simplified for now
        permissions: "basic".to_string(),
    }).collect();

    Json(roles)
}

#[rocket::get("/roles/default")]
async fn default_roles_config() -> Json<DefaultRoleConfig> {
    Json(DefaultRoleConfig {
        student: PermissionSet::student(),
        teacher: PermissionSet::teacher(),
        parent: PermissionSet::parent(),
        owner: PermissionSet::owner(),
    })
}

#[rocket::post("/roles/assign", data = "<assign_req>")]
async fn assign_role_endpoint(
    state: rocket::State<AppState>,
    assign_req: Json<AssignRoleRequest>,
) -> Result<Json<AssignRoleResponse>, status::Custom<Json<ErrorResponse>>> {
    let repo = PostgresRoleRepository::new(state.db_pool.clone());

    let result = assign_role(&repo, assign_req.user_id, assign_req.role, assign_req.actor).await;

    match result {
        Ok(()) => {
            let resp = AssignRoleResponse {
                success: true,
                message: "Role berhasil ditugaskan".to_string(),
            };
            Ok(Json(resp))
        }
        Err(e) => Err(status::Custom::default(
            Json(ErrorResponse {
                error: e.to_string(),
            }),
            e.status(),
        )),
    }
}

#[rocket::post("/roles/revoke", data = "<revoke_req>")]
async fn revoke_role_endpoint(
    state: rocket::State<AppState>,
    revoke_req: Json<RevokeRoleRequest>,
) -> Result<Json<RevokeRoleResponse>, status::Custom<Json<ErrorResponse>>> {
    let repo = PostgresRoleRepository::new(state.db_pool.clone());

    let result = revoke_role(&repo, revoke_req.user_id, revoke_req.role, revoke_req.actor).await;

    match result {
        Ok(()) => {
            let resp = RevokeRoleResponse {
                success: true,
                message: "Role berhasil dibatalkan".to_string(),
            };
            Ok(Json(resp))
        }
        Err(e) => Err(status::Custom::default(
            Json(ErrorResponse {
                error: e.to_string(),
            }),
            e.status(),
        )),
    }
}

#[rocket::get("/permissions/check?<user_id>&<action>")]
async fn check_permission_endpoint(
    state: rocket::State<AppState>,
    user_id: Uuid,
    action: String,
) -> Json<PermissionCheckResponse> {
    let repo = PostgresRoleRepository::new(state.db_pool.clone());

    let result = check_permission(&repo, user_id, &action).await;

    match result {
        Ok(check) => Json(PermissionCheckResponse {
            allowed: check.allowed,
            reason: check.reason,
            missing: check.missing,
        }),
        Err(e) => Json(PermissionCheckResponse {
            allowed: false,
            reason: Some(e.to_string()),
            missing: vec![],
        }),
    }
}

#[rocket::get("/users/by-role/<role>")]
async fn users_by_role(
    state: rocket::State<AppState>,
    role: String,
) -> Result<Json<Vec<UuidApiResponse>>, status::Custom<Json<ErrorResponse>>> {
    let valid_role = role.parse::<Role>()
        .map_err(|_| status::Custom::default(
            Json(ErrorResponse {
                error: "Role tidak valid".to_string(),
            }),
            rocket::http::Status::BAD_REQUEST,
        ))?;

    let repo = PostgresRoleRepository::new(state.db_pool.clone());
    let users = list_users_by_role(&repo, valid_role).await
        .map_err(|e| status::Custom::default(
            Json(ErrorResponse { error: e.to_string() }),
            e.status(),
        ))?;

    let resp = users.into_iter().map(|uid| UuidApiResponse { user_id: uid }).collect();
    Ok(Json(resp))
}

/// Seed default roles for a new foundation.
#[rocket::post("/seed/default")]
async fn seed_default(
    state: rocket::State<AppState>,
) -> Result<Json<SeedDefaultResponse>, status::Custom<Json<ErrorResponse>>> {
    let repo = PostgresRoleRepository::new(state.db_pool.clone());

    let result = seed_default_roles(&repo, uuid::Uuid::nil()).await;

    match result {
        Ok(()) => {
            let resp = SeedDefaultResponse {
                success: true,
                message: "Role default berhasil disedotak".to_string(),
            };
            Ok(Json(resp))
        }
        Err(e) => Err(status::Custom::default(
            Json(ErrorResponse {
                error: e.to_string(),
            }),
            e.status(),
        )),
    }
}

// API response models

#[derive(rocket::serde::Serialize)]
struct RoleApiResponse {
    role: Role,
    name: String,
    permissions: String,
}

#[derive(rocket::serde::Serialize)]
struct DefaultRoleConfig {
    student: crate::features::access::domain::PermissionSet,
    teacher: crate::features::access::domain::PermissionSet,
    parent: crate::features::access::domain::PermissionSet,
    owner: crate::features::access::domain::PermissionSet,
}

#[derive(rocket::serde::Deserialize)]
struct AssignRoleRequest {
    user_id: Uuid,
    role: String,
    actor: Uuid,
}

#[derive(rocket::serde::Serialize)]
struct AssignRoleResponse {
    success: bool,
    message: String,
}

#[derive(rocket::serde::Deserialize)]
struct RevokeRoleRequest {
    user_id: Uuid,
    role: String,
    actor: Uuid,
}

#[derive(rocket::serde::Serialize)]
struct RevokeRoleResponse {
    success: bool,
    message: String,
}

#[derive(rocket::serde::Serialize)]
struct PermissionCheckResponse {
    allowed: bool,
    reason: Option<String>,
    missing: Vec<String>,
}

#[derive(rocket::serde::Serialize)]
struct UuidApiResponse {
    user_id: Uuid,
}

#[derive(rocket::serde::Serialize)]
struct ErrorResponse {
    error: String,
}

#[derive(rocket::serde::Serialize)]
struct SeedDefaultResponse {
    success: bool,
    message: String,
}