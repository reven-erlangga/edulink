//! Repository port for asset metadata (repository pattern).

use async_trait::async_trait;

use super::asset::Asset;

#[derive(Debug, thiserror::Error)]
pub enum RepositoryError {
    #[error("asset code already exists")]
    Conflict,
    #[error("repository backend error: {0}")]
    Backend(String),
}

#[async_trait]
pub trait AssetRepository: Send + Sync {
    async fn insert(&self, asset: &Asset) -> Result<(), RepositoryError>;
    async fn find_by_code(&self, code: &str) -> Result<Option<Asset>, RepositoryError>;
    async fn update_compression(&self, asset: &Asset) -> Result<(), RepositoryError>;
    async fn ping(&self) -> Result<(), RepositoryError>;
}
