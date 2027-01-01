//! Service configuration loaded from YAML and overridden by `COMM_*`
//! environment variables. In deployment secrets are injected by DopBase
//! (`dopbase run communication/development -- communication`).

use std::net::SocketAddr;
use std::path::Path;

use anyhow::{bail, Context, Result};
use serde::Deserialize;

#[derive(Debug, Clone, Deserialize)]
pub struct Config {
    pub server: ServerConfig,
    pub mongo: MongoConfig,
    pub auth: AuthConfig,
    pub asset: AssetConfig,
    pub search: SearchConfig,
    pub chat: ChatConfig,
}

impl Default for Config {
    fn default() -> Self {
        Self {
            server: ServerConfig {
                http_addr: "0.0.0.0:8106".to_string(),
            },
            mongo: MongoConfig {
                uri: "mongodb://comm:comm@127.0.0.1:27019/?authSource=admin".to_string(),
                db: "edulink_communication".to_string(),
                max_pool_size: 10,
            },
            auth: AuthConfig {
                jwt_secret: "dev-only-communication-jwt-secret-change-me".to_string(),
                jwt_issuer: "edulink".to_string(),
                jwt_audience: String::new(),
                jwt_leeway_secs: 0,
                default_org_id: "00000000-0000-0000-0000-000000000001".to_string(),
            },
            asset: AssetConfig {
                grpc_url: "http://127.0.0.1:9103".to_string(),
                base_url: "http://localhost:8103".to_string(),
                timeout_secs: 5,
            },
            search: SearchConfig {
                meili_url: "http://127.0.0.1:7700".to_string(),
                meili_key: String::new(),
                meili_index: "edulink_communication".to_string(),
                timeout_secs: 3,
                page_default: 20,
                page_max: 50,
            },
            chat: ChatConfig {
                max_text_len: 2000,
                max_attachments: 5,
                max_attachment_bytes: 5 * 1024 * 1024,
                max_members: 100,
                max_rooms: 200,
                max_name_len: 100,
                page_default: 50,
                page_max: 100,
            },
        }
    }
}

#[derive(Debug, Clone, Deserialize)]
pub struct ServerConfig {
    pub http_addr: String,
}

#[derive(Debug, Clone, Deserialize)]
pub struct MongoConfig {
    pub uri: String,
    pub db: String,
    pub max_pool_size: u32,
}

#[derive(Debug, Clone, Deserialize)]
pub struct AuthConfig {
    pub jwt_secret: String,
    pub jwt_issuer: String,
    pub jwt_audience: String,
    pub jwt_leeway_secs: i64,
    pub default_org_id: String,
}

#[derive(Debug, Clone, Deserialize)]
pub struct AssetConfig {
    /// gRPC endpoint of the asset service. Empty disables uploads/resolution.
    pub grpc_url: String,
    pub base_url: String,
    pub timeout_secs: u64,
}

#[derive(Debug, Clone, Deserialize)]
pub struct SearchConfig {
    /// Meilisearch base URL. Empty disables the global search backend.
    pub meili_url: String,
    pub meili_key: String,
    pub meili_index: String,
    pub timeout_secs: u64,
    pub page_default: usize,
    pub page_max: usize,
}

#[derive(Debug, Clone, Deserialize)]
pub struct ChatConfig {
    pub max_text_len: usize,
    pub max_attachments: usize,
    pub max_attachment_bytes: i64,
    pub max_members: usize,
    pub max_rooms: usize,
    pub max_name_len: usize,
    pub page_default: usize,
    pub page_max: usize,
}

