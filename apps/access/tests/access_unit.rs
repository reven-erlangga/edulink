//! Unit tests for the Access service.
//!
//! These tests run without a database (in-memory only).
//! They test: role domain logic, permission checks, validation, and seeder behavior.

use std::convert::Infallible;
use uuid::Uuid;
use features::access::domain::{Role, PermissionSet, check_role_permission, validate_role};
use features::access::application::{assign_role, revoke_role, check_permission, list_users_by_role, seed_default_roles};
use features::access::infrastructure::MemoryRoleRepository;

#[test]
fn test_role_enum_variants() {
    // All four roles should be constructible
    let student = Role::Student;
    let teacher = Role::Teacher;
    let parent = Role::Parent;
    let owner = Role::Owner;

    assert_eq!(student, Role::Student);
    assert_eq!(teacher, Role::Teacher);
    assert_eq!(parent, Role::Parent);
    assert_eq!(owner, Role::Owner);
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
    // Student can view own data
    assert!(check_role_permission(&Role::Student, "student.view_own_data"));
    // Student can view own attendance
    assert!(check_role_permission(&Role::Student, "attendance.view_own"));
    // Student cannot manage classes
    assert!(!check_role_permission(&Role::Student, "class.manage"));
    // Student cannot upload materials
    assert!(!check_role_permission(&Role::Student, "material.upload"));
}

#[test]
fn test_check_role_permission_teacher() {
    assert!(check_role_permission(&Role::Teacher, "class.manage"));
    assert!(check_role_permission(&Role::Teacher, "subject.view"));
    assert!(check_role_permission(&Role::Teacher, "attendance.take"));
    assert!(check_role_permission(&Role::Teacher, "material.upload"));
    assert!(!check_role_permission(&Role::Teacher, "role.assign"));
    assert!(!check_role_permission(&Role::Teacher, "organization.manage"));
}

#[test]
fn test_check_role_permission_owner() {
    // Owner has all permissions
    assert!(check_role_permission(&Role::Owner, "role.assign"));
    assert!(check_role_permission(&Role::Owner, "role.revoke"));
    assert!(check_role_permission(&Role::Owner, "user.manage"));
    assert!(check_role_permission(&Role::Owner, "organization.manage"));
    assert!(check_role_permission(&Role::Owner, "setting.edit"));
}

#[test]
fn test_validate_role() {
    assert_eq!(validate_role("STUDENT").unwrap(), Role::Student);
    assert_eq!(validate_role("TEACHER").unwrap(), Role::Teacher);
    assert_eq!(validate_role("PARENT").unwrap(), Role::Parent);
    assert_eq!(validate_role("OWNER").unwrap(), Role::Owner);

    // Invalid role should fail
    let result = validate_role("INVALID");
    assert!(result.is_err());
    assert_eq!(result.unwrap_err(), "Role tidak valid: INVALID");
}

#[test]
async fn test_memory_repository_assign_and_get() {
    let repo = MemoryRoleRepository::new();
    let student_id = Uuid::new_v4();

    // Assign student role
    repo.assign_role(student_id, Role::Student, student_id).await.unwrap();

    // Get user role
    let role = repo.get_user_role(student_id).await.unwrap();
    assert_eq!(role, Some(Role::Student));

    // Revoke role
    repo.revoke_role(student_id, Role::Student, student_id).await.unwrap();
    let role_after = repo.get_user_role(student_id).await.unwrap();
    assert_eq!(role_after, None);
}

#[test]
async fn test_memory_repository_list_users_by_role() {
    let repo = MemoryRoleRepository::new();
    let student1 = Uuid::new_v4();
    let student2 = Uuid::new_v4();

    repo.assign_role(student1, Role::Student, student1).await.unwrap();
    repo.assign_role(student2, Role::Student, student1).await.unwrap();

    let users = repo.list_users_by_role(Role::Student).await.unwrap();
    assert_eq!(users.len(), 2);
    assert!(users.contains(&student1));
    assert!(users.contains(&student2));
}

#[test]
async fn test_memory_repository_count_users_by_role() {
    let repo = MemoryRoleRepository::new();
    let s1 = Uuid::new_v4();
    let s2 = Uuid::new_v4();

    repo.assign_role(s1, Role::Student, s1).await.unwrap();
    repo.assign_role(s2, Role::Student, s1).await.unwrap();

    let count = repo.count_users_by_role(Role::Student).await.unwrap();
    assert_eq!(count, 2);
}

#[test]
async fn test_seed_default_roles_memory() {
    let repo = MemoryRoleRepository::new();

    // Seed should work (no existing roles check)
    let result = seed_default_roles(&repo, uuid::Uuid::nil()).await;
    assert!(result.is_ok());

    // Check that roles were assigned
    let owner_count = repo.count_users_by_role(Role::Owner).await.unwrap();
    let teacher_count = repo.count_users_by_role(Role::Teacher).await.unwrap();
    let parent_count = repo.count_users_by_role(Role::Parent).await.unwrap();
    let student_count = repo.count_users_by_role(Role::Student).await.unwrap();

    // Each should have at least 1 user
    assert!(owner_count >= 1, "Owner count: {}", owner_count);
    assert!(teacher_count >= 1, "Teacher count: {}", teacher_count);
    assert!(parent_count >= 1, "Parent count: {}", parent_count);
    assert!(student_count >= 1, "Student count: {}", student_count);
}