//! Token verification and the Rocket request guard that carries the
//! authenticated caller into access routes.
//!
//! Two token formats are accepted during the strangler migration (the same
//! dual-mode used by the tenant backend):
//!
//! - **Legacy HS256 access JWT** (`iss=edulink`, `typ=access`, `sub`, `org`)
//!   shared with the backend and the other microservices.
//! - **Ory Hydra OAuth2 access token** issued by the `auth` service. Opaque
//!   tokens are verified with Hydra token introspection (cached up to 30s) at
//!   `auth.hydra_introspection_url`.

use std::collections::HashMap;
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use base64::engine::general_purpose::URL_SAFE_NO_PAD;
use base64::Engine;
use chrono::Utc;
use hmac::{Hmac, Mac};
use rocket::request::{FromRequest, Outcome};
use rocket::Request;
use serde_json::Value;
use sha2::{Digest, Sha256};
use uuid::Uuid;

use crate::config::AuthConfig;
use crate::error::AccessError;

type HmacSha256 = Hmac<Sha256>;

/// Authenticated caller identity derived from a verified access token.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct AuthUser {
    pub user_id: Uuid,
    pub org_id: Uuid,
    pub email: String,
    pub name: String,
    pub roles: Vec<String>,
}

impl AuthUser {
    pub fn has_role(&self, role: &str) -> bool {
        let wanted = role.trim().to_lowercase();
        self.roles.iter().any(|r| r == &wanted)
    }
}

#[derive(Debug)]
struct HydraIntrospection {
    url: String,
    client_id: String,
    client_secret: String,
    issuer: String,
    audience: String,
}

#[derive(Debug, Clone)]
struct CacheEntry {
    expires_at: Instant,
    user: AuthUser,
}

/// Verifies bearer tokens (legacy HS256 JWT and Hydra opaque tokens).
pub struct TokenVerifier {
    secret: Vec<u8>,
    issuer: String,
    audience: String,
    leeway_secs: i64,
    default_org_id: Uuid,
    hydra: Option<HydraIntrospection>,
    http: reqwest::Client,
    cache: Mutex<HashMap<String, CacheEntry>>,
}

impl TokenVerifier {
    pub fn new(cfg: &AuthConfig) -> anyhow::Result<Self> {
        if cfg.jwt_secret.trim().is_empty() {
            anyhow::bail!("auth.jwt_secret is required");
        }
        if cfg.jwt_leeway_secs < 0 {
            anyhow::bail!("auth.jwt_leeway_secs must not be negative");
        }
        let default_org_id = Uuid::parse_str(cfg.default_org_id.trim())
            .map_err(|_| anyhow::anyhow!("auth.default_org_id must be a UUID"))?;
        let hydra_url = cfg.hydra_introspection_url.trim().to_string();
        let hydra = if hydra_url.is_empty() {
            None
        } else {
            if !(hydra_url.starts_with("http://") || hydra_url.starts_with("https://")) {
                anyhow::bail!("auth.hydra_introspection_url must start with http:// or https://");
            }
            Some(HydraIntrospection {
                url: hydra_url,
                client_id: cfg.hydra_client_id.trim().to_string(),
                client_secret: cfg.hydra_client_secret.trim().to_string(),
                issuer: cfg.hydra_issuer.trim().trim_end_matches('/').to_string(),
                audience: cfg.hydra_audience.trim().to_string(),
            })
        };
        let http = reqwest::Client::builder()
            .timeout(Duration::from_secs(3))
            .build()?;
        Ok(Self {
            secret: cfg.jwt_secret.trim().as_bytes().to_vec(),
            issuer: cfg.jwt_issuer.trim().to_string(),
            audience: cfg.jwt_audience.trim().to_string(),
            leeway_secs: cfg.jwt_leeway_secs,
            default_org_id,
            hydra,
            http,
            cache: Mutex::new(HashMap::new()),
        })
    }

    /// Verify a bearer token and return the normalized caller identity.
    pub async fn verify(&self, token: &str) -> Result<AuthUser, AccessError> {
        if looks_like_hs256_jwt(token) {
            return self.verify_hs256(token);
        }
        match &self.hydra {
            Some(hydra) => self.verify_hydra(hydra, token).await,
            None => Err(invalid_token()),
        }
    }

