//! Infrastructure: PostgreSQL and Memory repositories for role/user persistence.

use std::sync::Arc;
use sqlx::PgPool;
use std::fmt::format
use uuid::Uuid;
use crate::error::AccessError;
use crate::features::access::domain::Role;

/// PostgreSQL implementation of the RoleRepository trait.
#[derive(Debug)]
pub struct PostgresRoleRepository {
    pool: deadpool_postgres::Pool,
}

impl PostgresRoleRepository {
    pub fn new(pool: deadpool_postgres::Pool) -> Self {
        PostgresRoleRepository { pool }
    }
}

impl crate::features::access::application::RoleRepository for PostgresRoleRepository {
    async fn assign_role(&self, user_id: Uuid, role: Role, assigned_by: Uuid) -> Result<(), AccessError> {
        let pool = self.pool.get().await.map_err(|_| {
            AccessError::ServiceUnavailable { message: "Tidak dapat mendapatkan koneksi DB".to_string() }
        })?;

        sqlx::query(
            "INSERT INTO user_roles (user_id, role, foundation_id, assigned_at) VALUES ($1, $2, $3, now()) \
             ON CONFLICT (user_id, role) DO NOTHING",
        )
        .bind(user_id.to_string())
        .bind(format!("{:?}", role))
        .bind(assigned_by.to_string())
        .execute(&pool)
        .await
        .map_err(|e| {
            AccessError::InternalError { message: format!("Gagal menyimpan role: {}", e) }
        })?;

        Ok(())
    }

    async fn revoke_role(&self, user_id: Uuid, role: Role, revoked_by: Uuid) -> Result<(), AccessError> {
        let pool = self.pool.get().await.map_err(|_| {
            AccessError::ServiceUnavailable { message: "Tidak dapat mendapatkan koneksi DB".to_string() }
        })?;

        sqlx::query(
            "DELETE FROM user_roles WHERE user_id = $1 AND role = $2",
        )
        .bind(user_id.to_string())
        .bind(format!("{:?}", role))
        .execute(&pool)
        .await
        .map_err(|e| {
            AccessError::InternalError { message: format!("Gagal menghapus role: {}", e) }
        })?;

        Ok(())
    }

    async fn get_user_role(&self, user_id: Uuid) -> Result<Option<Role>, AccessError> {
        let pool = self.pool.get().await.map_err(|_| {
            AccessError::ServiceUnavailable { message: "Tidak dapat mendapatkan koneksi DB".to_string() }
        })?;

        let row = sqlx::query_as!(
            RoleRow,
            "SELECT role FROM user_roles WHERE user_id = $1 LIMIT 1",
            user_id.to_string()
        )
        .fetch_optional(&pool)
        .await
        .map_err(|e| {
            AccessError::InternalError { message: format!("Gagal membaca role: {}", e) }
        })?;

        Ok(row.map(|r| r.into()))
    }

    async fn list_users_by_role(&self, role: Role) -> Result<Vec<Uuid>, AccessError> {
        let pool = self.pool.get().await.map_err(|_| {
            AccessError::ServiceUnavailable { message: "Tidak dapat mendapatkan koneksi DB".to_string() }
        })?;

        let rows = sqlx::query!(
            "SELECT user_id FROM user_roles WHERE role = $1",
            role.to_string()
        )
        .fetch_all(&pool)
        .await
        .map_err(|e| {
            AccessError::InternalError { message: format!("Gagal listing users by role: {}", e) }
        })?;

        let ids: Result<Vec<Uuid>, _> = rows.iter().map(|r| Uuid::parse_str(r.user_id)).collect();
        ids.map_err(|e| AccessError::InternalError { message: format!("Gagal parse user IDs: {}", e) })
    }

    async fn count_users_by_role(&self, role: Role) -> Result<usize, AccessError> {
        let pool = self.pool.get().await.map_err(|_| {
            AccessError::ServiceUnavailable { message: "Tidak dapat mendapatkan koneksi DB".to_string() }
        })?;

        let (count,): (i64,) = sqlx::query_as(
            "SELECT COUNT(*) FROM user_roles WHERE role = $1",
        )
        .bind(format!("{:?}", role))
        .fetch_one(&pool)
        .await
        .map_err(|e| {
            AccessError::InternalError { message: format!("Gagal counting users by role: {}", e) }
        })?;

        Ok(count as usize)
    }
}

/// Row struct for sqlx query_as macro.
#[derive(sqlx::FromRow, Debug)]
struct RoleRow {
    role: String,
}

/// Memory implementation for testing (in-memory only, not persistent).
#[derive(Debug)]
pub struct MemoryRoleRepository {
    /// role -> Vec<user_id>
    store: tokio::sync::RwLock<std::collections::HashMap<Role, Vec<Uuid>>>,
}

impl MemoryRoleRepository {
    pub fn new() -> Self {
        MemoryRoleRepository {
            store: tokio::sync::RwLock::new(std::collections::HashMap::new()),
        }
    }
}

impl crate::features::access::application::RoleRepository for MemoryRoleRepository {
    async fn assign_role(&self, user_id: Uuid, role: Role, _assigned_by: Uuid) -> Result<(), AccessError> {
        let mut store = self.store.write().await;
        let users = store.entry(role).or_insert_with(Vec::new);
        if !users.contains(&user_id) {
            users.push(user_id);
        }
        Ok(())
    }

    async fn revoke_role(&self, user_id: Uuid, role: Role, _revoked_by: Uuid) -> Result<(), AccessError> {
        let mut store = self.store.write().await;
        if let Some(users) = store.get_mut(&role) {
            users.retain(|id| *id != user_id);
            if users.is_empty() {
                store.remove(&role);
            }
        }
        Ok(())
    }

    async fn get_user_role(&self, user_id: Uuid) -> Result<Option<Role>, AccessError> {
        let store = self.store.read().await;
        for (role, ids) in store.iter() {
            if ids.contains(&user_id) {
                return Ok(Some(role.clone()));
            }
        }
        Ok(None)
    }

    async fn list_users_by_role(&self, role: Role) -> Result<Vec<Uuid>, AccessError> {
        let store = self.store.read().await;
        let users = store.get(&role).cloned().unwrap_or_default();
        Ok(users)
    }

    async fn count_users_by_role(&self, role: Role) -> Result<usize, AccessError> {
        let store = self.store.read().await;
        let users = store.get(&role).cloned().unwrap_or_default();
        Ok(users.len())
    }
}