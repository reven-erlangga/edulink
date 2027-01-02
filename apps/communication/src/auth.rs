//! Token verification and the Rocket request guard that carries the
//! authenticated caller into chat routes.
//!
//! Accepts both token formats used during the strangler migration:
//! - **Legacy HS256 JWT** (`iss=edulink`, `typ=access`, `sub`, `org`) shared
//!   with the backend and the other microservices.
//! - **OAuth2 access token** issued by the `auth` service (Hydra opaque token).
//!   Opaque tokens are verified through `POST auth.auth_introspection_url`
//!   (`/api/v1/auth/introspect`, cached up to 30s).

use std::collections::HashMap;
use std::sync::Mutex;
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};

use base64::engine::general_purpose::URL_SAFE_NO_PAD;
use base64::Engine;
use chrono::{DateTime, Utc};
use hmac::{Hmac, Mac};
use rocket::request::{FromRequest, Outcome};
use rocket::Request;
use serde_json::Value;
use sha2::{Digest, Sha256};
use uuid::Uuid;

use crate::config::AuthConfig;
use crate::error::AppError;

type HmacSha256 = Hmac<Sha256>;

/// Authenticated caller identity derived from a verified access token.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct AuthUser {
    pub user_id: String,
    pub org_id: String,
    pub name: String,
    pub role: String,
    pub photo_url: Option<String>,
}

#[derive(Debug)]
struct AuthIntrospection {
    url: String,
    client_id: String,
    client_secret: String,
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
    default_org_id: String,
    introspection: Option<AuthIntrospection>,
    http: reqwest::Client,
    cache: Mutex<HashMap<String, CacheEntry>>,
}

impl TokenVerifier {
    pub fn new(cfg: &AuthConfig) -> anyhow::Result<Self> {
        if cfg.jwt_secret.trim().is_empty() {
            anyhow::bail!("auth.jwt_secret is required");
        }
        let default_org_id = cfg.default_org_id.trim().to_string();
        if Uuid::parse_str(&default_org_id).is_err() {
            anyhow::bail!("auth.default_org_id must be a UUID");
        }
        let introspection_url = cfg.auth_introspection_url.trim().to_string();
        let introspection = if introspection_url.is_empty() {
            None
        } else {
            if !(introspection_url.starts_with("http://")
                || introspection_url.starts_with("https://"))
            {
                anyhow::bail!("auth.auth_introspection_url must start with http:// or https://");
            }
            Some(AuthIntrospection {
                url: introspection_url,
                client_id: cfg.auth_introspection_client_id.trim().to_string(),
                client_secret: cfg.auth_introspection_client_secret.trim().to_string(),
            })
        };
        let timeout = Duration::from_secs(cfg.auth_introspection_timeout_secs.max(1));
        let http = reqwest::Client::builder()
            .timeout(timeout)
            .build()
            .unwrap_or_else(|_| reqwest::Client::new());
        Ok(Self {
            secret: cfg.jwt_secret.as_bytes().to_vec(),
            issuer: cfg.jwt_issuer.trim().to_string(),
            audience: cfg.jwt_audience.trim().to_string(),
            leeway_secs: cfg.jwt_leeway_secs.max(0),
            default_org_id,
            introspection,
            http,
            cache: Mutex::new(HashMap::new()),
        })
    }

    /// Verify a bearer token and extract the caller identity.
    pub async fn verify(&self, token: &str) -> Result<AuthUser, AppError> {
        if looks_like_hs256_jwt(token) {
            return self.verify_hs256(token);
        }
        match &self.introspection {
            Some(introspection) => self.verify_introspection(introspection, token).await,
            None => Err(invalid_token()),
        }
    }

