//! PostgreSQL asset repository (repository pattern). Schema is applied
//! idempotently on connect using the embedded migration SQL.

use async_trait::async_trait;
use sqlx::postgres::{PgPool, PgPoolOptions, PgRow};
use sqlx::{Error as SqlxError, Row};

use crate::features::assets::domain::asset::{Asset, MediaKind, UniqueCode};
use crate::features::assets::domain::repository::{AssetRepository, RepositoryError};

const SCHEMA_SQL: &str = include_str!("../../../../migrations/0001_create_assets.sql");

pub struct PostgresAssetRepository {
    pool: PgPool,
}

impl PostgresAssetRepository {
    pub async fn connect(url: &str, max_connections: u32) -> Result<Self, RepositoryError> {
        let pool = PgPoolOptions::new()
            .max_connections(max_connections)
            .connect(url)
            .await
            .map_err(|e| RepositoryError::Backend(format!("connect postgres failed: {e}")))?;
        sqlx::raw_sql(SCHEMA_SQL)
            .execute(&pool)
            .await
            .map_err(|e| RepositoryError::Backend(format!("apply asset schema failed: {e}")))?;
        Ok(Self { pool })
    }

    pub fn pool(&self) -> &PgPool {
        &self.pool
    }
}

fn map_row(row: &PgRow) -> Result<Asset, RepositoryError> {
    let code_raw: String = row.try_get("code").map_err(map_sqlx)?;
    let code = UniqueCode::parse(&code_raw)
        .ok_or_else(|| RepositoryError::Backend(format!("invalid stored code {code_raw}")))?;
    let kind_raw: String = row.try_get("media_kind").map_err(map_sqlx)?;
    let media_kind = MediaKind::from_db(&kind_raw)
        .ok_or_else(|| RepositoryError::Backend(format!("invalid media_kind {kind_raw}")))?;

    Ok(Asset {
        id: row.try_get("id").map_err(map_sqlx)?,
        code,
        filename: row.try_get("filename").map_err(map_sqlx)?,
        media_kind,
        content_type: row.try_get("content_type").map_err(map_sqlx)?,
        storage_key: row.try_get("storage_key").map_err(map_sqlx)?,
        original_size_bytes: row.try_get("original_size_bytes").map_err(map_sqlx)?,
        size_bytes: row.try_get("size_bytes").map_err(map_sqlx)?,
        width: row.try_get("width").map_err(map_sqlx)?,
        height: row.try_get("height").map_err(map_sqlx)?,
        duration_seconds: row.try_get("duration_seconds").map_err(map_sqlx)?,
        compressed: row.try_get("compressed").map_err(map_sqlx)?,
        created_at: row.try_get("created_at").map_err(map_sqlx)?,
        updated_at: row.try_get("updated_at").map_err(map_sqlx)?,
    })
}

fn map_sqlx(err: SqlxError) -> RepositoryError {
    RepositoryError::Backend(err.to_string())
}

fn map_write_error(err: SqlxError) -> RepositoryError {
    if let SqlxError::Database(db) = &err {
        if db.code().as_deref() == Some("23505") {
            return RepositoryError::Conflict;
        }
    }
    RepositoryError::Backend(err.to_string())
}

#[async_trait]
impl AssetRepository for PostgresAssetRepository {
    async fn insert(&self, asset: &Asset) -> Result<(), RepositoryError> {
        sqlx::query(
            "INSERT INTO assets (
                id, code, filename, media_kind, content_type, storage_key,
                original_size_bytes, size_bytes, width, height, duration_seconds,
                compressed, created_at, updated_at
            ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)",
        )
        .bind(asset.id)
        .bind(asset.code.as_str())
        .bind(&asset.filename)
        .bind(asset.media_kind.as_str())
        .bind(&asset.content_type)
        .bind(&asset.storage_key)
        .bind(asset.original_size_bytes)
        .bind(asset.size_bytes)
        .bind(asset.width)
        .bind(asset.height)
        .bind(asset.duration_seconds)
        .bind(asset.compressed)
        .bind(asset.created_at)
        .bind(asset.updated_at)
        .execute(&self.pool)
        .await
        .map_err(map_write_error)?;
        Ok(())
    }

    async fn find_by_code(&self, code: &str) -> Result<Option<Asset>, RepositoryError> {
        let row = sqlx::query(
            "SELECT id, code, filename, media_kind, content_type, storage_key,
                    original_size_bytes, size_bytes, width, height, duration_seconds,
                    compressed, created_at, updated_at
             FROM assets WHERE code = $1",
        )
        .bind(code)
        .fetch_optional(&self.pool)
        .await
        .map_err(map_sqlx)?;
        row.as_ref().map(map_row).transpose()
    }

    async fn update_compression(&self, asset: &Asset) -> Result<(), RepositoryError> {
        let result = sqlx::query(
            "UPDATE assets
             SET content_type = $2, size_bytes = $3, width = $4, height = $5,
                 duration_seconds = $6, compressed = $7, updated_at = $8
             WHERE code = $1",
        )
        .bind(asset.code.as_str())
        .bind(&asset.content_type)
        .bind(asset.size_bytes)
        .bind(asset.width)
        .bind(asset.height)
        .bind(asset.duration_seconds)
        .bind(asset.compressed)
        .bind(asset.updated_at)
        .execute(&self.pool)
        .await
        .map_err(map_write_error)?;

        if result.rows_affected() == 0 {
            return Err(RepositoryError::Backend(format!(
                "asset {} not found",
                asset.code
            )));
        }
        Ok(())
    }

    async fn ping(&self) -> Result<(), RepositoryError> {
        sqlx::query("SELECT 1")
            .execute(&self.pool)
            .await
            .map_err(map_sqlx)?;
        Ok(())
    }
}
