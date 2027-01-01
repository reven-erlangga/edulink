//! Unit tests for the Access service.
//!
//! Run without a database: domain rules, application use cases with the
//! in-memory repository, and token verifier (HS256 + Hydra introspection).

mod common;

use std::str::FromStr;

use access::auth::TokenVerifier;
use access::error::AccessError;
use access::features::access::application::{
    assign_role, check_permission, list_users_by_role, revoke_role, seed_default_roles,
    RoleRepository,
};
use access::features::access::domain::{
    check_permissions, check_role_permission, default_role_definitions, validate_role,
    PermissionSet, Role,
};
use access::features::access::infrastructure::MemoryRoleRepository;
use serde_json::json;
use uuid::Uuid;

// ---------------------------------------------------------------------------
// Domain
// ---------------------------------------------------------------------------

#[test]
fn test_role_enum_variants() {
    assert_eq!(Role::all().len(), 4);
    assert_eq!(Role::Student.to_string(), "student");
    assert_eq!(Role::Teacher.to_string(), "teacher");
    assert_eq!(Role::Parent.to_string(), "parent");
    assert_eq!(Role::Owner.to_string(), "owner");
}

#[test]
fn test_role_name() {
    assert_eq!(Role::Student.name(), "siswa");
    assert_eq!(Role::Teacher.name(), "guru");
    assert_eq!(Role::Parent.name(), "ortu");
    assert_eq!(Role::Owner.name(), "pemilik");
}

#[test]
fn test_role_all() {
    let all = Role::all();
    assert_eq!(all.len(), 4);
    assert!(all.contains(&Role::Student));
    assert!(all.contains(&Role::Teacher));
    assert!(all.contains(&Role::Parent));
    assert!(all.contains(&Role::Owner));
}

#[test]
fn test_role_parse_case_insensitive_and_indonesian() {
    assert_eq!(Role::from_str("STUDENT").unwrap(), Role::Student);
    assert_eq!(Role::from_str("Teacher").unwrap(), Role::Teacher);
    assert_eq!(Role::from_str("siswa").unwrap(), Role::Student);
    assert_eq!(Role::from_str("guru").unwrap(), Role::Teacher);
    assert_eq!(Role::from_str("ortu").unwrap(), Role::Parent);
    assert_eq!(Role::from_str("pemilik").unwrap(), Role::Owner);
}

#[test]
fn test_permission_set_student() {
    let ps = PermissionSet::student();
    assert_eq!(ps.roles, vec![Role::Student]);
    assert!(ps.actions.contains(&"student.view_own_data".to_string()));
    assert!(ps.actions.contains(&"attendance.view_own".to_string()));
}

#[test]
fn test_permission_set_teacher() {
    let ps = PermissionSet::teacher();
    assert_eq!(ps.roles, vec![Role::Teacher]);
    assert!(ps.actions.contains(&"class.manage".to_string()));
    assert!(ps.actions.contains(&"subject.view".to_string()));
    assert!(ps.actions.contains(&"attendance.take".to_string()));
    assert!(ps.actions.contains(&"material.upload".to_string()));
}

#[test]
fn test_permission_set_parent() {
    let ps = PermissionSet::parent();
    assert_eq!(ps.roles, vec![Role::Parent]);
    assert!(ps.actions.contains(&"student.view_own_data".to_string()));
    assert!(ps.actions.contains(&"attendance.history.view".to_string()));
    assert!(ps.actions.contains(&"school.announcement.view".to_string()));
}

#[test]
fn test_permission_set_owner() {
    let ps = PermissionSet::owner();
    assert_eq!(ps.roles, vec![Role::Owner]);
    assert!(ps.actions.contains(&"role.assign".to_string()));
    assert!(ps.actions.contains(&"role.revoke".to_string()));
    assert!(ps.actions.contains(&"user.manage".to_string()));
    assert!(ps.actions.contains(&"organization.manage".to_string()));
    assert!(ps.actions.contains(&"setting.view".to_string()));
    assert!(ps.actions.contains(&"setting.edit".to_string()));
}

#[test]
fn test_check_role_permission_student() {
    assert!(check_role_permission(
        &Role::Student,
        "student.view_own_data"
    ));
    assert!(check_role_permission(&Role::Student, "attendance.view_own"));
    assert!(!check_role_permission(&Role::Student, "class.manage"));
    assert!(!check_role_permission(&Role::Student, "material.upload"));
}

