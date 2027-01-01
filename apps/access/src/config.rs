//! Configuration for the Access service.
//!
//! Reads from `configs/config.yaml` with `ACCESS_*` env overrides.

use serde::{Deserialize, Serialize};
use std::fs;
use std::path::Path;

/// Top-level config section for the access service.
#[derive(Debug, Deserialize, Serialize, Clone)]
pub struct AccessConfig {
    /// JWT secret for signing tokens (fallback to env ACCESS_JWT_SECRET)
    pub jwt_secret: String,
    /// JWT issuer claim value
    pub jwt_issuer: String,
    /// Frontend URL for redirect/callback paths
    pub frontend_url: String,
    /// PostgreSQL DSN for the access database
    pub database_url: String,
    /// Storage driver: memory, fs, or s3
    pub storage_driver: String,
    /// Directory for fs driver (required when storage_driver = "fs")
    pub storage_dir: String,
    /// MinIO/S3 endpoint (when storage_driver = "s3")
    pub s3_endpoint: Option<String>,
    /// MinIO/S3 access key (when storage_driver = "s3")
    pub s3_access_key: Option<String>,
    /// MinIO/S3 secret key (when storage_driver = "s3")
    pub s3_secret_key: Option<String>,
    /// MinIO/S3 region (when storage_driver = "s3")
    pub s3_region: Option<String>,
    /// MinIO/S3 bucket (when storage_driver = "s3")
    pub s3_bucket: Option<String>,
    /// Minimum password length
    pub password_min_length: usize,
    /// Maximum password length
    pub password_max_length: usize,
}

/// Load access config from YAML file with env overrides.
pub fn load() -> Result<AccessConfig, String> {
    // Try to load from configs/config.yaml
    let yaml_path = Path::new("configs/config.yaml");

    let config_str = if yaml_path.exists() {
        fs::read_to_string(yaml_path).map_err(|e| format!("Gagal membaca config.yaml: {}", e))?
    } else {
        String::new()
    };

    // Parse YAML
    let config = if config_str.trim().is_empty() {
        // Use defaults / env overrides
        AccessConfig {
            jwt_secret: std::env::var("ACCESS_JWT_SECRET")
                .unwrap_or_else(|_| "dev-access-jwt-secret-change-me".to_string()),
            jwt_issuer: std::env::var("ACCESS_JWT_ISSUER").unwrap_or_else(|_| "edulink".to_string()),
            frontend_url: std::env::var("ACCESS_FRONTEND_URL").unwrap_or_else(|_| "http://localhost:4321".to_string()),
            database_url: std::env::var("ACCESS_DATABASE_URL")
                .unwrap_or_else(|_| "postgresql://access:access@127.0.0.1:5443/edulink_access".to_string()),
            storage_driver: std::env::var("ACCESS_STORAGE_DRIVER")
                .unwrap_or_else(|_| "memory".to_string()),
            storage_dir: std::env::var("ACCESS_STORAGE_DIR").unwrap_or_default(),
            s3_endpoint: std::env::var("ACCESS_S3_ENDPOINT").ok(),
            s3_access_key: std::env::var("ACCESS_S3_ACCESS_KEY").ok(),
            s3_secret_key: std::env::var("ACCESS_S3_SECRET_KEY").ok(),
            s3_region: std::env::var("ACCESS_S3_REGION").ok(),
            s3_bucket: std::env::var("ACCESS_S3_BUCKET").ok(),
            password_min_length: std::env::var("ACCESS_PASSWORD_MIN_LENGTH")
                .unwrap_or_else(|_| "8".to_string())
                .parse()
                .unwrap_or(8),
            password_max_length: std::env::var("ACCESS_PASSWORD_MAX_LENGTH")
                .unwrap_or_else(|_| "128".to_string())
                .parse()
                .unwrap_or(128),
        }
    } else {
        let parsed: AccessConfig = serde_yaml::from_str(&config_str).map_err(|e| format!("Gagal parsing YAML: {}", e))?;
        parsed
    };

    // Validate
    if config.jwt_secret.len() < 8 {
        Ok(AccessConfig {
            jwt_secret: "dev-access-jwt-secret-change-me".to_string(),
            ..config
        })
    } else {
        Ok(config)
    }
}