impl Config {
    /// Load YAML from `path` (empty means defaults) and apply `COMM_*`
    /// environment overrides.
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
        if let Some(v) = env_value("COMM_HTTP_ADDR") {
            self.server.http_addr = v;
        }
        if let Some(v) = env_value("COMM_MONGO_URI") {
            self.mongo.uri = v;
        }
        if let Some(v) = env_value("COMM_MONGO_DB") {
            self.mongo.db = v;
        }
        if let Some(v) = env_value("COMM_MONGO_MAX_POOL_SIZE") {
            self.mongo.max_pool_size = v
                .parse()
                .context("COMM_MONGO_MAX_POOL_SIZE must be an integer")?;
        }
        if let Some(v) = env_value("COMM_JWT_SECRET") {
            self.auth.jwt_secret = v;
        }
        if let Some(v) = env_value("COMM_JWT_ISSUER") {
            self.auth.jwt_issuer = v;
        }
        if let Some(v) = env_value("COMM_JWT_AUDIENCE") {
            self.auth.jwt_audience = v;
        }
        if let Some(v) = env_value("COMM_JWT_LEEWAY_SECS") {
            self.auth.jwt_leeway_secs = v
                .parse()
                .context("COMM_JWT_LEEWAY_SECS must be an integer")?;
        }
        if let Some(v) = env_value("COMM_DEFAULT_ORG_ID") {
            self.auth.default_org_id = v;
        }
        if let Some(v) = env_value("COMM_ASSET_GRPC_URL") {
            self.asset.grpc_url = v;
        }
        if let Some(v) = env_value("COMM_ASSET_BASE_URL") {
            self.asset.base_url = v;
        }
        if let Some(v) = env_value("COMM_ASSET_TIMEOUT_SECS") {
            self.asset.timeout_secs = v
                .parse()
                .context("COMM_ASSET_TIMEOUT_SECS must be an integer")?;
        }
        if let Some(v) = env_value("COMM_MEILI_URL") {
            self.search.meili_url = v;
        }
        if let Some(v) = env_value("COMM_MEILI_KEY") {
            self.search.meili_key = v;
        }
        if let Some(v) = env_value("COMM_MEILI_INDEX") {
            self.search.meili_index = v;
        }
        if let Some(v) = env_value("COMM_MEILI_TIMEOUT_SECS") {
            self.search.timeout_secs = v
                .parse()
                .context("COMM_MEILI_TIMEOUT_SECS must be an integer")?;
        }
        if let Some(v) = env_value("COMM_SEARCH_PAGE_DEFAULT") {
            self.search.page_default = v
                .parse()
                .context("COMM_SEARCH_PAGE_DEFAULT must be an integer")?;
        }
        if let Some(v) = env_value("COMM_SEARCH_PAGE_MAX") {
            self.search.page_max = v
                .parse()
                .context("COMM_SEARCH_PAGE_MAX must be an integer")?;
        }
        if let Some(v) = env_value("COMM_MAX_TEXT_LEN") {
            self.chat.max_text_len = v.parse().context("COMM_MAX_TEXT_LEN must be an integer")?;
        }
        if let Some(v) = env_value("COMM_MAX_ATTACHMENTS") {
            self.chat.max_attachments = v
                .parse()
                .context("COMM_MAX_ATTACHMENTS must be an integer")?;
        }
        if let Some(v) = env_value("COMM_MAX_ATTACHMENT_BYTES") {
            self.chat.max_attachment_bytes = v
                .parse()
                .context("COMM_MAX_ATTACHMENT_BYTES must be an integer")?;
        }
        if let Some(v) = env_value("COMM_MAX_MEMBERS") {
            self.chat.max_members = v.parse().context("COMM_MAX_MEMBERS must be an integer")?;
        }
        if let Some(v) = env_value("COMM_MAX_ROOMS") {
            self.chat.max_rooms = v.parse().context("COMM_MAX_ROOMS must be an integer")?;
        }
        if let Some(v) = env_value("COMM_MAX_NAME_LEN") {
            self.chat.max_name_len = v.parse().context("COMM_MAX_NAME_LEN must be an integer")?;
        }
        if let Some(v) = env_value("COMM_PAGE_DEFAULT") {
            self.chat.page_default = v.parse().context("COMM_PAGE_DEFAULT must be an integer")?;
        }
        if let Some(v) = env_value("COMM_PAGE_MAX") {
            self.chat.page_max = v.parse().context("COMM_PAGE_MAX must be an integer")?;
        }
        Ok(())
    }

    pub fn validate(&self) -> Result<()> {
        if self.socket_addr().is_err() {
            bail!("server.http_addr must be a valid host:port");
        }
        if self.mongo.uri.trim().is_empty() {
            bail!("mongo.uri is required");
        }
        if self.mongo.db.trim().is_empty() {
            bail!("mongo.db is required");
        }
        if self.mongo.max_pool_size == 0 {
            bail!("mongo.max_pool_size must be positive");
        }
        if self.auth.jwt_secret.trim().is_empty() {
            bail!("auth.jwt_secret is required");
        }
        if self.auth.jwt_leeway_secs < 0 {
            bail!("auth.jwt_leeway_secs must not be negative");
        }
        if uuid::Uuid::parse_str(self.auth.default_org_id.trim()).is_err() {
            bail!("auth.default_org_id must be a UUID");
        }
        let asset_url = self.asset.grpc_url.trim();
        if !asset_url.is_empty()
            && !(asset_url.starts_with("http://") || asset_url.starts_with("https://"))
        {
            bail!("asset.grpc_url must start with http:// or https://");
        }
        let base_url = self.asset.base_url.trim();
        if !base_url.is_empty()
            && !(base_url.starts_with("http://") || base_url.starts_with("https://"))
        {
            bail!("asset.base_url must start with http:// or https://");
        }
        if self.asset.timeout_secs == 0 {
            bail!("asset.timeout_secs must be positive");
        }
        let search_url = self.search.meili_url.trim();
        if !search_url.is_empty()
            && !(search_url.starts_with("http://") || search_url.starts_with("https://"))
        {
            bail!("search.meili_url must start with http:// or https://");
        }
        if self.search.meili_index.trim().is_empty() {
            bail!("search.meili_index is required");
        }
        if self.search.timeout_secs == 0 {
            bail!("search.timeout_secs must be positive");
        }
        if self.search.page_default == 0
            || self.search.page_max == 0
            || self.search.page_default > self.search.page_max
        {
            bail!("search.page_default must be between 1 and search.page_max");
        }
        let c = &self.chat;
        if c.max_text_len == 0 {
            bail!("chat.max_text_len must be positive");
        }
        if c.max_attachments == 0 {
            bail!("chat.max_attachments must be positive");
        }
        if c.max_attachment_bytes <= 0 {
            bail!("chat.max_attachment_bytes must be positive");
        }
        if c.max_members < 2 {
            bail!("chat.max_members must be at least 2");
        }
        if c.max_rooms == 0 {
            bail!("chat.max_rooms must be positive");
        }
        if c.max_name_len == 0 {
            bail!("chat.max_name_len must be positive");
        }
        if c.page_default == 0 || c.page_max == 0 || c.page_default > c.page_max {
            bail!("chat.page_default must be between 1 and chat.page_max");
        }
        Ok(())
    }

    pub fn socket_addr(&self) -> Result<SocketAddr> {
        self.server
            .http_addr
            .parse()
            .with_context(|| format!("invalid server.http_addr {}", self.server.http_addr))
    }
}

