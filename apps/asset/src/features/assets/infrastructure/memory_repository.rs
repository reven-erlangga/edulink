//! In-memory asset repository used by unit/feature tests and local dev with
//! `provider = memory`.

use std::collections::HashMap;
use std::sync::RwLock;

use async_trait::async_trait;

use crate::features::assets::domain::asset::Asset;
use crate::features::assets::domain::repository::{AssetRepository, RepositoryError};

#[derive(Default)]
pub struct MemoryAssetRepository {
    assets: RwLock<HashMap<String, Asset>>,
}

impl MemoryAssetRepository {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn len(&self) -> usize {
        self.assets.read().unwrap().len()
    }

    pub fn is_empty(&self) -> bool {
        self.len() == 0
    }
}

#[async_trait]
impl AssetRepository for MemoryAssetRepository {
    async fn insert(&self, asset: &Asset) -> Result<(), RepositoryError> {
        let mut guard = self.assets.write().unwrap();
        if guard.contains_key(asset.code.as_str()) {
            return Err(RepositoryError::Conflict);
        }
        guard.insert(asset.code.as_str().to_string(), asset.clone());
        Ok(())
    }

    async fn find_by_code(&self, code: &str) -> Result<Option<Asset>, RepositoryError> {
        Ok(self.assets.read().unwrap().get(code).cloned())
    }

    async fn update_compression(&self, asset: &Asset) -> Result<(), RepositoryError> {
        let mut guard = self.assets.write().unwrap();
        if !guard.contains_key(asset.code.as_str()) {
            return Err(RepositoryError::Backend(format!(
                "asset {} not found",
                asset.code
            )));
        }
        guard.insert(asset.code.as_str().to_string(), asset.clone());
        Ok(())
    }

    async fn ping(&self) -> Result<(), RepositoryError> {
        Ok(())
    }
}
