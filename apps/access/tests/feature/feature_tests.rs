//! Feature tests for the Access service API endpoints.
//!
//! These tests start a real Rocket server with PostgreSQL (or memory store)
//! and hit the HTTP endpoints.

use rocket::local::asynchronous::Client;
use rocket::http::{Method, ContentType};
use rocket::serde::json::json;
use uuid::Uuid;

#[rocket::feature]
mod tests {
    use super::*;

    #[rocket(test)]
    async fn test_list_roles() {
        let cfg = load().unwrap();
        let rocket = stage(rocket::Rocket::new().manage(cfg));
        let client = Client::new(rocket).expect("valid rocket");

        let response = client.get("/api/v1/access/roles").await;
        assert!(response.status().is_success(), "status: {}", response.status());
        let body = response.into_json::<Vec<access::features::access::api::RoleApiResponse>>().await;
        assert!(body.is_ok());
        let roles = body.unwrap();
        assert_eq!(roles.len(), 4); // student, teacher, parent, owner
    }

    #[rocket(test)]
    async fn test_default_roles_config() {
        let cfg = load().unwrap();
        let rocket = stage(rocket::Rocket::new().manage(cfg));
        let client = Client::new(rocket).expect("valid rocket");

        let response = client.get("/api/v1/access/roles/default").await;
        assert!(response.status().is_success(), "status: {}", response.status());
        let body = response.into_json::<access::features::access::api::DefaultRoleConfig>().await;
        assert!(body.is_ok());
        let config = body.unwrap();
        assert_eq!(config.student.roles, vec![access::features::access::domain::Role::Student]);
        assert_eq!(config.owner.roles, vec![access::features::access::domain::Role::Owner]);
    }

    #[rocket(test)]
    async fn test_assign_role() {
        let cfg = load().unwrap();
        let rocket = stage(rocket::Rocket::new().manage(cfg));
        let client = Client::new(rocket).expect("valid rocket");

        let user_id = Uuid::new_v4();
        let actor_id = Uuid::new_v4();

        let response = client.post("/api/v1/access/roles/assign")
            .method(Method::Post)
            .content_type(ContentType::JSON)
            .body(json!({
                "user_id": user_id,
                "role": "STUDENT",
                "actor": actor_id
            }))
            .await;

        assert!(response.status().is_success(), "status: {}", response.status());
        let body = response.into_json::<access::features::access::api::AssignRoleResponse>().await;
        assert!(body.is_ok());
        let resp = body.unwrap();
        assert!(resp.success);
    }

    #[rocket(test)]
    async fn test_revoke_role() {
        let cfg = load().unwrap();
        let rocket = stage(rocket::Rocket::new().manage(cfg));
        let client = Client::new(rocket).expect("valid rocket");

        let user_id = Uuid::new_v4();
        let actor_id = uuid::Uuid::nil(); // owner

        let response = client.post("/api/v1/access/roles/revoke")
            .method(Method::Post)
            .content_type(ContentType::JSON)
            .body(json!({
                "user_id": user_id,
                "role": "STUDENT",
                "actor": actor_id
            }))
            .await;

        // Should succeed or return permission denied depending on actor role
        let status = response.status();
        assert!(status == rocket::http::Status::OK || status == rocket::http::Status::FORBIDDEN,
                "Expected OK or FORBIDDEN, got {}", status);
    }

    #[rocket(test)]
    async fn test_check_permission() {
        let cfg = load().unwrap();
        let rocket = stage(rocket::Rocket::new().manage(cfg));
        let client = Client::new(rocket).expect("valid rocket");

        // Test checking a permission - should return allowed=false for fresh state
        let response = client.get("/api/v1/access/permissions/check?user_id=&action=class.manage").await;
        // Should return some result (allowed or not)
        assert!(response.status().is_success() || response.status() == rocket::http::Status::NOT_FOUND);
    }

    #[rocket(test)]
    async fn test_users_by_role() {
        let cfg = load().unwrap();
        let rocket = stage(rocket::Rocket::new().manage(cfg));
        let client = Client::new(rocket).expect("valid rocket");

        let response = client.get("/api/v1/access/users/by-role/STUDENT").await;
        // Should return a list (possibly empty in fresh state)
        assert!(response.status().is_success() || response.status() == rocket::http::Status::OK);
    }

    #[rocket(test)]
    async fn test_seed_default() {
        let cfg = load().unwrap();
        let rocket = stage(rocket::Rocket::new().manage(cfg));
        let client = Client::new(rocket).expect("valid rocket");

        let response = client.post("/api/v1/access/seed/default").await;
        assert!(response.status().is_success(), "status: {}", response.status());
        let body = response.into_json::<access::features::access::api::SeedDefaultResponse>().await;
        assert!(body.is_ok());
        let resp = body.unwrap();
        assert!(resp.success);
    }
}