    fn verify_hs256(&self, token: &str) -> Result<AuthUser, AppError> {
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
            return Err(invalid());
        }
        if let Some(raw) = claims.get("nbf") {
            let nbf = claim_timestamp(Some(raw)).ok_or_else(invalid)?;
            if now + self.leeway_secs < nbf {
                return Err(invalid());
            }
        }
        if !self.issuer.is_empty()
            && first_string(&claims, &["iss"]).as_deref() != Some(self.issuer.as_str())
        {
            return Err(invalid());
        }
        if !self.audience.is_empty() && !claim_audience(claims.get("aud"), &self.audience) {
            return Err(invalid());
        }
        if let Some(typ) = first_string(&claims, &["typ"]) {
            if !typ.is_empty() && typ != "access" {
                return Err(invalid());
            }
        }

        self.user_from_claims(&claims)
    }

    async fn verify_introspection(
        &self,
        introspection: &AuthIntrospection,
        token: &str,
    ) -> Result<AuthUser, AppError> {
        if let Some(user) = self.cached(token) {
            return Ok(user);
        }
        let mut request = self
            .http
            .post(&introspection.url)
            .form(&[("token", token)])
            .header("Accept", "application/json");
        if !introspection.client_id.is_empty() {
            request =
                request.basic_auth(&introspection.client_id, Some(&introspection.client_secret));
        }
        let response = request.send().await.map_err(|err| {
            tracing::warn!(error = %err, "auth introspection request failed");
            AppError::unavailable("layanan autentikasi tidak tersedia")
        })?;
        if !response.status().is_success() {
            return Err(AppError::unavailable("layanan autentikasi tidak tersedia"));
        }
        let data: Value = response.json().await.map_err(|_| invalid_token())?;
        if data.get("active").and_then(Value::as_bool) != Some(true) {
            return Err(invalid_token());
        }

        let now = Utc::now().timestamp();
        let exp = claim_timestamp(data.get("exp"));
        if let Some(exp) = exp {
            if exp <= now {
                return Err(invalid_token());
            }
        }
        let user = self.user_from_claims(&data)?;
        let ttl_secs = match exp {
            Some(exp) => (exp - now).clamp(0, 30),
            None => 30,
        };
        if ttl_secs > 0 {
            self.store_cache(token, &user, Duration::from_secs(ttl_secs as u64));
        }
        Ok(user)
    }

    fn user_from_claims(&self, claims: &Value) -> Result<AuthUser, AppError> {
        let invalid = invalid_token;
        let sub = first_string(claims, &["sub", "user_id"]).ok_or_else(invalid)?;
        Uuid::parse_str(&sub).map_err(|_| invalid())?;

        let mut org =
            first_string(claims, &["org", "org_id", "organization_id"]).unwrap_or_default();
        if org.is_empty() {
            org = self.default_org_id.clone();
        }
        Uuid::parse_str(&org).map_err(|_| invalid())?;

        let roles = claim_roles(claims);
        let mut role = first_string(claims, &["role"])
            .unwrap_or_default()
            .to_lowercase();
        if role.is_empty() {
            role = roles.first().cloned().unwrap_or_else(|| "user".to_string());
        }
        let name =
            first_string(claims, &["name", "full_name"]).unwrap_or_else(|| "Pengguna".to_string());
        let photo_url = first_string(claims, &["picture", "photo_url"]);

        Ok(AuthUser {
            user_id: sub,
            org_id: org,
            name,
            role,
            photo_url,
        })
    }

    fn cached(&self, token: &str) -> Option<AuthUser> {
        let key = cache_key(token);
        let guard = self
            .cache
            .lock()
            .unwrap_or_else(|poisoned| poisoned.into_inner());
        let entry = guard.get(&key)?;
        if entry.expires_at > Instant::now() {
            Some(entry.user.clone())
        } else {
            None
        }
    }

    fn store_cache(&self, token: &str, user: &AuthUser, ttl: Duration) {
        let mut guard = self
            .cache
            .lock()
            .unwrap_or_else(|poisoned| poisoned.into_inner());
        guard.insert(
            cache_key(token),
            CacheEntry {
                expires_at: Instant::now() + ttl,
                user: user.clone(),
            },
        );
    }
}

