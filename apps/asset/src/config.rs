//! Service configuration loaded from YAML and overridden by environment
//! variables. In deployment the environment is injected by DopBase
//! (`dopbase run edulink-asset/development -- asset`), so secrets never live in
//! the repository or in Compose.

use std::net::SocketAddr;
use std::path::Path;

use anyhow::{bail, Context, Result};
use serde::Deserialize;

#[derive(Debug, Clone, Deserialize)]
pub struct Config {
    pub server: ServerConfig,
    pub database: DatabaseConfig,
    pub storage: StorageConfig,
    pub compression: CompressionConfig,
}

impl Default for Config {
    fn default() -> Self {
        Self {
            server: ServerConfig {
                http_addr: "0.0.0.0:8103".to_string(),
                grpc_addr: "0.0.0.0:9103".to_string(),
            },
            database: DatabaseConfig {
                url: "postgres://postgres:postgres@127.0.0.1:5432/edulink_asset".to_string(),
                max_connections: 10,
            },
            storage: StorageConfig {
                provider: "minio".to_string(),
                endpoint: "http://127.0.0.1:9500".to_string(),
                region: "us-east-1".to_string(),
                bucket: "edulink-media".to_string(),
                access_key: "minioadmin".to_string(),
                secret_key: "minioadmin".to_string(),
                path_style: true,
            },
            compression: CompressionConfig {
                image_quality: 80,
                image_max_dimension: 1920,
                video_crf: 28,
                video_preset: "veryfast".to_string(),
                video_max_height: 720,
                video_audio_bitrate: "96k".to_string(),
                ffmpeg_bin: "ffmpeg".to_string(),
                ffprobe_bin: "ffprobe".to_string(),
                max_upload_mb: 512,
            },
        }
    }
}

#[derive(Debug, Clone, Deserialize)]
pub struct ServerConfig {
    pub http_addr: String,
    pub grpc_addr: String,
}

#[derive(Debug, Clone, Deserialize)]
pub struct DatabaseConfig {
    pub url: String,
    pub max_connections: u32,
}

#[derive(Debug, Clone, Deserialize)]
pub struct StorageConfig {
    pub provider: String,
    pub endpoint: String,
    pub region: String,
    pub bucket: String,
    pub access_key: String,
    pub secret_key: String,
    pub path_style: bool,
}

#[derive(Debug, Clone, Deserialize)]
pub struct CompressionConfig {
    pub image_quality: u8,
    pub image_max_dimension: u32,
    pub video_crf: u8,
    pub video_preset: String,
    pub video_max_height: u32,
    pub video_audio_bitrate: String,
    pub ffmpeg_bin: String,
    pub ffprobe_bin: String,
    pub max_upload_mb: usize,
}

impl Config {
    /// Load YAML from `path` (empty path means built-in defaults) and apply
    /// `ASSET_*` environment overrides injected by DopBase.
    pub fn load(path: &str) -> Result<Self> {
        let mut cfg = if path.trim().is_empty() {
            Self::default()
        } else {
            let raw = std::fs::read_to_string(Path::new(path))
                .with_context(|| format!("read config {path}"))?;
            serde_yaml::from_str(&raw).with_context(|| format!("parse config {path}"))?
        };
        cfg.apply_env()?;
        cfg.validate()?;
        Ok(cfg)
    }

    pub fn apply_env(&mut self) -> Result<()> {
        if let Some(v) = env_value("ASSET_HTTP_ADDR") {
            self.server.http_addr = v;
        }
        if let Some(v) = env_value("ASSET_GRPC_ADDR") {
            self.server.grpc_addr = v;
        }
        if let Some(v) = env_value("ASSET_DATABASE_URL") {
            self.database.url = v;
        }
        if let Some(v) = env_value("ASSET_DATABASE_MAX_CONNECTIONS") {
            self.database.max_connections = v
                .parse()
                .context("ASSET_DATABASE_MAX_CONNECTIONS must be an integer")?;
        }
        if let Some(v) = env_value("ASSET_STORAGE_PROVIDER") {
            self.storage.provider = v.to_lowercase();
        }
        if let Some(v) = env_value("ASSET_S3_ENDPOINT") {
            self.storage.endpoint = v;
        }
        if let Some(v) = env_value("ASSET_S3_REGION") {
            self.storage.region = v;
        }
        if let Some(v) = env_value("ASSET_S3_BUCKET") {
            self.storage.bucket = v;
        }
        if let Some(v) = env_value("ASSET_S3_ACCESS_KEY") {
            self.storage.access_key = v;
        }
        if let Some(v) = env_value("ASSET_S3_SECRET_KEY") {
            self.storage.secret_key = v;
        }
        if let Some(v) = env_value("ASSET_S3_PATH_STYLE") {
            self.storage.path_style = parse_bool(&v, "ASSET_S3_PATH_STYLE")?;
        }
        if let Some(v) = env_value("ASSET_IMAGE_QUALITY") {
            self.compression.image_quality = v
                .parse()
                .context("ASSET_IMAGE_QUALITY must be an integer")?;
        }
        if let Some(v) = env_value("ASSET_IMAGE_MAX_DIMENSION") {
            self.compression.image_max_dimension = v
                .parse()
                .context("ASSET_IMAGE_MAX_DIMENSION must be an integer")?;
        }
        if let Some(v) = env_value("ASSET_VIDEO_CRF") {
            self.compression.video_crf = v.parse().context("ASSET_VIDEO_CRF must be an integer")?;
        }
        if let Some(v) = env_value("ASSET_VIDEO_PRESET") {
            self.compression.video_preset = v;
        }
        if let Some(v) = env_value("ASSET_VIDEO_MAX_HEIGHT") {
            self.compression.video_max_height = v
                .parse()
                .context("ASSET_VIDEO_MAX_HEIGHT must be an integer")?;
        }
        if let Some(v) = env_value("ASSET_VIDEO_AUDIO_BITRATE") {
            self.compression.video_audio_bitrate = v;
        }
        if let Some(v) = env_value("ASSET_FFMPEG_BIN") {
            self.compression.ffmpeg_bin = v;
        }
        if let Some(v) = env_value("ASSET_FFPROBE_BIN") {
            self.compression.ffprobe_bin = v;
        }
        if let Some(v) = env_value("ASSET_MAX_UPLOAD_MB") {
            self.compression.max_upload_mb = v
                .parse()
                .context("ASSET_MAX_UPLOAD_MB must be an integer")?;
        }
        Ok(())
    }

