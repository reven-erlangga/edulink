//! In-memory repository used by unit and feature tests.

use std::collections::HashMap;

use async_trait::async_trait;
use tokio::sync::RwLock;
use uuid::Uuid;

use crate::error::AccessError;
use crate::features::access::application::RoleRepository;
use crate::features::access::domain::{default_role_definitions, Role, RoleDefinition};

#[derive(Debug, Default)]
struct MemoryState {
    roles: Vec<RoleDefinition>,
    /// foundation_id -> role -> user ids
    assignments: HashMap<Uuid, HashMap<Role, Vec<Uuid>>>,
}

pub struct MemoryRoleRepository {
    state: RwLock<MemoryState>,
}

impl MemoryRoleRepository {
    /// Empty repository (role catalog not seeded yet).
    pub fn new() -> Self {
        Self {
            state: RwLock::new(MemoryState::default()),
        }
    }

    /// Repository with the default role catalog already seeded.
    pub fn seeded() -> Self {
        Self {
            state: RwLock::new(MemoryState {
                roles: default_role_definitions(),
                assignments: HashMap::new(),
            }),
        }
    }
}

impl Default for MemoryRoleRepository {
    fn default() -> Self {
        Self::new()
    }
}

#[async_trait]
impl RoleRepository for MemoryRoleRepository {
    async fn seed_default_roles(&self) -> Result<(), AccessError> {
        let mut state = self.state.write().await;
        state.roles = default_role_definitions();
        Ok(())
    }

    async fn list_role_definitions(&self) -> Result<Vec<RoleDefinition>, AccessError> {
        let state = self.state.read().await;
        Ok(state.roles.clone())
    }

    async fn assign_role(
        &self,
        foundation_id: Uuid,
        user_id: Uuid,
        role: Role,
        _assigned_by: Uuid,
    ) -> Result<(), AccessError> {
        let mut state = self.state.write().await;
        let users = state
            .assignments
            .entry(foundation_id)
            .or_default()
            .entry(role)
            .or_default();
        if !users.contains(&user_id) {
            users.push(user_id);
            users.sort();
        }
        Ok(())
    }

    async fn revoke_role(
        &self,
        foundation_id: Uuid,
        user_id: Uuid,
        role: Role,
        _revoked_by: Uuid,
    ) -> Result<(), AccessError> {
        let mut state = self.state.write().await;
        if let Some(by_role) = state.assignments.get_mut(&foundation_id) {
            if let Some(users) = by_role.get_mut(&role) {
                users.retain(|id| *id != user_id);
                if users.is_empty() {
                    by_role.remove(&role);
                }
            }
            if by_role.is_empty() {
                state.assignments.remove(&foundation_id);
            }
        }
        Ok(())
    }

    async fn get_user_roles(
        &self,
        foundation_id: Uuid,
        user_id: Uuid,
    ) -> Result<Vec<Role>, AccessError> {
        let state = self.state.read().await;
        let mut roles: Vec<Role> = state
            .assignments
            .get(&foundation_id)
            .map(|by_role| {
                by_role
                    .iter()
                    .filter(|(_, users)| users.contains(&user_id))
                    .map(|(role, _)| *role)
                    .collect()
            })
            .unwrap_or_default();
        roles.sort_by_key(|role| role.as_str());
        Ok(roles)
    }

    async fn list_users_by_role(
        &self,
        foundation_id: Uuid,
        role: Role,
    ) -> Result<Vec<Uuid>, AccessError> {
        let state = self.state.read().await;
        let mut users = state
            .assignments
            .get(&foundation_id)
            .and_then(|by_role| by_role.get(&role))
            .cloned()
            .unwrap_or_default();
        users.sort();
        Ok(users)
    }

    async fn count_users_by_role(
        &self,
        foundation_id: Uuid,
        role: Role,
    ) -> Result<usize, AccessError> {
        let state = self.state.read().await;
        let count = state
            .assignments
            .get(&foundation_id)
            .and_then(|by_role| by_role.get(&role))
            .map(Vec::len)
            .unwrap_or(0);
        Ok(count)
    }

    async fn ping(&self) -> Result<(), AccessError> {
        Ok(())
    }
}