fn cache_key(token: &str) -> String {
    URL_SAFE_NO_PAD.encode(Sha256::digest(token.as_bytes()))
}

fn invalid_token() -> AppError {
    AppError::unauthorized("token autentikasi tidak valid atau kedaluwarsa")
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

fn claim_scopes(claims: &Value) -> Vec<&Value> {
    let mut scopes = vec![claims];
    for key in ["session", "ext"] {
        if let Some(nested) = claims.get(key) {
            if nested.is_object() {
                scopes.push(nested);
            }
        }
    }
    scopes
}

fn first_string(claims: &Value, keys: &[&str]) -> Option<String> {
    for scope in claim_scopes(claims) {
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

fn claim_roles(claims: &Value) -> Vec<String> {
    let mut out: Vec<String> = Vec::new();
    for scope in claim_scopes(claims) {
        for key in ["roles", "role"] {
            match scope.get(key) {
                Some(Value::Array(items)) => {
                    for item in items {
                        if let Some(raw) = item.as_str() {
                            push_unique_lower(&mut out, raw);
                        }
                    }
                }
                Some(Value::String(raw)) => {
                    for part in raw.split(',') {
                        push_unique_lower(&mut out, part);
                    }
                }
                _ => {}
            }
        }
    }
    out
}

fn push_unique_lower(out: &mut Vec<String>, raw: &str) {
    let s = raw.trim().to_lowercase();
    if !s.is_empty() && !out.iter().any(|v| v == &s) {
        out.push(s);
    }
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

pub fn parse_bearer(header: Option<&str>) -> Result<String, AppError> {
    let header = header.unwrap_or("").trim();
    if header.is_empty() {
        return Err(AppError::unauthorized("token autentikasi wajib diisi"));
    }
    let parts: Vec<&str> = header.split_whitespace().collect();
    if parts.len() != 2 || !parts[0].eq_ignore_ascii_case("Bearer") || parts[1].is_empty() {
        return Err(AppError::unauthorized(
            "format Authorization harus Bearer <token>",
        ));
    }
    Ok(parts[1].to_string())
}

/// Rocket request guard wrapper. It always succeeds as a guard; handlers call
/// [`ChatAuth::user`] so an auth failure is returned as a proper JSON
/// `AppError` response instead of a generic catcher body.
pub struct ChatAuth(Result<AuthUser, AppError>);

impl ChatAuth {
    pub fn user(self) -> Result<AuthUser, AppError> {
        self.0
    }
}

#[rocket::async_trait]
impl<'r> FromRequest<'r> for ChatAuth {
    type Error = std::convert::Infallible;

    async fn from_request(req: &'r Request<'_>) -> Outcome<Self, Self::Error> {
        let result = match parse_bearer(req.headers().get_one("Authorization")) {
            Ok(token) => match req.rocket().state::<std::sync::Arc<TokenVerifier>>() {
                Some(verifier) => verifier.verify(&token).await,
                None => Err(AppError::Internal(
                    "token verifier is not configured".into(),
                )),
            },
            Err(err) => Err(err),
        };
        Outcome::Success(ChatAuth(result))
    }
}

/// Unix seconds helper for tests/tools.
pub fn unix_now() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_secs() as i64)
        .unwrap_or(0)
}

/// Format a timestamp for debug output.
pub fn format_ts(ts: DateTime<Utc>) -> String {
    ts.to_rfc3339()
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::test_support::sign_token;
    use serde_json::json;
    use std::sync::Arc;
    use tokio::io::{AsyncReadExt, AsyncWriteExt};
    use tokio::net::TcpListener;

    fn auth_config() -> AuthConfig {
        AuthConfig {
            jwt_secret: "test-secret".into(),
            jwt_issuer: "edulink".into(),
            jwt_audience: String::new(),
            jwt_leeway_secs: 0,
            default_org_id: "00000000-0000-0000-0000-000000000001".into(),
            auth_introspection_url: String::new(),
            auth_introspection_client_id: String::new(),
            auth_introspection_client_secret: String::new(),
            auth_introspection_timeout_secs: 3,
        }
    }

    fn verifier() -> TokenVerifier {
        TokenVerifier::new(&auth_config()).unwrap()
    }

    fn base_claims() -> Value {
        json!({
            "sub": "11111111-1111-4111-8111-111111111111",
            "org_id": "22222222-2222-4222-8222-222222222222",
            "iss": "edulink",
            "exp": unix_now() + 3600,
            "name": "  Budi  ",
            "role": "Teacher",
            "roles": "teacher,staff",
            "picture": "https://cdn.test/a.png",
        })
    }

    #[tokio::test]
    async fn verifies_valid_token_and_extracts_identity() {
        let token = sign_token(&base_claims(), "test-secret");
        let user = verifier().verify(&token).await.unwrap();
        assert_eq!(user.user_id, "11111111-1111-4111-8111-111111111111");
        assert_eq!(user.org_id, "22222222-2222-4222-8222-222222222222");
        assert_eq!(user.name, "Budi");
        assert_eq!(user.role, "teacher");
        assert_eq!(user.photo_url.as_deref(), Some("https://cdn.test/a.png"));
    }

    #[tokio::test]
    async fn falls_back_to_default_org_when_claim_missing() {
        let mut claims = base_claims();
        claims.as_object_mut().unwrap().remove("org_id");
        let token = sign_token(&claims, "test-secret");
        let user = verifier().verify(&token).await.unwrap();
        assert_eq!(user.org_id, "00000000-0000-0000-0000-000000000001");
    }

    #[tokio::test]
    async fn rejects_missing_or_bad_signature() {
        let token = sign_token(&base_claims(), "test-secret");
        assert!(verifier().verify(&format!("{token}x")).await.is_err());
        let wrong = sign_token(&base_claims(), "other-secret");
        assert!(verifier().verify(&wrong).await.is_err());
        assert!(verifier().verify("not-a-jwt").await.is_err());
    }

    #[tokio::test]
    async fn rejects_expired_token_and_respects_leeway() {
        let mut claims = base_claims();
        claims["exp"] = json!(unix_now() - 3600);
        let token = sign_token(&claims, "test-secret");
        assert!(verifier().verify(&token).await.is_err());

        let mut with_leeway = verifier();
        with_leeway.leeway_secs = 7200;
        assert!(with_leeway.verify(&token).await.is_ok());
    }

    #[tokio::test]
    async fn rejects_wrong_issuer_audience_and_non_access_typ() {
        let mut claims = base_claims();
        claims["iss"] = json!("other");
        assert!(verifier()
            .verify(&sign_token(&claims, "test-secret"))
            .await
            .is_err());

        let mut claims = base_claims();
        claims["typ"] = json!("refresh");
        assert!(verifier()
            .verify(&sign_token(&claims, "test-secret"))
            .await
            .is_err());

        let mut aud_cfg = verifier();
        aud_cfg.audience = "communication".into();
        let mut claims = base_claims();
        claims["aud"] = json!("communication");
        assert!(aud_cfg
            .verify(&sign_token(&claims, "test-secret"))
            .await
            .is_ok());
        claims["aud"] = json!("other");
        assert!(aud_cfg
            .verify(&sign_token(&claims, "test-secret"))
            .await
            .is_err());
    }

    #[tokio::test]
    async fn rejects_invalid_sub_and_org_uuid() {
        let mut claims = base_claims();
        claims["sub"] = json!("not-uuid");
        assert!(verifier()
            .verify(&sign_token(&claims, "test-secret"))
            .await
            .is_err());
        let mut claims = base_claims();
        claims["org"] = json!("not-uuid");
        assert!(verifier()
            .verify(&sign_token(&claims, "test-secret"))
            .await
            .is_err());
    }

    #[test]
    fn parses_bearer_header_variants() {
        assert_eq!(parse_bearer(Some("Bearer abc")).unwrap(), "abc");
        assert_eq!(parse_bearer(Some("bearer  abc ")).unwrap(), "abc");
        assert!(parse_bearer(None).is_err());
        assert!(parse_bearer(Some("Basic abc")).is_err());
        assert!(parse_bearer(Some("Bearer")).is_err());
    }

    async fn start_mock_auth(body: Value) -> (String, Arc<Mutex<String>>, Arc<Mutex<usize>>) {
        let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let addr = listener.local_addr().unwrap();
        let shared_body = Arc::new(Mutex::new(body.to_string()));
        let hits = Arc::new(Mutex::new(0usize));
        let body_for_task = shared_body.clone();
        let hits_for_task = hits.clone();
        tokio::spawn(async move {
            loop {
                let Ok((mut socket, _)) = listener.accept().await else {
                    break;
                };
                let body = body_for_task.clone();
                let hits = hits_for_task.clone();
                tokio::spawn(async move {
                    let mut buf = Vec::new();
                    let mut tmp = [0u8; 1024];
                    loop {
                        let n = match socket.read(&mut tmp).await {
                            Ok(0) | Err(_) => break,
                            Ok(n) => n,
                        };
                        buf.extend_from_slice(&tmp[..n]);
                        if let Some(pos) = buf.windows(4).position(|w| w == b"\r\n\r\n") {
                            if buf.len() > pos + 4 {
                                break;
                            }
                        }
                    }
                    let payload = {
                        let mut count = hits.lock().unwrap();
                        *count += 1;
                        body.lock().unwrap().clone()
                    };
                    let response = format!(
                        "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{}",
                        payload.len(),
                        payload
                    );
                    let _ = socket.write_all(response.as_bytes()).await;
                    let _ = socket.shutdown().await;
                });
            }
        });
        (
            format!("http://{addr}/admin/oauth2/introspect"),
            shared_body,
            hits,
        )
    }

    #[tokio::test]
    async fn verifies_opaque_token_via_auth_introspection_and_caches() {
        let user_id = "11111111-1111-4111-8111-111111111111";
        let org_id = "22222222-2222-4222-8222-222222222222";
        let (url, _, hits) = start_mock_auth(json!({
            "active": true,
            "sub": user_id,
            "org_id": org_id,
            "roles": ["teacher", "staff"],
            "role": "teacher",
            "name": "Budi",
            "email": "budi@example.test",
            "exp": unix_now() + 300
        }))
        .await;
        let mut cfg = auth_config();
        cfg.auth_introspection_url = url;
        let verifier = TokenVerifier::new(&cfg).unwrap();

        let user = verifier.verify("opaque-access-token").await.unwrap();
        assert_eq!(user.user_id, user_id);
        assert_eq!(user.org_id, org_id);
        assert_eq!(user.name, "Budi");
        assert_eq!(user.role, "teacher");
        assert_eq!(*hits.lock().unwrap(), 1);

        // Cached: second verification does not call the auth service again.
        let cached = verifier.verify("opaque-access-token").await.unwrap();
        assert_eq!(cached, user);
        assert_eq!(*hits.lock().unwrap(), 1);
    }

    #[tokio::test]
    async fn rejects_inactive_introspected_token() {
        let (url, _, _) = start_mock_auth(json!({ "active": false })).await;
        let mut cfg = auth_config();
        cfg.auth_introspection_url = url;
        let verifier = TokenVerifier::new(&cfg).unwrap();
        assert!(verifier.verify("opaque-token").await.is_err());
    }

    #[tokio::test]
    async fn rejects_opaque_token_when_introspection_disabled() {
        assert!(verifier().verify("opaque-token").await.is_err());
    }
}
