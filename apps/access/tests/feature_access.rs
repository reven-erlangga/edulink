//! Feature tests: full Rocket HTTP stack with the in-memory repository,
//! exercising authentication (HS256 + Hydra introspection), seeding, role
//! assignment/revocation, and permission checks.

mod common;

use std::sync::Arc;

use access::build_rocket;
use access::features::access::infrastructure::MemoryRoleRepository;
use access::AccessDeps;
use rocket::http::{ContentType, Header, Status};
use rocket::local::asynchronous::Client;
use serde_json::{json, Value};
use uuid::Uuid;

async fn test_client() -> (Client, Arc<MemoryRoleRepository>) {
    let cfg = common::test_config();
    let repo = Arc::new(MemoryRoleRepository::new());
    let rocket = build_rocket(
        &cfg,
        AccessDeps {
            repository: repo.clone(),
        },
    )
    .expect("build rocket");
    let client = Client::tracked(rocket).await.expect("valid rocket");
    (client, repo)
}

fn bearer(token: &str) -> Header<'static> {
    Header::new("Authorization", format!("Bearer {token}"))
}

async fn body_json(response: rocket::local::asynchronous::LocalResponse<'_>) -> Value {
    response.into_json::<Value>().await.unwrap_or(Value::Null)
}

#[tokio::test]
async fn healthz_reports_ok() {
    let (client, _) = test_client().await;
    let response = client.get("/healthz").dispatch().await;
    assert_eq!(response.status(), Status::Ok);
    let body = body_json(response).await;
    assert_eq!(body["status"], "ok");
}

#[tokio::test]
async fn access_routes_require_valid_bearer_token() {
    let (client, _) = test_client().await;

    let response = client.get("/api/v1/access/roles").dispatch().await;
    assert_eq!(response.status(), Status::Unauthorized);
    let body = body_json(response).await;
    assert_eq!(body["error"]["code"], "TOKEN_INVALID");

    let response = client
        .get("/api/v1/access/roles")
        .header(bearer("not-a-token"))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Unauthorized);

    let forged = common::token_for("wrong-secret", Uuid::new_v4(), Uuid::new_v4(), &["owner"]);
    let response = client
        .get("/api/v1/access/roles")
        .header(bearer(&forged))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Unauthorized);

    let expired = common::token_with_exp(
        common::TEST_SECRET,
        Uuid::new_v4(),
        Uuid::new_v4(),
        &["owner"],
        -60,
    );
    let response = client
        .get("/api/v1/access/roles")
        .header(bearer(&expired))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Unauthorized);
    let body = body_json(response).await;
    assert_eq!(body["error"]["code"], "TOKEN_EXPIRED");
}

#[tokio::test]
async fn seed_default_roles_then_list_roles_and_defaults() {
    let (client, repo) = test_client().await;
    let owner = Uuid::new_v4();
    let foundation = Uuid::new_v4();
    let token = common::owner_token(owner, foundation);

    // Before seeding the catalog is empty.
    let response = client
        .get("/api/v1/access/roles")
        .header(bearer(&token))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    assert_eq!(body_json(response).await.as_array().unwrap().len(), 0);

    let response = client
        .post("/api/v1/access/seed/default")
        .header(bearer(&token))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    let body = body_json(response).await;
    assert_eq!(body["success"], true);

    let response = client
        .get("/api/v1/access/roles")
        .header(bearer(&token))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    let roles = body_json(response).await;
    let codes: Vec<&str> = roles
        .as_array()
        .unwrap()
        .iter()
        .map(|r| r["role"].as_str().unwrap())
        .collect();
    assert_eq!(codes.len(), 4);
    assert!(codes.contains(&"student"));
    assert!(codes.contains(&"teacher"));
    assert!(codes.contains(&"parent"));
    assert!(codes.contains(&"owner"));

    let response = client
        .get("/api/v1/access/roles/default")
        .header(bearer(&token))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    let defaults = body_json(response).await;
    assert_eq!(defaults.as_array().unwrap().len(), 4);
    let owner_def = defaults
        .as_array()
        .unwrap()
        .iter()
        .find(|r| r["role"] == "owner")
        .unwrap();
    assert!(owner_def["permissions"]
        .as_array()
        .unwrap()
        .contains(&json!("role.assign")));

    // First owner is bootstrapped from the token role claim.
    use access::features::access::application::RoleRepository;
    let roles = repo.get_user_roles(foundation, owner).await.unwrap();
    assert!(roles.contains(&access::features::access::domain::Role::Owner));
}