    fn verify_hs256(&self, token: &str) -> Result<AuthUser, AccessError> {
        let invalid = invalid_token;
        let parts: Vec<&str> = token.split('.').collect();
        if parts.len() != 3 || parts.iter().any(|p| p.is_empty()) {
            return Err(invalid());
        }
        let header_raw = URL_SAFE_NO_PAD.decode(parts[0]).map_err(|_| invalid())?;
        let header: Value = serde_json::from_slice(&header_raw).map_err(|_| invalid())?;
        if header.get("alg").and_then(Value::as_str) != Some("HS256") {
            return Err(invalid());
        }

        let mut mac = HmacSha256::new_from_slice(&self.secret).map_err(|_| invalid())?;
        mac.update(parts[0].as_bytes());
        mac.update(b".");
        mac.update(parts[1].as_bytes());
        let signature = URL_SAFE_NO_PAD.decode(parts[2]).map_err(|_| invalid())?;
        mac.verify_slice(&signature).map_err(|_| invalid())?;

        let payload_raw = URL_SAFE_NO_PAD.decode(parts[1]).map_err(|_| invalid())?;
        let claims: Value = serde_json::from_slice(&payload_raw).map_err(|_| invalid())?;
        if !claims.is_object() {
            return Err(invalid());
        }

        let now = Utc::now().timestamp();
        let exp = claim_timestamp(claims.get("exp")).ok_or_else(invalid)?;
        if now > exp + self.leeway_secs {
            return Err(AccessError::TokenExpired {
                message: "token kedaluwarsa".to_string(),
            });
        }
        if let Some(raw) = claims.get("nbf") {
            let nbf = claim_timestamp(Some(raw)).ok_or_else(invalid)?;
            if now + self.leeway_secs < nbf {
                return Err(invalid());
            }
        }
        if !self.issuer.is_empty() && claim_str(claims.get("iss")).as_deref() != Some(&self.issuer)
        {
            return Err(invalid());
        }
        if !self.audience.is_empty() && !claim_audience(claims.get("aud"), &self.audience) {
            return Err(invalid());
        }
        if let Some(typ) = claim_str(claims.get("typ")) {
            if typ != "access" {
                return Err(invalid());
            }
        }

        normalize_user(&claims, self.default_org_id)
    }

    async fn verify_hydra(
        &self,
        hydra: &HydraIntrospection,
        token: &str,
    ) -> Result<AuthUser, AccessError> {
        if let Some(user) = self.cached(token) {
            return Ok(user);
        }

        let response = self
            .http
            .post(&hydra.url)
            .basic_auth(&hydra.client_id, Some(&hydra.client_secret))
            .form(&[("token", token)])
            .send()
            .await
            .map_err(|e| AccessError::ServiceUnavailable {
                message: format!("Layanan autentikasi tidak tersedia: {e}"),
            })?;
        if !response.status().is_success() {
            return Err(AccessError::ServiceUnavailable {
                message: format!(
                    "Layanan autentikasi menolak introspeksi (HTTP {})",
                    response.status().as_u16()
                ),
            });
        }
        let data: Value = response.json().await.map_err(|_| invalid_token())?;

        if data.get("active").and_then(Value::as_bool) != Some(true) {
            return Err(invalid_token());
        }

        let now = Utc::now().timestamp();
        let exp = claim_timestamp(data.get("exp"));
        if let Some(exp) = exp {
            if exp <= now {
                return Err(AccessError::TokenExpired {
                    message: "token kedaluwarsa".to_string(),
                });
            }
        }
        if let Some(issuer) = claim_str(data.get("iss")) {
            if !hydra.issuer.is_empty() && issuer.trim_end_matches('/') != hydra.issuer {
                return Err(invalid_token());
            }
        }
        if !hydra.audience.is_empty() && !claim_audience(data.get("aud"), &hydra.audience) {
            return Err(invalid_token());
        }

        let user = normalize_user(&data, self.default_org_id)?;

        let ttl_secs = match exp {
            Some(exp) => (exp - now).clamp(0, 30),
            None => 30,
        };
        if ttl_secs > 0 {
            self.store_cache(token, &user, Duration::from_secs(ttl_secs as u64));
        }
        Ok(user)
    }

