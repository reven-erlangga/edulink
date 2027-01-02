//! Service configuration loaded from YAML and overridden by `ACCESS_*`
//! environment variables. In deployment secrets are injected by DopBase
//! (`dopbase run access/development -- access`).

use std::net::SocketAddr;
use std::path::Path;

use anyhow::{bail, Context, Result};
use serde::Deserialize;

#[derive(Debug, Clone, Deserialize)]
pub struct Config {
    pub server: ServerConfig,
    pub database: DatabaseConfig,
    pub auth: AuthConfig,
}

#[derive(Debug, Clone, Deserialize)]
pub struct ServerConfig {
    pub http_addr: String,
}

#[derive(Debug, Clone, Deserialize)]
pub struct DatabaseConfig {
    pub url: String,
    pub max_connections: u32,
}

#[derive(Debug, Clone, Deserialize)]
pub struct AuthConfig {
    /// Shared HS256 secret for legacy access tokens (iss=edulink).
    pub jwt_secret: String,
    pub jwt_issuer: String,
    pub jwt_audience: String,
    pub jwt_leeway_secs: i64,
    /// Fallback organization when a token omits org/org_id/organization_id.
    pub default_org_id: String,
    /// Ory Hydra admin introspection endpoint used to verify opaque OAuth2
    /// access tokens issued by the auth service. Empty disables introspection.
    pub hydra_introspection_url: String,
    pub hydra_client_id: String,
    pub hydra_client_secret: String,
    pub hydra_issuer: String,
    pub hydra_audience: String,
    /// Internal auth role-sync endpoint (e.g. http://auth:8102/api/v1/auth/internal/roles/sync).
    pub auth_sync_url: String,
    pub auth_sync_secret: String,
}

impl Default for Config {
    fn default() -> Self {
        Self {
            server: ServerConfig {
                http_addr: "0.0.0.0:8111".to_string(),
            },
            database: DatabaseConfig {
                url: "postgres://access:access@127.0.0.1:5444/edulink_access".to_string(),
                max_connections: 10,
            },
            auth: AuthConfig {
                jwt_secret: "dev-only-access-jwt-secret-change-me".to_string(),
                jwt_issuer: "edulink".to_string(),
                jwt_audience: String::new(),
                jwt_leeway_secs: 0,
                default_org_id: "00000000-0000-0000-0000-000000000001".to_string(),
                hydra_introspection_url: String::new(),
                hydra_client_id: "edulink-access".to_string(),
                hydra_client_secret: String::new(),
                hydra_issuer: "http://localhost:4444/".to_string(),
                hydra_audience: String::new(),
                auth_sync_url: String::new(),
                auth_sync_secret: String::new(),
            },
        }
    }
}