#[tokio::test]
async fn owner_assigns_revokes_and_checks_permissions() {
    let (client, repo) = test_client().await;
    let owner = Uuid::new_v4();
    let foundation = Uuid::new_v4();
    let student = Uuid::new_v4();
    let token = common::owner_token(owner, foundation);

    let response = client
        .post("/api/v1/access/seed/default")
        .header(bearer(&token))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);

    // Assign student role.
    let response = client
        .post("/api/v1/access/roles/assign")
        .header(ContentType::JSON)
        .header(bearer(&token))
        .body(json!({ "user_id": student, "role": "student" }).to_string())
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    let body = body_json(response).await;
    assert_eq!(body["success"], true);

    use access::features::access::application::RoleRepository;
    assert_eq!(
        repo.get_user_roles(foundation, student).await.unwrap(),
        vec![access::features::access::domain::Role::Student]
    );

    // List users by role.
    let response = client
        .get("/api/v1/access/users/by-role/student")
        .header(bearer(&token))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    let users = body_json(response).await;
    assert_eq!(users.as_array().unwrap().len(), 1);
    assert_eq!(users[0]["user_id"], student.to_string());

    // Check permissions: allowed action.
    let response = client
        .get(format!(
            "/api/v1/access/permissions/check?user_id={student}&action=student.view_own_data"
        ))
        .header(bearer(&token))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    let check = body_json(response).await;
    assert_eq!(check["allowed"], true);
    assert_eq!(check["missing"].as_array().unwrap().len(), 0);

    // Check permissions: denied action.
    let response = client
        .get(format!(
            "/api/v1/access/permissions/check?user_id={student}&action=class.manage"
        ))
        .header(bearer(&token))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    let check = body_json(response).await;
    assert_eq!(check["allowed"], false);
    assert_eq!(check["missing"], json!(["class.manage"]));

    // Invalid role input and invalid user id.
    let response = client
        .post("/api/v1/access/roles/assign")
        .header(ContentType::JSON)
        .header(bearer(&token))
        .body(json!({ "user_id": student, "role": "wizard" }).to_string())
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::BadRequest);
    let body = body_json(response).await;
    assert_eq!(body["error"]["code"], "VALIDATION_FAILED");

    let response = client
        .get("/api/v1/access/permissions/check?user_id=not-a-uuid&action=class.manage")
        .header(bearer(&token))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::BadRequest);

    let response = client
        .get("/api/v1/access/users/by-role/wizard")
        .header(bearer(&token))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::BadRequest);

    // Revoke student role.
    let response = client
        .post("/api/v1/access/roles/revoke")
        .header(ContentType::JSON)
        .header(bearer(&token))
        .body(json!({ "user_id": student, "role": "student" }).to_string())
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    assert!(repo
        .get_user_roles(foundation, student)
        .await
        .unwrap()
        .is_empty());

    let response = client
        .get("/api/v1/access/users/by-role/student")
        .header(bearer(&token))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    assert_eq!(body_json(response).await.as_array().unwrap().len(), 0);
}

