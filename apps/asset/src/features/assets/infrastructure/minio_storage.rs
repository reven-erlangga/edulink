//! S3-compatible object storage adapter (MinIO now, AWS S3 later). Both use
//! the same API; only endpoint, region, bucket, path style, and credentials
//! change through configuration and DopBase-injected secrets.

use async_trait::async_trait;
use s3::bucket::Bucket;
use s3::creds::Credentials;
use s3::region::Region;
use s3::BucketConfiguration;
use tokio::sync::Mutex;

use crate::config::StorageConfig;
use crate::features::assets::domain::storage::{ObjectStorage, StorageError};

pub struct MinioStorage {
    bucket: Box<Bucket>,
    bucket_name: String,
    region: Region,
    credentials: Credentials,
    path_style: bool,
    ensure_lock: Mutex<bool>,
}

impl MinioStorage {
    pub fn from_config(cfg: &StorageConfig) -> Result<Self, StorageError> {
        let region = Region::Custom {
            region: cfg.region.clone(),
            endpoint: cfg.endpoint.trim_end_matches('/').to_string(),
        };
        let credentials = Credentials::new(
            Some(&cfg.access_key),
            Some(&cfg.secret_key),
            None,
            None,
            None,
        )
        .map_err(|e| StorageError::Backend(format!("invalid storage credentials: {e}")))?;
        let bucket = build_bucket(&cfg.bucket, &region, &credentials, cfg.path_style)?;
        Ok(Self {
            bucket,
            bucket_name: cfg.bucket.clone(),
            region,
            credentials,
            path_style: cfg.path_style,
            ensure_lock: Mutex::new(false),
        })
    }

    async fn ensure_bucket(&self) -> Result<(), StorageError> {
        let mut ready = self.ensure_lock.lock().await;
        if *ready {
            return Ok(());
        }
        let exists = self
            .bucket
            .exists()
            .await
            .map_err(|e| StorageError::Backend(format!("check bucket failed: {e}")))?;
        if !exists {
            let _ = if self.path_style {
                Bucket::create_with_path_style(
                    &self.bucket_name,
                    self.region.clone(),
                    self.credentials.clone(),
                    BucketConfiguration::default(),
                )
                .await
            } else {
                Bucket::create(
                    &self.bucket_name,
                    self.region.clone(),
                    self.credentials.clone(),
                    BucketConfiguration::default(),
                )
                .await
            }
            .map_err(|e| StorageError::Backend(format!("create bucket failed: {e}")))?;
        }
        *ready = true;
        Ok(())
    }
}

fn build_bucket(
    name: &str,
    region: &Region,
    credentials: &Credentials,
    path_style: bool,
) -> Result<Box<Bucket>, StorageError> {
    let bucket = Bucket::new(name, region.clone(), credentials.clone())
        .map_err(|e| StorageError::Backend(format!("init bucket client failed: {e}")))?;
    Ok(if path_style {
        bucket.with_path_style()
    } else {
        bucket
    })
}

fn s3_error(context: &str, err: impl std::fmt::Display) -> StorageError {
    StorageError::Backend(format!("{context}: {err}"))
}

fn check_status(action: &str, status: u16, body: &[u8]) -> Result<(), StorageError> {
    if (200..300).contains(&status) {
        return Ok(());
    }
    let body = String::from_utf8_lossy(body);
    let snippet: String = body.chars().take(200).collect();
    Err(StorageError::Backend(format!(
        "{action} failed with status {status}: {snippet}"
    )))
}

#[async_trait]
impl ObjectStorage for MinioStorage {
    async fn put(&self, key: &str, bytes: Vec<u8>, content_type: &str) -> Result<(), StorageError> {
        self.ensure_bucket().await?;
        let response = self
            .bucket
            .put_object_with_content_type(key, &bytes, content_type)
            .await
            .map_err(|e| s3_error("put object", e))?;
        check_status("put object", response.status_code(), response.as_slice())
    }

    async fn get(&self, key: &str) -> Result<Vec<u8>, StorageError> {
        self.ensure_bucket().await?;
        let response = self
            .bucket
            .get_object(key)
            .await
            .map_err(|e| s3_error("get object", e))?;
        let status = response.status_code();
        if status == 404 {
            return Err(StorageError::NotFound(key.to_string()));
        }
        check_status("get object", status, response.as_slice())?;
        Ok(response.into_bytes().to_vec())
    }

    async fn delete(&self, key: &str) -> Result<(), StorageError> {
        self.ensure_bucket().await?;
        let response = self
            .bucket
            .delete_object(key)
            .await
            .map_err(|e| s3_error("delete object", e))?;
        check_status("delete object", response.status_code(), response.as_slice())
    }

    async fn health(&self) -> Result<(), StorageError> {
        self.ensure_bucket().await?;
        let exists = self
            .bucket
            .exists()
            .await
            .map_err(|e| s3_error("bucket health check", e))?;
        if !exists {
            return Err(StorageError::Backend(format!(
                "bucket {} does not exist",
                self.bucket_name
            )));
        }
        Ok(())
    }
}
