//! Asset application service: orchestrates upload, lookup by unique code,
//! content streaming, and compression through ports (repository, storage,
//! compressor registry).

use std::sync::Arc;

use chrono::Utc;

use crate::error::AppError;
use crate::features::assets::application::compressor::{
    CompressionInput, CompressionPolicy, CompressionRegistry,
};
use crate::features::assets::domain::asset::{Asset, MediaKind, UniqueCode};
use crate::features::assets::domain::repository::{AssetRepository, RepositoryError};
use crate::features::assets::domain::storage::ObjectStorage;

const CODE_RETRY_LIMIT: usize = 5;

pub struct UploadAssetInput {
    pub filename: String,
    pub content_type: String,
    pub bytes: Vec<u8>,
    pub compress: bool,
}

pub struct AssetService {
    repo: Arc<dyn AssetRepository>,
    storage: Arc<dyn ObjectStorage>,
    compression: Arc<CompressionRegistry>,
    policy: CompressionPolicy,
    max_upload_bytes: usize,
}

impl AssetService {
    pub fn new(
        repo: Arc<dyn AssetRepository>,
        storage: Arc<dyn ObjectStorage>,
        compression: Arc<CompressionRegistry>,
        policy: CompressionPolicy,
        max_upload_bytes: usize,
    ) -> Self {
        Self {
            repo,
            storage,
            compression,
            policy,
            max_upload_bytes,
        }
    }

    pub async fn upload(&self, input: UploadAssetInput) -> Result<Asset, AppError> {
        let filename = sanitize_filename(&input.filename);
        if input.bytes.is_empty() {
            return Err(AppError::Validation("file is empty".into()));
        }
        if input.bytes.len() > self.max_upload_bytes {
            return Err(AppError::Validation(format!(
                "file exceeds maximum size of {} bytes",
                self.max_upload_bytes
            )));
        }
        let content_type = normalize_content_type(&input.content_type);
        let media_kind = MediaKind::detect(&content_type, &filename);

        let original_size = input.bytes.len();
        let mut payload = input.bytes;
        let mut final_content_type = content_type;
        let mut width = None;
        let mut height = None;
        let mut duration_seconds = None;
        let mut compressed = false;

        if input.compress {
            if !self.compression.supports(media_kind) {
                return Err(AppError::NotCompressible(format!(
                    "{:?} assets cannot be compressed",
                    media_kind
                )));
            }
            let out = self
                .compression
                .compress(
                    media_kind,
                    CompressionInput {
                        bytes: payload,
                        content_type: final_content_type,
                        filename: filename.clone(),
                    },
                    &self.policy,
                )
                .await?;
            payload = out.bytes;
            final_content_type = out.content_type;
            width = out.width.map(|v| v as i32);
            height = out.height.map(|v| v as i32);
            duration_seconds = out.duration_seconds;
            compressed = true;
        }

        let size_bytes = payload.len() as i64;

        for _ in 0..CODE_RETRY_LIMIT {
            let code = UniqueCode::generate();
            let storage_key = storage_key_for(&code);
            self.storage
                .put(&storage_key, payload.clone(), &final_content_type)
                .await?;

            let mut asset = Asset::new(
                code,
                filename.clone(),
                media_kind,
                final_content_type.clone(),
                storage_key.clone(),
                original_size as i64,
                size_bytes,
            );
            asset.width = width;
            asset.height = height;
            asset.duration_seconds = duration_seconds;
            asset.compressed = compressed;

            match self.repo.insert(&asset).await {
                Ok(()) => return Ok(asset),
                Err(RepositoryError::Conflict) => {
                    let _ = self.storage.delete(&storage_key).await;
                    continue;
                }
                Err(err) => {
                    let _ = self.storage.delete(&storage_key).await;
                    return Err(err.into());
                }
            }
        }
        Err(AppError::Internal(
            "failed to generate a unique asset code".into(),
        ))
    }

    pub async fn get(&self, raw_code: &str) -> Result<Asset, AppError> {
        let code = UniqueCode::parse(raw_code).ok_or(AppError::NotFound)?;
        self.repo
            .find_by_code(code.as_str())
            .await?
            .ok_or(AppError::NotFound)
    }

    pub async fn get_content(&self, raw_code: &str) -> Result<(Asset, Vec<u8>), AppError> {
        let asset = self.get(raw_code).await?;
        let bytes = self.storage.get(&asset.storage_key).await?;
        Ok((asset, bytes))
    }

    pub async fn compress(&self, raw_code: &str) -> Result<Asset, AppError> {
        let mut asset = self.get(raw_code).await?;
        if asset.media_kind == MediaKind::Other || !self.compression.supports(asset.media_kind) {
            return Err(AppError::NotCompressible(format!(
                "{:?} assets cannot be compressed",
                asset.media_kind
            )));
        }
        let original = self.storage.get(&asset.storage_key).await?;
        let out = self
            .compression
            .compress(
                asset.media_kind,
                CompressionInput {
                    bytes: original,
                    content_type: asset.content_type.clone(),
                    filename: asset.filename.clone(),
                },
                &self.policy,
            )
            .await?;

        if out.bytes.is_empty() {
            return Err(AppError::Compression(
                "compressor produced empty output".into(),
            ));
        }

        self.storage
            .put(&asset.storage_key, out.bytes.clone(), &out.content_type)
            .await?;

        asset.content_type = out.content_type;
        asset.size_bytes = out.bytes.len() as i64;
        asset.width = out.width.map(|v| v as i32);
        asset.height = out.height.map(|v| v as i32);
        asset.duration_seconds = out.duration_seconds;
        asset.compressed = true;
        asset.updated_at = Utc::now();

        self.repo.update_compression(&asset).await?;
        Ok(asset)
    }

    pub async fn health(&self) -> Result<(), AppError> {
        self.repo
            .ping()
            .await
            .map_err(|e| AppError::Unavailable(format!("database: {e}")))?;
        self.storage
            .health()
            .await
            .map_err(|e| AppError::Unavailable(format!("storage: {e}")))?;
        Ok(())
    }
}

fn storage_key_for(code: &UniqueCode) -> String {
    format!("assets/{}", code.as_str())
}

fn normalize_content_type(raw: &str) -> String {
    let base = raw.split(';').next().unwrap_or("").trim().to_lowercase();
    if base.is_empty() {
        "application/octet-stream".to_string()
    } else {
        base
    }
}

/// Strip path separators/control characters from uploaded file names.
fn sanitize_filename(raw: &str) -> String {
    let base = raw.rsplit(['/', '\\']).next().unwrap_or("").trim();
    let cleaned: String = base
        .chars()
        .filter(|c| !c.is_control() && *c != '"')
        .collect();
    let cleaned = cleaned.trim().to_string();
    if cleaned.is_empty() {
        "untitled".to_string()
    } else {
        cleaned.chars().take(200).collect()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn normalizes_content_type_and_filename() {
        assert_eq!(
            normalize_content_type(" Image/JPEG; charset=x "),
            "image/jpeg"
        );
        assert_eq!(normalize_content_type(""), "application/octet-stream");
        assert_eq!(sanitize_filename("../../etc/passwd"), "passwd");
        assert_eq!(sanitize_filename("lapor\"an.png"), "laporan.png");
        assert_eq!(sanitize_filename("   "), "untitled");
    }
}
