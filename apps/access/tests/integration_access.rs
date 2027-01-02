//! End-to-end test against a real PostgreSQL database.
//!
//! Run with:
//!   ACCESS_E2E=1 cargo test --test e2e_access -- --nocapture
//!
//! Environment overrides:
//!   ACCESS_E2E_DATABASE_URL (default postgres://access:access@127.0.0.1:5444/edulink_access)
//!
//! Without `ACCESS_E2E=1` the test skips, so `cargo test` stays hermetic.

mod common;

use std::net::TcpListener;
use std::time::Duration;

use access::config::Config;
use reqwest::StatusCode;
use serde_json::{json, Value};
use uuid::Uuid;

fn env_or(key: &str, default: &str) -> String {
    std::env::var(key).unwrap_or_else(|_| default.to_string())
}

fn free_port() -> u16 {
    let listener = TcpListener::bind("127.0.0.1:0").unwrap();
    listener.local_addr().unwrap().port()
}

fn integration_config() -> Config {
    let mut cfg = Config::default();
    cfg.server.http_addr = format!("127.0.0.1:{}", free_port());
    cfg.database.url = env_or(
        "ACCESS_E2E_DATABASE_URL",
        "postgres://access:access@127.0.0.1:5444/edulink_access",
    );
    cfg.database.max_connections = 5;
    cfg.auth.jwt_secret = "e2e-access-jwt-secret".to_string();
    cfg.auth.jwt_issuer = "edulink".to_string();
    cfg.auth.hydra_introspection_url = String::new();
    cfg
}

async fn wait_ready(client: &reqwest::Client, base: &str) {
    for _ in 0..100 {
        if let Ok(resp) = client.get(format!("{base}/healthz")).send().await {
            if resp.status().is_success() {
                return;
            }
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    panic!("access service did not become ready at {base}");
}

async fn json_body(resp: reqwest::Response) -> Value {
    resp.json().await.unwrap_or(Value::Null)
}

#[tokio::test]
async fn integration_rbac_flow_through_postgres() {
    if std::env::var("ACCESS_E2E").as_deref() != Ok("1") {
        eprintln!("skipping e2e test: set ACCESS_E2E=1 with PostgreSQL running");
        return;
    }

    let cfg = integration_config();
    let base = format!("http://{}", cfg.server.http_addr);
    let rocket = access::build_from_config(&cfg)
        .await
        .expect("build service against real PostgreSQL");
    let server = tokio::spawn(async move {
        let _ = rocket.launch().await;
    });

    let http = reqwest::Client::builder()
        .timeout(Duration::from_secs(15))
        .build()
        .unwrap();
    wait_ready(&http, &base).await;

    let pool = sqlx::postgres::PgPoolOptions::new()
        .max_connections(2)
        .connect(&cfg.database.url)
        .await
        .expect("connect postgres for assertions");

    let foundation = Uuid::new_v4();
    let owner = Uuid::new_v4();
    let student = Uuid::new_v4();
    let teacher = Uuid::new_v4();
    let owner_token = common::token_for(&cfg.auth.jwt_secret, owner, foundation, &["owner"]);
    let student_token = common::token_for(&cfg.auth.jwt_secret, student, foundation, &["student"]);
    let teacher_token = common::token_for(&cfg.auth.jwt_secret, teacher, foundation, &["teacher"]);

    // 1. Unauthenticated request is rejected.
    let resp = http
        .get(format!("{base}/api/v1/access/roles"))
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), StatusCode::UNAUTHORIZED);

    // 2. Default role catalog is seeded on connect and returned to the owner.
    let resp = http
        .get(format!("{base}/api/v1/access/roles"))
        .bearer_auth(&owner_token)
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), StatusCode::OK);
    let roles = json_body(resp).await;
    assert_eq!(roles.as_array().unwrap().len(), 4);

    let role_rows: Vec<(String,)> = sqlx::query_as("SELECT code FROM roles ORDER BY code")
        .fetch_all(&pool)
        .await
        .unwrap();
    let codes: Vec<String> = role_rows.into_iter().map(|(c,)| c).collect();
    assert_eq!(codes, vec!["owner", "parent", "student", "teacher"]);

    // 3. Seed endpoint bootstraps the first owner for the foundation.
    let resp = http
        .post(format!("{base}/api/v1/access/seed/default"))
        .bearer_auth(&owner_token)
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), StatusCode::OK);

    // 4. Owner assigns the student role; the row is persisted in PostgreSQL.
    let resp = http
        .post(format!("{base}/api/v1/access/roles/assign"))
        .bearer_auth(&owner_token)
        .json(&json!({ "user_id": student, "role": "student" }))
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), StatusCode::OK);

    let assigned: i64 = sqlx::query_scalar(
        "SELECT COUNT(*) FROM user_roles WHERE foundation_id = $1 AND user_id = $2 AND role = 'student'",
    )
    .bind(foundation)
    .bind(student)
    .fetch_one(&pool)
    .await
    .unwrap();
    assert_eq!(assigned, 1);

    // 5. Permission checks reflect the stored assignment.
    let resp = http
        .get(format!(
            "{base}/api/v1/access/permissions/check?user_id={student}&action=student.view_own_data"
        ))
        .bearer_auth(&owner_token)
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), StatusCode::OK);
    let check = json_body(resp).await;
    assert_eq!(check["allowed"], true);

    let resp = http
        .get(format!(
            "{base}/api/v1/access/permissions/check?user_id={student}&action=class.manage"
        ))
        .bearer_auth(&owner_token)
        .send()
        .await
        .unwrap();
    let check = json_body(resp).await;
    assert_eq!(check["allowed"], false);

    // 6. Users by role and student token.
    let resp = http
        .get(format!("{base}/api/v1/access/users/by-role/student"))
        .bearer_auth(&owner_token)
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), StatusCode::OK);
    let users = json_body(resp).await;
    assert_eq!(users[0]["user_id"], student.to_string());

    // The student's token is authenticated but lacks role.assign.
    let resp = http
        .post(format!("{base}/api/v1/access/roles/assign"))
        .bearer_auth(&student_token)
        .json(&json!({ "user_id": teacher, "role": "student" }))
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), StatusCode::FORBIDDEN);

    // 7. Owner assigns teacher role; teacher still cannot assign roles.
    let resp = http
        .post(format!("{base}/api/v1/access/roles/assign"))
        .bearer_auth(&owner_token)
        .json(&json!({ "user_id": teacher, "role": "teacher" }))
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), StatusCode::OK);
    let resp = http
        .post(format!("{base}/api/v1/access/roles/assign"))
        .bearer_auth(&teacher_token)
        .json(&json!({ "user_id": student, "role": "student" }))
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), StatusCode::FORBIDDEN);

    // 8. Revoke removes the stored row.
    let resp = http
        .post(format!("{base}/api/v1/access/roles/revoke"))
        .bearer_auth(&owner_token)
        .json(&json!({ "user_id": student, "role": "student" }))
        .send()
        .await
        .unwrap();
    assert_eq!(resp.status(), StatusCode::OK);

    let remaining: i64 = sqlx::query_scalar(
        "SELECT COUNT(*) FROM user_roles WHERE foundation_id = $1 AND user_id = $2 AND role = 'student'",
    )
    .bind(foundation)
    .bind(student)
    .fetch_one(&pool)
    .await
    .unwrap();
    assert_eq!(remaining, 0);

    // Cleanup test rows for the ephemeral foundation.
    sqlx::query("DELETE FROM user_roles WHERE foundation_id = $1")
        .bind(foundation)
        .execute(&pool)
        .await
        .unwrap();

    server.abort();
}