impl Config {
    /// Load YAML from `path` (empty path means built-in defaults) and apply
    /// `ACCESS_*` environment overrides.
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
        if let Some(v) = env_value("ACCESS_HTTP_ADDR") {
            self.server.http_addr = v;
        }
        if let Some(v) = env_value("ACCESS_DATABASE_URL") {
            self.database.url = v;
        }
        if let Some(v) = env_value("ACCESS_DATABASE_MAX_CONNECTIONS") {
            self.database.max_connections = v
                .parse()
                .context("ACCESS_DATABASE_MAX_CONNECTIONS must be an integer")?;
        }
        if let Some(v) = env_value("ACCESS_JWT_SECRET") {
            self.auth.jwt_secret = v;
        }
        if let Some(v) = env_value("ACCESS_JWT_ISSUER") {
            self.auth.jwt_issuer = v;
        }
        if let Some(v) = env_value("ACCESS_JWT_AUDIENCE") {
            self.auth.jwt_audience = v;
        }
        if let Some(v) = env_value("ACCESS_JWT_LEEWAY_SECS") {
            self.auth.jwt_leeway_secs = v
                .parse()
                .context("ACCESS_JWT_LEEWAY_SECS must be an integer")?;
        }
        if let Some(v) = env_value("ACCESS_DEFAULT_ORG_ID") {
            self.auth.default_org_id = v;
        }
        if let Some(v) = env_value("ACCESS_HYDRA_INTROSPECTION_URL") {
            self.auth.hydra_introspection_url = v;
        }
        if let Some(v) = env_value("ACCESS_HYDRA_CLIENT_ID") {
            self.auth.hydra_client_id = v;
        }
        if let Some(v) = env_value("ACCESS_HYDRA_CLIENT_SECRET") {
            self.auth.hydra_client_secret = v;
        }
        if let Some(v) = env_value("ACCESS_HYDRA_ISSUER") {
            self.auth.hydra_issuer = v;
        }
        if let Some(v) = env_value("ACCESS_HYDRA_AUDIENCE") {
            self.auth.hydra_audience = v;
        }
        if let Some(v) = env_value("ACCESS_AUTH_SYNC_URL") {
            self.auth.auth_sync_url = v;
        }
        if let Some(v) = env_value("ACCESS_AUTH_SYNC_SECRET") {
            self.auth.auth_sync_secret = v;
        }
        Ok(())
    }

    pub fn validate(&self) -> Result<()> {
        if self.socket_addr().is_err() {
            bail!("server.http_addr must be a valid host:port");
        }
        if self.database.url.trim().is_empty() {
            bail!("database.url is required");
        }
        if self.database.max_connections == 0 {
            bail!("database.max_connections must be positive");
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
        let introspection = self.auth.hydra_introspection_url.trim();
        if !introspection.is_empty()
            && !(introspection.starts_with("http://") || introspection.starts_with("https://"))
        {
            bail!("auth.hydra_introspection_url must start with http:// or https://");
        }
        if !introspection.is_empty() && self.auth.hydra_client_id.trim().is_empty() {
            bail!("auth.hydra_client_id is required when introspection is enabled");
        }
        let sync = self.auth.auth_sync_url.trim();
        if !sync.is_empty() && !(sync.starts_with("http://") || sync.starts_with("https://")) {
            bail!("auth.auth_sync_url must start with http:// or https://");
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
        assert_eq!(cfg.socket_addr().unwrap().port(), 8111);
        assert_eq!(cfg.database.max_connections, 10);
        assert_eq!(cfg.auth.jwt_issuer, "edulink");
        assert!(cfg.auth.hydra_introspection_url.is_empty());
    }

    #[test]
    fn rejects_invalid_database_config() {
        let mut cfg = Config::default();
        cfg.database.url = "  ".into();
        assert!(cfg
            .validate()
            .unwrap_err()
            .to_string()
            .contains("database.url"));
        let mut cfg = Config::default();
        cfg.database.max_connections = 0;
        assert!(cfg.validate().is_err());
    }

    #[test]
    fn rejects_invalid_auth_config() {
        let mut cfg = Config::default();
        cfg.auth.jwt_secret = " ".into();
        assert!(cfg.validate().is_err());
        let mut cfg = Config::default();
        cfg.auth.default_org_id = "not-a-uuid".into();
        assert!(cfg.validate().is_err());
        let mut cfg = Config::default();
        cfg.auth.jwt_leeway_secs = -1;
        assert!(cfg.validate().is_err());
        let mut cfg = Config::default();
        cfg.auth.hydra_introspection_url = "ftp://hydra/introspect".into();
        assert!(cfg.validate().is_err());
        let mut cfg = Config::default();
        cfg.auth.hydra_introspection_url = "http://hydra:4445/admin/oauth2/introspect".into();
        cfg.auth.hydra_client_id = "".into();
        assert!(cfg.validate().is_err());
    }

    #[test]
    fn apply_env_overrides_values() {
        let mut cfg = Config::default();
        std::env::set_var("ACCESS_HTTP_ADDR", "127.0.0.1:9199");
        std::env::set_var("ACCESS_DATABASE_URL", "postgres://u:p@db/access");
        std::env::set_var("ACCESS_DATABASE_MAX_CONNECTIONS", "4");
        std::env::set_var("ACCESS_JWT_SECRET", "override-secret");
        std::env::set_var(
            "ACCESS_HYDRA_INTROSPECTION_URL",
            "http://hydra:4445/admin/oauth2/introspect",
        );
        cfg.apply_env().unwrap();
        std::env::remove_var("ACCESS_HTTP_ADDR");
        std::env::remove_var("ACCESS_DATABASE_URL");
        std::env::remove_var("ACCESS_DATABASE_MAX_CONNECTIONS");
        std::env::remove_var("ACCESS_JWT_SECRET");
        std::env::remove_var("ACCESS_HYDRA_INTROSPECTION_URL");
        assert_eq!(cfg.server.http_addr, "127.0.0.1:9199");
        assert_eq!(cfg.database.url, "postgres://u:p@db/access");
        assert_eq!(cfg.database.max_connections, 4);
        assert_eq!(cfg.auth.jwt_secret, "override-secret");
        assert_eq!(
            cfg.auth.hydra_introspection_url,
            "http://hydra:4445/admin/oauth2/introspect"
        );
        assert!(cfg.validate().is_ok());
    }
}
