//! Domain entities and business rules for RBAC.
//!
//! Roles and permissions are defined here as pure data + validation logic.
//! No database or HTTP dependencies.

use std::str::FromStr;

/// Indonesian foundation roles.
#[derive(Debug, Clone, PartialEq, Eq, Hash, sqlx::Type, serde::Serialize, serde::Deserialize)]
#[sqlx(type_name = "role_enum", renames = "student = 'STUDENT', teacher = 'TEACHER', parent = 'PARENT', owner = 'OWNER")]
pub enum Role {
    Student,
    Teacher,
    Parent,
    Owner,
}

impl Role {
    /// All default roles for a new foundation seeder.
    pub fn all() -> &'static [Self] {
        &[Role::Student, Role::Teacher, Role::Parent, Role::Owner]
    }

    /// Human-readable name (Indonesian).
    pub fn name(&self) -> &'static str {
        match self {
            Role::Student => "siswa",
            Role::Teacher => "guru",
            Role::Parent => "ortu",
            Role::Owner => "pemilik",
        }
    }

    /// All role names as strings.
    pub fn names() -> &'static [&'static str] {
        &["siswa", "guru", "ortu", "pemilik"]
    }
}

impl FromStr for Role {
    type Err = String;

    fn from_str(s: &str) -> Result<Self, Self::Err> {
        match s {
            "STUDENT" | "siswa" => Ok(Role::Student),
            "TEACHER" | "guru" => Ok(Role::Teacher),
            "PARENT" | "ortu" => Ok(Role::Parent),
            "OWNER" | "pemilik" => Ok(Role::Owner),
            _ => Err(format!("Role tidak valid: {}", s)),
        }
    }
}

/// Permission set associated with a role.
#[derive(Debug, Clone, PartialEq, Eq, serde::Serialize, serde::Deserialize)]
pub struct PermissionSet {
    pub roles: Vec<Role>,
    pub actions: Vec<String>,
}

impl PermissionSet {
    /// Default permission set for a student.
    pub fn student() -> Self {
        PermissionSet {
            roles: vec![Role::Student],
            actions: vec![
                "student.view_own_data".to_string(),
                "attendance.view_own".to_string(),
            ],
        }
    }

    /// Default permission set for a teacher.
    pub fn teacher() -> Self {
        PermissionSet {
            roles: vec![Role::Teacher],
            actions: vec![
                "class.manage".to_string(),
                "subject.view".to_string(),
                "attendance.take".to_string(),
                "material.upload".to_string(),
            ],
        }
    }

    /// Default permission set for a parent.
    pub fn parent() -> Self {
        PermissionSet {
            roles: vec![Role::Parent],
            actions: vec![
                "student.view_own_data".to_string(),
                "attendance.history.view".to_string(),
                "school.announcement.view".to_string(),
            ],
        }
    }

    /// Default permission set for an owner (full access).
    pub fn owner() -> Self {
        PermissionSet {
            roles: vec![Role::Owner],
            actions: vec![
                "role.assign".to_string(),
                "role.revoke".to_string(),
                "user.manage".to_string(),
                "organization.manage".to_string(),
                "setting.view".to_string(),
                "setting.edit".to_string(),
            ],
        }
    }
}

/// Check if a role has a specific permission/action.
pub fn check_role_permission(role: &Role, action: &str) -> bool {
    let has = match role {
        Role::Student => [
            "student.view_own_data",
            "attendance.view_own",
        ]
        .contains(&action),
        Role::Teacher => [
            "class.manage",
            "subject.view",
            "attendance.take",
            "material.upload",
        ]
        .contains(&action),
        Role::Parent => [
            "student.view_own_data",
            "attendance.history.view",
            "school.announcement.view",
        ]
        .contains(&action),
        Role::Owner => true, // owner has all permissions
    };
    has
}

/// Validate that a role string is one of the allowed enum values.
pub fn validate_role(role: &str) -> Result<Role, String> {
    role.parse::<Role>()
        .map_err(|_| format!("Role tidak valid: {}", role))
}
