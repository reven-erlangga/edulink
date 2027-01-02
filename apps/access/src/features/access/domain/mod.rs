//! Domain entities and business rules for RBAC.
//!
//! Roles and permissions are defined here as pure data + validation logic.
//! No database or HTTP dependencies.

use std::str::FromStr;

/// Foundation roles supported by the access service.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, serde::Serialize, serde::Deserialize)]
#[serde(rename_all = "lowercase")]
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

    /// Canonical lowercase role code stored in the database and APIs.
    pub fn as_str(&self) -> &'static str {
        match self {
            Role::Student => "student",
            Role::Teacher => "teacher",
            Role::Parent => "parent",
            Role::Owner => "owner",
        }
    }

    /// All role names as strings (Indonesian display names).
    pub fn names() -> &'static [&'static str] {
        &["siswa", "guru", "ortu", "pemilik"]
    }

    /// Default definition for this role (name + permission list).
    pub fn definition(&self) -> RoleDefinition {
        RoleDefinition {
            role: *self,
            name: self.name().to_string(),
            permissions: role_permissions(self),
        }
    }
}

impl std::fmt::Display for Role {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.write_str(self.as_str())
    }
}

impl FromStr for Role {
    type Err = String;

    fn from_str(s: &str) -> Result<Self, Self::Err> {
        match s.trim().to_lowercase().as_str() {
            "student" | "siswa" => Ok(Role::Student),
            "teacher" | "guru" => Ok(Role::Teacher),
            "parent" | "ortu" => Ok(Role::Parent),
            "owner" | "pemilik" => Ok(Role::Owner),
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

    /// Permission set for a role.
    pub fn for_role(role: Role) -> Self {
        match role {
            Role::Student => Self::student(),
            Role::Teacher => Self::teacher(),
            Role::Parent => Self::parent(),
            Role::Owner => Self::owner(),
        }
    }
}

/// Seeded role definition persisted in the `roles` catalog.
#[derive(Debug, Clone, PartialEq, Eq, serde::Serialize, serde::Deserialize)]
pub struct RoleDefinition {
    pub role: Role,
    pub name: String,
    pub permissions: Vec<String>,
}

/// Result of checking a permission for a user.
#[derive(Debug, Clone, PartialEq, Eq, serde::Serialize, serde::Deserialize)]
pub struct PermissionCheck {
    pub allowed: bool,
    pub reason: Option<String>,
    pub missing: Vec<String>,
}

/// Permission actions granted to a role.
pub fn role_permissions(role: &Role) -> Vec<String> {
    PermissionSet::for_role(*role).actions
}

/// Default role definitions for a new foundation (the seeder payload).
pub fn default_role_definitions() -> Vec<RoleDefinition> {
    Role::all().iter().map(Role::definition).collect()
}

/// Check if a role has a specific permission/action.
pub fn check_role_permission(role: &Role, action: &str) -> bool {
    match role {
        Role::Owner => true, // owner has all permissions
        _ => PermissionSet::for_role(*role)
            .actions
            .iter()
            .any(|a| a == action),
    }
}

/// Check if any of the user's roles grants the action.
pub fn check_permissions(roles: &[Role], action: &str) -> bool {
    roles.iter().any(|role| check_role_permission(role, action))
}

/// Validate that a role string is one of the allowed enum values.
pub fn validate_role(role: &str) -> Result<Role, String> {
    role.parse::<Role>()
        .map_err(|_| format!("Role tidak valid: {}", role))
}