#[test]
fn test_check_role_permission_teacher() {
    assert!(check_role_permission(&Role::Teacher, "class.manage"));
    assert!(check_role_permission(&Role::Teacher, "subject.view"));
    assert!(check_role_permission(&Role::Teacher, "attendance.take"));
    assert!(check_role_permission(&Role::Teacher, "material.upload"));
    assert!(!check_role_permission(&Role::Teacher, "role.assign"));
    assert!(!check_role_permission(
        &Role::Teacher,
        "organization.manage"
    ));
}

#[test]
fn test_check_role_permission_owner() {
    assert!(check_role_permission(&Role::Owner, "role.assign"));
    assert!(check_role_permission(&Role::Owner, "role.revoke"));
    assert!(check_role_permission(&Role::Owner, "user.manage"));
    assert!(check_role_permission(&Role::Owner, "organization.manage"));
    assert!(check_role_permission(&Role::Owner, "setting.edit"));
}

#[test]
fn test_check_permissions_uses_union_of_roles() {
    let roles = vec![Role::Parent, Role::Teacher];
    assert!(check_permissions(&roles, "attendance.history.view"));
    assert!(check_permissions(&roles, "class.manage"));
    assert!(!check_permissions(&roles, "role.assign"));
    assert!(access::has_permission(&roles, "material.upload"));
}

#[test]
fn test_validate_role() {
    assert_eq!(validate_role("STUDENT").unwrap(), Role::Student);
    assert_eq!(validate_role("TEACHER").unwrap(), Role::Teacher);
    assert_eq!(validate_role("PARENT").unwrap(), Role::Parent);
    assert_eq!(validate_role("OWNER").unwrap(), Role::Owner);

    let result = validate_role("INVALID");
    assert!(result.is_err());
    assert_eq!(result.unwrap_err(), "Role tidak valid: INVALID");
}

#[test]
fn test_default_role_definitions() {
    let defs = default_role_definitions();
    assert_eq!(defs.len(), 4);
    let def = defs.iter().find(|d| d.role == Role::Owner).unwrap();
    assert_eq!(def.name, "pemilik");
    assert!(def.permissions.contains(&"role.assign".to_string()));
    assert_eq!(access::default_roles().len(), 4);
}

// ---------------------------------------------------------------------------
// Application use cases (in-memory repository)
// ---------------------------------------------------------------------------

fn owner_roles() -> Vec<String> {
    vec!["owner".to_string()]
}

#[tokio::test]
async fn test_seed_default_roles_bootstraps_first_owner_from_token() {
    let repo = MemoryRoleRepository::new();
    let foundation = Uuid::new_v4();
    let actor = Uuid::new_v4();

    seed_default_roles(&repo, foundation, actor, &owner_roles())
        .await
        .unwrap();

    let defs = repo.list_role_definitions().await.unwrap();
    assert_eq!(defs.len(), 4);
    let roles = repo.get_user_roles(foundation, actor).await.unwrap();
    assert_eq!(roles, vec![Role::Owner]);
}

#[tokio::test]
async fn test_seed_default_roles_requires_owner_token_on_unseeded_foundation() {
    let repo = MemoryRoleRepository::new();
    let foundation = Uuid::new_v4();
    let actor = Uuid::new_v4();

    let err = seed_default_roles(&repo, foundation, actor, &["teacher".to_string()])
        .await
        .unwrap_err();
    assert!(matches!(err, AccessError::PermissionDenied { .. }));
    assert!(repo
        .get_user_roles(foundation, actor)
        .await
        .unwrap()
        .is_empty());
}

#[tokio::test]
async fn test_seed_default_roles_is_idempotent_and_keeps_existing_owner() {
    let repo = MemoryRoleRepository::new();
    let foundation = Uuid::new_v4();
    let owner = Uuid::new_v4();
    let other = Uuid::new_v4();

    seed_default_roles(&repo, foundation, owner, &owner_roles())
        .await
        .unwrap();
    seed_default_roles(&repo, foundation, other, &["student".to_string()])
        .await
        .unwrap();

    assert_eq!(
        repo.get_user_roles(foundation, owner).await.unwrap(),
        vec![Role::Owner]
    );
    assert!(repo
        .get_user_roles(foundation, other)
        .await
        .unwrap()
        .is_empty());
}