fn env_value(key: &str) -> Option<String> {
    std::env::var(key)
        .ok()
        .map(|v| v.trim().to_string())
        .filter(|v| !v.is_empty())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn default_config_is_valid() {
        let cfg = Config::default();
        assert!(cfg.validate().is_ok());
        assert_eq!(cfg.socket_addr().unwrap().port(), 8106);
        assert_eq!(cfg.mongo.db, "edulink_communication");
        assert_eq!(cfg.chat.page_default, 50);
        assert_eq!(cfg.asset.grpc_url, "http://127.0.0.1:9103");
        assert_eq!(cfg.asset.base_url, "http://localhost:8103");
        assert_eq!(cfg.search.meili_url, "http://127.0.0.1:7700");
        assert_eq!(cfg.search.meili_index, "edulink_communication");
    }

    #[test]
    fn rejects_empty_mongo_uri_and_db() {
        let mut cfg = Config::default();
        cfg.mongo.uri = "  ".into();
        assert!(cfg
            .validate()
            .unwrap_err()
            .to_string()
            .contains("mongo.uri"));
        let mut cfg = Config::default();
        cfg.mongo.db = "".into();
        assert!(cfg.validate().unwrap_err().to_string().contains("mongo.db"));
    }

    #[test]
    fn rejects_invalid_auth_defaults() {
        let mut cfg = Config::default();
        cfg.auth.jwt_secret = "".into();
        assert!(cfg.validate().is_err());
        let mut cfg = Config::default();
        cfg.auth.default_org_id = "not-a-uuid".into();
        assert!(cfg.validate().is_err());
        let mut cfg = Config::default();
        cfg.auth.jwt_leeway_secs = -1;
        assert!(cfg.validate().is_err());
    }

    #[test]
    fn rejects_invalid_asset_config() {
        let mut cfg = Config::default();
        cfg.asset.grpc_url = "ftp://asset".into();
        assert!(cfg
            .validate()
            .unwrap_err()
            .to_string()
            .contains("asset.grpc_url"));
        let mut cfg = Config::default();
        cfg.asset.base_url = "asset.local".into();
        assert!(cfg
            .validate()
            .unwrap_err()
            .to_string()
            .contains("asset.base_url"));
        let mut cfg = Config::default();
        cfg.asset.timeout_secs = 0;
        assert!(cfg
            .validate()
            .unwrap_err()
            .to_string()
            .contains("asset.timeout_secs"));
    }

    #[test]
    fn rejects_invalid_search_config() {
        let mut cfg = Config::default();
        cfg.search.meili_url = "meili.local".into();
        assert!(cfg.validate().is_err());
        let mut cfg = Config::default();
        cfg.search.meili_index = " ".into();
        assert!(cfg.validate().is_err());
        let mut cfg = Config::default();
        cfg.search.timeout_secs = 0;
        assert!(cfg.validate().is_err());
        let mut cfg = Config::default();
        cfg.search.page_default = 100;
        cfg.search.page_max = 50;
        assert!(cfg.validate().is_err());
    }

    #[test]
    fn rejects_invalid_chat_policy() {
        let mut cfg = Config::default();
        cfg.chat.max_text_len = 0;
        assert!(cfg.validate().is_err());
        let mut cfg = Config::default();
        cfg.chat.max_members = 1;
        assert!(cfg.validate().is_err());
        let mut cfg = Config::default();
        cfg.chat.page_default = 200;
        assert!(cfg.validate().is_err());
        let mut cfg = Config::default();
        cfg.chat.max_attachment_bytes = 0;
        assert!(cfg.validate().is_err());
    }

    #[test]
    fn apply_env_overrides_values() {
        let mut cfg = Config::default();
        std::env::set_var("COMM_HTTP_ADDR", "127.0.0.1:9999");
        std::env::set_var("COMM_MONGO_DB", "test_comm");
        std::env::set_var("COMM_PAGE_DEFAULT", "10");
        std::env::set_var("COMM_PAGE_MAX", "20");
        std::env::set_var("COMM_ASSET_GRPC_URL", "http://asset:9103");
        std::env::set_var("COMM_ASSET_BASE_URL", "http://assets.test");
        std::env::set_var("COMM_ASSET_TIMEOUT_SECS", "9");
        std::env::set_var("COMM_MEILI_URL", "http://meili:7700");
        std::env::set_var("COMM_MEILI_KEY", "secret");
        std::env::set_var("COMM_MEILI_INDEX", "test_index");
        std::env::set_var("COMM_MEILI_TIMEOUT_SECS", "7");
        std::env::set_var("COMM_SEARCH_PAGE_DEFAULT", "5");
        std::env::set_var("COMM_SEARCH_PAGE_MAX", "15");
        cfg.apply_env().unwrap();
        std::env::remove_var("COMM_HTTP_ADDR");
        std::env::remove_var("COMM_MONGO_DB");
        std::env::remove_var("COMM_PAGE_DEFAULT");
        std::env::remove_var("COMM_PAGE_MAX");
        std::env::remove_var("COMM_ASSET_GRPC_URL");
        std::env::remove_var("COMM_ASSET_BASE_URL");
        std::env::remove_var("COMM_ASSET_TIMEOUT_SECS");
        std::env::remove_var("COMM_MEILI_URL");
        std::env::remove_var("COMM_MEILI_KEY");
        std::env::remove_var("COMM_MEILI_INDEX");
        std::env::remove_var("COMM_MEILI_TIMEOUT_SECS");
        std::env::remove_var("COMM_SEARCH_PAGE_DEFAULT");
        std::env::remove_var("COMM_SEARCH_PAGE_MAX");
        assert_eq!(cfg.server.http_addr, "127.0.0.1:9999");
        assert_eq!(cfg.mongo.db, "test_comm");
        assert_eq!(cfg.chat.page_default, 10);
        assert_eq!(cfg.chat.page_max, 20);
        assert_eq!(cfg.asset.grpc_url, "http://asset:9103");
        assert_eq!(cfg.asset.base_url, "http://assets.test");
        assert_eq!(cfg.asset.timeout_secs, 9);
        assert_eq!(cfg.search.meili_url, "http://meili:7700");
        assert_eq!(cfg.search.meili_key, "secret");
        assert_eq!(cfg.search.meili_index, "test_index");
        assert_eq!(cfg.search.timeout_secs, 7);
        assert_eq!(cfg.search.page_default, 5);
        assert_eq!(cfg.search.page_max, 15);
        assert!(cfg.validate().is_ok());
    }
}
