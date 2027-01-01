//! PostgreSQL role repository (repository pattern). Schema is applied
//! idempotently on connect using the embedded migration SQL, then the default
//! role catalog is seeded.

use async_trait::async_trait;
use sqlx::postgres::{PgPool, PgPoolOptions};
use sqlx::Row;
use uuid::Uuid;

use crate::error::AccessError;
use crate::features::access::application::RoleRepository;
use crate::features::access::domain::{default_role_definitions, Role, RoleDefinition};

const SCHEMA_SQL: &str = include_str!("../../../../migrations/0001_create_access_rbac.sql");

pub struct PostgresRoleRepository {
    pool: PgPool,
}

impl PostgresRoleRepository {
    /// Connect to PostgreSQL, apply the RBAC schema, and seed default roles.
    pub async fn connect(url: &str, max_connections: u32) -> Result<Self, AccessError> {
        let pool = PgPoolOptions::new()
            .max_connections(max_connections)
            .connect(url)
            .await
            .map_err(|e| AccessError::StorageError {
                message: format!("connect postgres failed: {e}"),
            })?;
        sqlx::raw_sql(SCHEMA_SQL)
            .execute(&pool)
            .await
            .map_err(|e| AccessError::StorageError {
                message: format!("apply access schema failed: {e}"),
            })?;

        let repo = Self { pool };
        repo.seed_default_roles().await?;
        Ok(repo)
    }

    pub fn pool(&self) -> &PgPool {
        &self.pool
    }
}

fn db_err(context: &str, err: sqlx::Error) -> AccessError {
    AccessError::StorageError {
        message: format!("{context}: {err}"),
    }
}

#[async_trait]
impl RoleRepository for PostgresRoleRepository {
    async fn seed_default_roles(&self) -> Result<(), AccessError> {
        for def in default_role_definitions() {
            sqlx::query(
                "INSERT INTO roles (code, name, permissions) VALUES ($1, $2, $3) \
                 ON CONFLICT (code) DO UPDATE \
                 SET name = EXCLUDED.name, permissions = EXCLUDED.permissions",
            )
            .bind(def.role.as_str())
            .bind(&def.name)
            .bind(&def.permissions)
            .execute(&self.pool)
            .await
            .map_err(|e| db_err("seed default roles", e))?;
        }
        Ok(())
    }

    async fn list_role_definitions(&self) -> Result<Vec<RoleDefinition>, AccessError> {
        let rows = sqlx::query("SELECT code, name, permissions FROM roles ORDER BY code")
            .fetch_all(&self.pool)
            .await
            .map_err(|e| db_err("list role definitions", e))?;

        let mut out = Vec::with_capacity(rows.len());
        for row in rows {
            let code: String = row
                .try_get("code")
                .map_err(|e| db_err("read role code", e))?;
            let role = code
                .parse::<Role>()
                .map_err(|_| AccessError::InternalError {
                    message: format!("role code tidak dikenal di database: {code}"),
                })?;
            let name: String = row
                .try_get("name")
                .map_err(|e| db_err("read role name", e))?;
            let permissions: Vec<String> = row
                .try_get("permissions")
                .map_err(|e| db_err("read role permissions", e))?;
            out.push(RoleDefinition {
                role,
                name,
                permissions,
            });
        }
        Ok(out)
    }

    async fn assign_role(
        &self,
        foundation_id: Uuid,
        user_id: Uuid,
        role: Role,
        assigned_by: Uuid,
    ) -> Result<(), AccessError> {
        sqlx::query(
            "INSERT INTO user_roles (foundation_id, user_id, role, assigned_by, assigned_at) \
             VALUES ($1, $2, $3, $4, now()) \
             ON CONFLICT (foundation_id, user_id, role) DO NOTHING",
        )
        .bind(foundation_id)
        .bind(user_id)
        .bind(role.as_str())
        .bind(assigned_by)
        .execute(&self.pool)
        .await
        .map_err(|e| db_err("assign role", e))?;
        Ok(())
    }

    async fn revoke_role(
        &self,
        foundation_id: Uuid,
        user_id: Uuid,
        role: Role,
        _revoked_by: Uuid,
    ) -> Result<(), AccessError> {
        sqlx::query(
            "DELETE FROM user_roles WHERE foundation_id = $1 AND user_id = $2 AND role = $3",
        )
        .bind(foundation_id)
        .bind(user_id)
        .bind(role.as_str())
        .execute(&self.pool)
        .await
        .map_err(|e| db_err("revoke role", e))?;
        Ok(())
    }

    async fn get_user_roles(
        &self,
        foundation_id: Uuid,
        user_id: Uuid,
    ) -> Result<Vec<Role>, AccessError> {
        let rows = sqlx::query(
            "SELECT role FROM user_roles WHERE foundation_id = $1 AND user_id = $2 ORDER BY role",
        )
        .bind(foundation_id)
        .bind(user_id)
        .fetch_all(&self.pool)
        .await
        .map_err(|e| db_err("get user roles", e))?;

        let mut out = Vec::with_capacity(rows.len());
        for row in rows {
            let code: String = row
                .try_get("role")
                .map_err(|e| db_err("read user role", e))?;
            let role = code
                .parse::<Role>()
                .map_err(|_| AccessError::InternalError {
                    message: format!("role code tidak dikenal di database: {code}"),
                })?;
            out.push(role);
        }
        Ok(out)
    }

    async fn list_users_by_role(
        &self,
        foundation_id: Uuid,
        role: Role,
    ) -> Result<Vec<Uuid>, AccessError> {
        let ids: Vec<Uuid> = sqlx::query_scalar(
            "SELECT user_id FROM user_roles WHERE foundation_id = $1 AND role = $2 ORDER BY user_id",
        )
        .bind(foundation_id)
        .bind(role.as_str())
        .fetch_all(&self.pool)
        .await
        .map_err(|e| db_err("list users by role", e))?;
        Ok(ids)
    }

    async fn count_users_by_role(
        &self,
        foundation_id: Uuid,
        role: Role,
    ) -> Result<usize, AccessError> {
        let count: i64 = sqlx::query_scalar(
            "SELECT COUNT(*) FROM user_roles WHERE foundation_id = $1 AND role = $2",
        )
        .bind(foundation_id)
        .bind(role.as_str())
        .fetch_one(&self.pool)
        .await
        .map_err(|e| db_err("count users by role", e))?;
        Ok(count.max(0) as usize)
    }

    async fn ping(&self) -> Result<(), AccessError> {
        sqlx::query("SELECT 1")
            .execute(&self.pool)
            .await
            .map_err(|e| db_err("postgres ping", e))?;
        Ok(())
    }
}