#[tokio::test]
async fn test_owner_assigns_and_revokes_roles() {
    let repo = MemoryRoleRepository::new();
    let foundation = Uuid::new_v4();
    let owner = Uuid::new_v4();
    let user = Uuid::new_v4();
    seed_default_roles(&repo, foundation, owner, &owner_roles())
        .await
        .unwrap();

    assign_role(&repo, foundation, user, Role::Student, owner)
        .await
        .unwrap();
    assert_eq!(
        repo.get_user_roles(foundation, user).await.unwrap(),
        vec![Role::Student]
    );
    assert_eq!(
        list_users_by_role(&repo, foundation, Role::Student)
            .await
            .unwrap(),
        vec![user]
    );

    // Idempotent assign does not duplicate.
    assign_role(&repo, foundation, user, Role::Student, owner)
        .await
        .unwrap();
    assert_eq!(
        repo.count_users_by_role(foundation, Role::Student)
            .await
            .unwrap(),
        1
    );

    revoke_role(&repo, foundation, user, Role::Student, owner)
        .await
        .unwrap();
    assert!(repo
        .get_user_roles(foundation, user)
        .await
        .unwrap()
        .is_empty());
    assert!(list_users_by_role(&repo, foundation, Role::Student)
        .await
        .unwrap()
        .is_empty());
}

#[tokio::test]
async fn test_non_owner_cannot_assign_or_revoke() {
    let repo = MemoryRoleRepository::new();
    let foundation = Uuid::new_v4();
    let owner = Uuid::new_v4();
    let teacher = Uuid::new_v4();
    let target = Uuid::new_v4();
    seed_default_roles(&repo, foundation, owner, &owner_roles())
        .await
        .unwrap();
    assign_role(&repo, foundation, teacher, Role::Teacher, owner)
        .await
        .unwrap();

    let err = assign_role(&repo, foundation, target, Role::Student, teacher)
        .await
        .unwrap_err();
    assert!(matches!(err, AccessError::PermissionDenied { .. }));

    assign_role(&repo, foundation, target, Role::Student, owner)
        .await
        .unwrap();
    let err = revoke_role(&repo, foundation, target, Role::Student, teacher)
        .await
        .unwrap_err();
    assert!(matches!(err, AccessError::PermissionDenied { .. }));

    // Unknown actor (no roles) is also denied.
    let err = assign_role(&repo, foundation, target, Role::Student, Uuid::new_v4())
        .await
        .unwrap_err();
    assert!(matches!(err, AccessError::PermissionDenied { .. }));
}

#[tokio::test]
async fn test_owner_cannot_revoke_own_owner_role() {
    let repo = MemoryRoleRepository::new();
    let foundation = Uuid::new_v4();
    let owner = Uuid::new_v4();
    seed_default_roles(&repo, foundation, owner, &owner_roles())
        .await
        .unwrap();

    let err = revoke_role(&repo, foundation, owner, Role::Owner, owner)
        .await
        .unwrap_err();
    assert!(matches!(err, AccessError::BadRequest { .. }));
    assert_eq!(
        repo.get_user_roles(foundation, owner).await.unwrap(),
        vec![Role::Owner]
    );
}

#[tokio::test]
async fn test_check_permission_for_roles_and_missing_roles() {
    let repo = MemoryRoleRepository::new();
    let foundation = Uuid::new_v4();
    let owner = Uuid::new_v4();
    let teacher = Uuid::new_v4();
    let parent = Uuid::new_v4();
    let nobody = Uuid::new_v4();
    seed_default_roles(&repo, foundation, owner, &owner_roles())
        .await
        .unwrap();
    assign_role(&repo, foundation, teacher, Role::Teacher, owner)
        .await
        .unwrap();
    assign_role(&repo, foundation, parent, Role::Parent, owner)
        .await
        .unwrap();

    let allowed = check_permission(&repo, foundation, teacher, "class.manage")
        .await
        .unwrap();
    assert!(allowed.allowed);
    assert!(allowed.reason.is_none());
    assert!(allowed.missing.is_empty());

    let denied = check_permission(&repo, foundation, teacher, "role.assign")
        .await
        .unwrap();
    assert!(!denied.allowed);
    assert_eq!(denied.missing, vec!["role.assign".to_string()]);

    // Multi-role union: parent + teacher share permissions.
    assign_role(&repo, foundation, parent, Role::Teacher, owner)
        .await
        .unwrap();
    assert!(
        check_permission(&repo, foundation, parent, "class.manage")
            .await
            .unwrap()
            .allowed
    );
    assert!(
        check_permission(&repo, foundation, parent, "attendance.history.view")
            .await
            .unwrap()
            .allowed
    );

    let no_roles = check_permission(&repo, foundation, nobody, "class.manage")
        .await
        .unwrap();
    assert!(!no_roles.allowed);
    assert_eq!(
        no_roles.reason.as_deref(),
        Some("Pengguna belum memiliki role")
    );

    assert!(
        check_permission(&repo, foundation, owner, "anything.at.all")
            .await
            .unwrap()
            .allowed
    );
}