#[tokio::test]
async fn non_owner_is_denied_and_owner_cannot_revoke_self() {
    let (client, _) = test_client().await;
    let owner = Uuid::new_v4();
    let foundation = Uuid::new_v4();
    let teacher = Uuid::new_v4();
    let target = Uuid::new_v4();
    let owner_tok = common::owner_token(owner, foundation);
    let teacher_tok = common::teacher_token(teacher, foundation);

    let response = client
        .post("/api/v1/access/seed/default")
        .header(bearer(&owner_tok))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);

    // Owner assigns teacher role to the teacher user.
    let response = client
        .post("/api/v1/access/roles/assign")
        .header(ContentType::JSON)
        .header(bearer(&owner_tok))
        .body(json!({ "user_id": teacher, "role": "teacher" }).to_string())
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);

    // Teacher token cannot assign or revoke roles.
    let response = client
        .post("/api/v1/access/roles/assign")
        .header(ContentType::JSON)
        .header(bearer(&teacher_tok))
        .body(json!({ "user_id": target, "role": "student" }).to_string())
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Forbidden);
    assert_eq!(
        body_json(response).await["error"]["code"],
        "PERMISSION_DENIED"
    );

    let response = client
        .post("/api/v1/access/roles/revoke")
        .header(ContentType::JSON)
        .header(bearer(&teacher_tok))
        .body(json!({ "user_id": teacher, "role": "teacher" }).to_string())
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Forbidden);

    // Owner cannot revoke own owner role.
    let response = client
        .post("/api/v1/access/roles/revoke")
        .header(ContentType::JSON)
        .header(bearer(&owner_tok))
        .body(json!({ "user_id": owner, "role": "owner" }).to_string())
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::BadRequest);
    assert_eq!(body_json(response).await["error"]["code"], "BAD_REQUEST");

    // Teacher cannot bootstrap a fresh foundation as owner.
    let fresh_foundation = Uuid::new_v4();
    let teacher_fresh = common::teacher_token(teacher, fresh_foundation);
    let response = client
        .post("/api/v1/access/seed/default")
        .header(bearer(&teacher_fresh))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Forbidden);
}

#[tokio::test]
async fn hydra_opaque_token_is_verified_via_introspection() {
    let user_id = Uuid::new_v4();
    let org_id = Uuid::new_v4();
    let mock = common::start_mock_hydra(json!({
        "active": true,
        "sub": user_id.to_string(),
        "exp": common::unix_now() + 300,
        "iss": "http://localhost:4444/",
        "aud": ["https://api.edulink.id"],
        "username": "owner@example.test",
        "session": { "org_id": org_id.to_string(), "roles": "owner" }
    }))
    .await;

    let mut cfg = common::test_config();
    cfg.auth.hydra_introspection_url = mock.url.clone();
    cfg.auth.hydra_client_id = "edulink-access".to_string();
    cfg.auth.hydra_client_secret = "hydra-secret".to_string();
    cfg.auth.hydra_issuer = "http://localhost:4444/".to_string();
    cfg.auth.hydra_audience = "https://api.edulink.id".to_string();

    let repo = Arc::new(MemoryRoleRepository::new());
    let rocket = build_rocket(
        &cfg,
        AccessDeps {
            repository: repo.clone(),
        },
    )
    .unwrap();
    let client = Client::tracked(rocket).await.unwrap();

    // Password grant returns an opaque Hydra access token (not a JWT).
    let response = client
        .post("/api/v1/access/seed/default")
        .header(bearer("opaque-hydra-access-token"))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Ok);
    assert_eq!(body_json(response).await["success"], true);
    assert_eq!(mock.hits(), 1);

    // The Hydra session org/role claims were used to bootstrap the owner.
    use access::features::access::application::RoleRepository;
    assert_eq!(
        repo.get_user_roles(org_id, user_id).await.unwrap(),
        vec![access::features::access::domain::Role::Owner]
    );

    // Inactive introspection result is rejected with 401.
    mock.set_response(200, json!({ "active": false }));
    let response = client
        .get("/api/v1/access/roles")
        .header(bearer("another-opaque-token"))
        .dispatch()
        .await;
    assert_eq!(response.status(), Status::Unauthorized);
    assert_eq!(body_json(response).await["error"]["code"], "TOKEN_INVALID");
}
