//! EduLink Access service library: RBAC management for foundations (yayasan).
//!
//! Exposes the Rocket app wiring and the access feature domain so integration
//! tests can instantiate the full stack.
//!
//! # Default roles (seeder)
//!
//! - `student` — can view own data and own attendance
//! - `teacher` — can manage classes, subjects, take attendance, upload materials
//! - `parent` — can view child's data, attendance history, school announcements
//! - `owner` — foundation administrator; full RBAC management and settings
//!
//! # Authentication
//!
//! Bearer tokens are verified against the shared legacy HS256 JWT and, when
//! configured, Ory Hydra token introspection used by the `auth` service. See
//! [`auth::TokenVerifier`].

pub mod auth;
pub mod config;
pub mod error;
pub mod features;

use std::sync::Arc;

use rocket::{Build, Rocket};

use crate::auth::TokenVerifier;
use crate::config::Config;
use crate::features::access::api::{self, AppState};
use crate::features::access::application::{AccessService, RoleRepository};
use crate::features::access::domain::{
    check_permissions, default_role_definitions, Role, RoleDefinition,
};
use crate::features::access::infrastructure::PostgresRoleRepository;

/// Dependencies injected into the Rocket app (the repository port allows
/// in-memory test doubles and PostgreSQL in production/E2E).
pub struct AccessDeps {
    pub repository: Arc<dyn RoleRepository>,
}

/// Default role definitions for new foundations.
pub fn default_roles() -> Vec<RoleDefinition> {
    default_role_definitions()
}

/// Check whether any of the given roles grants the action.
pub fn has_permission(roles: &[Role], action: &str) -> bool {
    check_permissions(roles, action)
}

/// Build the Rocket HTTP instance from config and an already-constructed
/// repository.
pub fn build_rocket(cfg: &Config, deps: AccessDeps) -> anyhow::Result<Rocket<Build>> {
    let verifier = TokenVerifier::new(&cfg.auth)?;
    let service = Arc::new(AccessService::new(deps.repository));
    let addr = cfg.socket_addr()?;
    let figment = rocket::Config::figment()
        .merge(("address", addr.ip().to_string()))
        .merge(("port", addr.port()));

    let rocket = rocket::custom(figment)
        .manage(Arc::new(verifier))
        .manage(AppState {
            service,
            auth: cfg.auth.clone(),
        })
        .mount(
            "/",
            rocket::routes![
                api::health,
                api::list_roles,
                api::default_roles,
                api::assign_role,
                api::revoke_role,
                api::check_permission,
                api::users_by_role,
                api::seed_default,
            ],
        )
        .register(
            "/",
            rocket::catchers![
                crate::error::not_found,
                crate::error::unprocessable,
                crate::error::internal,
            ],
        );
    Ok(rocket)
}

/// Production wiring: connect PostgreSQL (schema + default role seed), then
/// build the Rocket HTTP instance.
pub async fn build_from_config(cfg: &Config) -> anyhow::Result<Rocket<Build>> {
    let repository: Arc<dyn RoleRepository> = Arc::new(
        PostgresRoleRepository::connect(&cfg.database.url, cfg.database.max_connections).await?,
    );
    build_rocket(cfg, AccessDeps { repository })
}