#[tokio::test]
async fn test_foundations_are_isolated() {
    let repo = MemoryRoleRepository::new();
    let foundation_a = Uuid::new_v4();
    let foundation_b = Uuid::new_v4();
    let owner_a = Uuid::new_v4();
    let user = Uuid::new_v4();

    seed_default_roles(&repo, foundation_a, owner_a, &owner_roles())
        .await
        .unwrap();
    assign_role(&repo, foundation_a, user, Role::Student, owner_a)
        .await
        .unwrap();

    assert!(repo
        .get_user_roles(foundation_b, user)
        .await
        .unwrap()
        .is_empty());
    assert!(list_users_by_role(&repo, foundation_b, Role::Student)
        .await
        .unwrap()
        .is_empty());
}

#[tokio::test]
async fn test_memory_repository_assign_and_get() {
    let repo = MemoryRoleRepository::new();
    let foundation = Uuid::new_v4();
    let student = Uuid::new_v4();

    repo.assign_role(foundation, student, Role::Student, student)
        .await
        .unwrap();
    assert_eq!(
        repo.get_user_roles(foundation, student).await.unwrap(),
        vec![Role::Student]
    );
    repo.revoke_role(foundation, student, Role::Student, student)
        .await
        .unwrap();
    assert!(repo
        .get_user_roles(foundation, student)
        .await
        .unwrap()
        .is_empty());
    repo.ping().await.unwrap();
}

// ---------------------------------------------------------------------------
// Token verifier
// ---------------------------------------------------------------------------

#[tokio::test]
async fn test_verify_hs256_token() {
    let cfg = common::test_config();
    let verifier = TokenVerifier::new(&cfg.auth).unwrap();
    let user_id = Uuid::new_v4();
    let org_id = Uuid::new_v4();
    let token = common::token_for(common::TEST_SECRET, user_id, org_id, &["owner", "teacher"]);

    let user = verifier.verify(&token).await.unwrap();
    assert_eq!(user.user_id, user_id);
    assert_eq!(user.org_id, org_id);
    assert_eq!(user.roles, vec!["owner", "teacher"]);
    assert!(user.has_role("owner"));
    assert!(!user.has_role("student"));
}

#[tokio::test]
async fn test_verify_hs256_rejects_expired_token() {
    let cfg = common::test_config();
    let verifier = TokenVerifier::new(&cfg.auth).unwrap();
    let token = common::token_with_exp(
        common::TEST_SECRET,
        Uuid::new_v4(),
        Uuid::new_v4(),
        &["student"],
        -60,
    );
    let err = verifier.verify(&token).await.unwrap_err();
    assert!(
        matches!(err, AccessError::TokenExpired { .. }),
        "got {err:?}"
    );
}

#[tokio::test]
async fn test_verify_hs256_rejects_bad_signature_and_issuer() {
    let cfg = common::test_config();
    let verifier = TokenVerifier::new(&cfg.auth).unwrap();
    let token = common::token_for("wrong-secret", Uuid::new_v4(), Uuid::new_v4(), &["owner"]);
    let err = verifier.verify(&token).await.unwrap_err();
    assert!(matches!(err, AccessError::InvalidToken { .. }));

    let claims = json!({
        "typ": "access",
        "sub": Uuid::new_v4().to_string(),
        "org": Uuid::new_v4().to_string(),
        "iss": "someone-else",
        "exp": common::unix_now() + 300,
    });
    let token = common::sign_hs256(common::TEST_SECRET, &claims);
    let err = verifier.verify(&token).await.unwrap_err();
    assert!(matches!(err, AccessError::InvalidToken { .. }));
}