    fn cached(&self, token: &str) -> Option<AuthUser> {
        let key = cache_key(token);
        let guard = self.cache.lock().ok()?;
        let entry = guard.get(&key)?;
        if entry.expires_at > Instant::now() {
            Some(entry.user.clone())
        } else {
            None
        }
    }

    fn store_cache(&self, token: &str, user: &AuthUser, ttl: Duration) {
        if let Ok(mut guard) = self.cache.lock() {
            guard.insert(
                cache_key(token),
                CacheEntry {
                    expires_at: Instant::now() + ttl,
                    user: user.clone(),
                },
            );
        }
    }
}

fn cache_key(token: &str) -> String {
    URL_SAFE_NO_PAD.encode(Sha256::digest(token.as_bytes()))
}

fn invalid_token() -> AccessError {
    AccessError::InvalidToken {
        message: "token autentikasi tidak valid atau kedaluwarsa".to_string(),
    }
}

fn looks_like_hs256_jwt(token: &str) -> bool {
    let parts: Vec<&str> = token.split('.').collect();
    if parts.len() != 3 || parts.iter().any(|p| p.is_empty()) {
        return false;
    }
    let Ok(header_raw) = URL_SAFE_NO_PAD.decode(parts[0]) else {
        return false;
    };
    let Ok(header) = serde_json::from_slice::<Value>(&header_raw) else {
        return false;
    };
    header.get("alg").and_then(Value::as_str) == Some("HS256")
}

/// Normalize claims shared by legacy JWT payloads and Hydra introspection
/// responses (`session`/`ext` nesting included).
fn normalize_user(claims: &Value, default_org_id: Uuid) -> Result<AuthUser, AccessError> {
    let invalid = invalid_token;
    let sub = first_string(claims, &["sub", "user_id"]).ok_or_else(invalid)?;
    let user_id = Uuid::parse_str(&sub).map_err(|_| invalid())?;

    let org_id = match first_string(claims, &["org_id", "org", "organization_id"]) {
        Some(raw) => Uuid::parse_str(&raw).map_err(|_| invalid())?,
        None => default_org_id,
    };

    let roles = claim_roles(claims);
    let email = first_string(claims, &["email", "username"]).unwrap_or_default();
    let name =
        first_string(claims, &["name", "full_name"]).unwrap_or_else(|| "Pengguna".to_string());

    Ok(AuthUser {
        user_id,
        org_id,
        email,
        name,
        roles,
    })
}

fn claim_scopes(data: &Value) -> Vec<&Value> {
    let mut scopes = vec![data];
    if let Some(session) = data.get("session") {
        if session.is_object() {
            scopes.push(session);
        }
    }
    if let Some(ext) = data.get("ext") {
        if ext.is_object() {
            scopes.push(ext);
        }
    }
    scopes
}

fn first_string(data: &Value, keys: &[&str]) -> Option<String> {
    for scope in claim_scopes(data) {
        for key in keys {
            if let Some(raw) = scope.get(*key).and_then(Value::as_str) {
                let trimmed = raw.trim();
                if !trimmed.is_empty() {
                    return Some(trimmed.to_string());
                }
            }
        }
    }
    None
}

fn claim_roles(data: &Value) -> Vec<String> {
    let mut out: Vec<String> = Vec::new();
    for scope in claim_scopes(data) {
        for key in ["roles", "role"] {
            match scope.get(key) {
                Some(Value::Array(items)) => {
                    for item in items {
                        if let Some(raw) = item.as_str() {
                            push_role(&mut out, raw);
                        }
                    }
                }
                Some(Value::String(raw)) => {
                    for part in raw.split(',') {
                        push_role(&mut out, part);
                    }
                }
                _ => {}
            }
        }
    }
    out
}