    pub fn validate(&self) -> Result<()> {
        if self.socket_addr().is_err() {
            bail!("server.http_addr must be a valid host:port");
        }
        if self.grpc_socket_addr().is_err() {
            bail!("server.grpc_addr must be a valid host:port");
        }
        if self.database.url.trim().is_empty() {
            bail!("database.url is required");
        }
        if self.database.max_connections == 0 {
            bail!("database.max_connections must be positive");
        }
        match self.storage.provider.as_str() {
            "minio" | "s3" => {
                if self.storage.endpoint.trim().is_empty() {
                    bail!(
                        "storage.endpoint is required for provider {}",
                        self.storage.provider
                    );
                }
                if self.storage.bucket.trim().is_empty() {
                    bail!("storage.bucket is required");
                }
                if self.storage.access_key.trim().is_empty()
                    || self.storage.secret_key.trim().is_empty()
                {
                    bail!("storage credentials are required (set ASSET_S3_ACCESS_KEY / ASSET_S3_SECRET_KEY)");
                }
            }
            "memory" => {}
            other => bail!("storage.provider must be minio, s3, or memory (got {other})"),
        }
        if !(1..=100).contains(&self.compression.image_quality) {
            bail!("compression.image_quality must be between 1 and 100");
        }
        if self.compression.image_max_dimension == 0 {
            bail!("compression.image_max_dimension must be positive");
        }
        if self.compression.video_crf > 51 {
            bail!("compression.video_crf must be between 0 and 51");
        }
        if self.compression.video_max_height < 2 {
            bail!("compression.video_max_height must be at least 2");
        }
        if self.compression.max_upload_mb == 0 {
            bail!("compression.max_upload_mb must be positive");
        }
        Ok(())
    }

    pub fn socket_addr(&self) -> Result<SocketAddr> {
        self.server
            .http_addr
            .parse()
            .with_context(|| format!("invalid server.http_addr {}", self.server.http_addr))
    }

    pub fn grpc_socket_addr(&self) -> Result<SocketAddr> {
        self.server
            .grpc_addr
            .parse()
            .with_context(|| format!("invalid server.grpc_addr {}", self.server.grpc_addr))
    }

    pub fn max_upload_bytes(&self) -> usize {
        self.compression.max_upload_mb.saturating_mul(1024 * 1024)
    }
}

fn env_value(key: &str) -> Option<String> {
    std::env::var(key)
        .ok()
        .map(|v| v.trim().to_string())
        .filter(|v| !v.is_empty())
}

fn parse_bool(raw: &str, key: &str) -> Result<bool> {
    match raw.to_lowercase().as_str() {
        "1" | "true" | "yes" | "on" => Ok(true),
        "0" | "false" | "no" | "off" => Ok(false),
        _ => bail!("{key} must be a boolean"),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn default_config_is_valid() {
        let cfg = Config::default();
        assert!(cfg.validate().is_ok());
        assert_eq!(cfg.socket_addr().unwrap().port(), 8103);
        assert_eq!(cfg.max_upload_bytes(), 512 * 1024 * 1024);
    }

    #[test]
    fn rejects_invalid_grpc_addr() {
        let cfg = Config::default();
        assert_eq!(cfg.grpc_socket_addr().unwrap().port(), 9103);
        let mut cfg = Config::default();
        cfg.server.grpc_addr = "not-an-addr".into();
        assert!(cfg
            .validate()
            .unwrap_err()
            .to_string()
            .contains("server.grpc_addr"));
    }

    #[test]
    fn rejects_unknown_storage_provider() {
        let mut cfg = Config::default();
        cfg.storage.provider = "ftp".into();
        let err = cfg.validate().unwrap_err().to_string();
        assert!(err.contains("storage.provider"));
    }

    #[test]
    fn rejects_s3_without_credentials() {
        let mut cfg = Config::default();
        cfg.storage.secret_key = "".into();
        assert!(cfg
            .validate()
            .unwrap_err()
            .to_string()
            .contains("credentials"));
    }

    #[test]
    fn rejects_out_of_range_compression_values() {
        let mut cfg = Config::default();
        cfg.compression.image_quality = 0;
        assert!(cfg.validate().is_err());

        let mut cfg = Config::default();
        cfg.compression.video_crf = 52;
        assert!(cfg.validate().is_err());
    }

    #[test]
    fn memory_provider_needs_no_credentials() {
        let mut cfg = Config::default();
        cfg.storage.provider = "memory".into();
        cfg.storage.endpoint = "".into();
        cfg.storage.bucket = "".into();
        cfg.storage.access_key = "".into();
        cfg.storage.secret_key = "".into();
        assert!(cfg.validate().is_ok());
    }
}