#[tokio::test]
async fn test_opaque_token_requires_introspection_config() {
    let cfg = common::test_config();
    let verifier = TokenVerifier::new(&cfg.auth).unwrap();
    let err = verifier.verify("opaque-token").await.unwrap_err();
    assert!(matches!(err, AccessError::InvalidToken { .. }));
}

fn hydra_test_config(mock: &common::MockHydra) -> access::config::AuthConfig {
    let mut cfg = common::test_config();
    cfg.auth.hydra_introspection_url = mock.url.clone();
    cfg.auth.hydra_client_id = "edulink-access".to_string();
    cfg.auth.hydra_client_secret = "hydra-secret".to_string();
    cfg.auth.hydra_issuer = "http://localhost:4444/".to_string();
    cfg.auth.hydra_audience = "https://api.edulink.id".to_string();
    cfg.auth
}

#[tokio::test]
async fn test_verify_hydra_token_via_introspection_and_cache() {
    let user_id = Uuid::new_v4();
    let org_id = Uuid::new_v4();
    let mock = common::start_mock_hydra(json!({
        "active": true,
        "sub": user_id.to_string(),
        "exp": common::unix_now() + 300,
        "iss": "http://localhost:4444/",
        "aud": ["https://api.edulink.id"],
        "username": "owner@example.test",
        "session": {
            "org_id": org_id.to_string(),
            "roles": "owner,teacher",
            "name": "Hydra Owner"
        }
    }))
    .await;
    let cfg = hydra_test_config(&mock);
    let verifier = TokenVerifier::new(&cfg).unwrap();

    let user = verifier.verify("opaque-hydra-token").await.unwrap();
    assert_eq!(user.user_id, user_id);
    assert_eq!(user.org_id, org_id);
    assert_eq!(user.email, "owner@example.test");
    assert_eq!(user.name, "Hydra Owner");
    assert_eq!(user.roles, vec!["owner", "teacher"]);

    // Introspection request carries client basic auth and the token form field.
    let auth_header = mock.last_authorization().unwrap_or_default();
    assert!(
        auth_header
            .to_ascii_lowercase()
            .starts_with("authorization: basic "),
        "unexpected auth header: {auth_header}"
    );
    assert!(mock.last_body().contains("token=opaque-hydra-token"));

    // Second verification is served from cache (no extra Hydra call).
    let cached = verifier.verify("opaque-hydra-token").await.unwrap();
    assert_eq!(cached, user);
    assert_eq!(mock.hits(), 1);
}

#[tokio::test]
async fn test_hydra_inactive_or_invalid_token_rejected() {
    let mock = common::start_mock_hydra(json!({ "active": false })).await;
    let cfg = hydra_test_config(&mock);
    let verifier = TokenVerifier::new(&cfg).unwrap();
    let err = verifier.verify("inactive-token").await.unwrap_err();
    assert!(matches!(err, AccessError::InvalidToken { .. }));

    mock.set_response(
        200,
        json!({
            "active": true,
            "sub": Uuid::new_v4().to_string(),
            "exp": common::unix_now() - 10,
        }),
    );
    let err = verifier.verify("expired-token").await.unwrap_err();
    assert!(matches!(err, AccessError::TokenExpired { .. }));

    mock.set_response(
        200,
        json!({
            "active": true,
            "sub": Uuid::new_v4().to_string(),
            "exp": common::unix_now() + 300,
            "iss": "http://evil.example/",
        }),
    );
    let err = verifier.verify("wrong-issuer-token").await.unwrap_err();
    assert!(matches!(err, AccessError::InvalidToken { .. }));
}

#[tokio::test]
async fn test_hydra_introspection_unavailable_is_service_unavailable() {
    let mock = common::start_mock_hydra(json!({})).await;
    mock.set_response(500, json!({ "error": "boom" }));
    let cfg = hydra_test_config(&mock);
    let verifier = TokenVerifier::new(&cfg).unwrap();
    let err = verifier.verify("some-token").await.unwrap_err();
    assert!(matches!(err, AccessError::ServiceUnavailable { .. }));
}