fn push_role(out: &mut Vec<String>, raw: &str) {
    let role = raw.trim().to_lowercase();
    if !role.is_empty() && !out.iter().any(|r| r == &role) {
        out.push(role);
    }
}

fn claim_str(raw: Option<&Value>) -> Option<String> {
    raw.and_then(Value::as_str)
        .map(|s| s.trim().to_string())
        .filter(|s| !s.is_empty())
}

fn claim_timestamp(raw: Option<&Value>) -> Option<i64> {
    match raw? {
        Value::Number(n) => n.as_i64().or_else(|| n.as_f64().map(|f| f as i64)),
        Value::String(s) => s.trim().parse::<i64>().ok(),
        _ => None,
    }
}

fn claim_audience(raw: Option<&Value>, expected: &str) -> bool {
    match raw {
        Some(Value::String(s)) => s == expected,
        Some(Value::Array(items)) => items.iter().any(|v| v.as_str() == Some(expected)),
        _ => false,
    }
}

/// Push the user's current foundation roles to the auth identity sync endpoint
/// so the next login token reflects the assignment. No-op when unconfigured.
pub async fn sync_roles_to_auth(
    cfg: &AuthConfig,
    user_id: Uuid,
    org_id: Uuid,
    roles: Vec<String>,
) -> Result<(), String> {
    let url = cfg.auth_sync_url.trim();
    if url.is_empty() {
        return Ok(());
    }
    let client = reqwest::Client::builder()
        .timeout(Duration::from_secs(3))
        .build()
        .map_err(|e| format!("gagal membuat klien sinkronisasi role: {e}"))?;
    let payload = serde_json::json!({
        "user_id": user_id.to_string(),
        "organization_id": org_id.to_string(),
        "roles": roles,
    });
    let mut req = client
        .post(url)
        .json(&payload)
        .header("Accept", "application/json");
    if !cfg.auth_sync_secret.trim().is_empty() {
        req = req.header("X-Internal-Secret", cfg.auth_sync_secret.trim());
    }
    let resp = req
        .send()
        .await
        .map_err(|e| format!("sinkronisasi role ke auth gagal: {e}"))?;
    if !resp.status().is_success() {
        return Err(format!(
            "sinkronisasi role ke auth ditolak (HTTP {})",
            resp.status().as_u16()
        ));
    }
    Ok(())
}

/// Parse `Authorization: Bearer <token>` and return the token.
pub fn parse_bearer(header: Option<&str>) -> Result<String, AccessError> {
    let header = header.unwrap_or("").trim();
    if header.is_empty() {
        return Err(AccessError::InvalidToken {
            message: "token autentikasi wajib diisi".to_string(),
        });
    }
    let parts: Vec<&str> = header.split_whitespace().collect();
    if parts.len() != 2 || !parts[0].eq_ignore_ascii_case("Bearer") || parts[1].is_empty() {
        return Err(AccessError::InvalidToken {
            message: "format Authorization harus Bearer <token>".to_string(),
        });
    }
    Ok(parts[1].to_string())
}

/// Rocket request guard wrapper. It always succeeds as a guard; handlers call
/// [`AccessAuth::user`] so an auth failure is returned as a proper JSON error
/// response instead of a generic catcher body.
pub struct AccessAuth(Result<AuthUser, AccessError>);

impl AccessAuth {
    pub fn user(self) -> Result<AuthUser, AccessError> {
        self.0
    }
}

#[rocket::async_trait]
impl<'r> FromRequest<'r> for AccessAuth {
    type Error = std::convert::Infallible;

    async fn from_request(req: &'r Request<'_>) -> Outcome<Self, Self::Error> {
        let Some(verifier) = req.rocket().state::<Arc<TokenVerifier>>() else {
            return Outcome::Success(AccessAuth(Err(AccessError::InternalError {
                message: "TokenVerifier belum dikonfigurasi".to_string(),
            })));
        };
        let result = match parse_bearer(req.headers().get_one("Authorization")) {
            Ok(token) => verifier.verify(&token).await,
            Err(err) => Err(err),
        };
        Outcome::Success(AccessAuth(result))
    }
}
