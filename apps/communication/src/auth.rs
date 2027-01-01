//! HS256 JWT verification and the Rocket request guard that carries the
//! authenticated caller into chat routes.

use std::time::{SystemTime, UNIX_EPOCH};

use base64::engine::general_purpose::URL_SAFE_NO_PAD;
use base64::Engine;
use chrono::{DateTime, Utc};
use hmac::{Hmac, Mac};
use rocket::request::{FromRequest, Outcome};
use rocket::Request;
use serde_json::Value;
use sha2::Sha256;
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

/// Verifies HS256 access tokens using the shared EduLink secret/issuer.
#[derive(Clone)]
pub struct TokenVerifier {
    secret: Vec<u8>,
    issuer: String,
    audience: String,
    leeway_secs: i64,
    default_org_id: String,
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
        Ok(Self {
            secret: cfg.jwt_secret.as_bytes().to_vec(),
            issuer: cfg.jwt_issuer.trim().to_string(),
            audience: cfg.jwt_audience.trim().to_string(),
            leeway_secs: cfg.jwt_leeway_secs.max(0),
            default_org_id,
        })
    }

    /// Verify a bearer token and extract the caller identity.
    pub fn verify(&self, token: &str) -> Result<AuthUser, AppError> {
        let invalid = || AppError::unauthorized("token autentikasi tidak valid atau kedaluwarsa");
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
        let obj = claims.as_object().ok_or_else(invalid)?;

        let now = Utc::now().timestamp();
        let exp = claim_timestamp(obj.get("exp")).ok_or_else(invalid)?;
        if now > exp + self.leeway_secs {
            return Err(invalid());
        }
        if let Some(raw) = obj.get("nbf") {
            let nbf = claim_timestamp(Some(raw)).ok_or_else(invalid)?;
            if now + self.leeway_secs < nbf {
                return Err(invalid());
            }
        }
        if !self.issuer.is_empty() && claim_str(obj.get("iss")).as_deref() != Some(&self.issuer) {
            return Err(invalid());
        }
        if !self.audience.is_empty() && !claim_audience(obj.get("aud"), &self.audience) {
            return Err(invalid());
        }
        if let Some(typ) = claim_str(obj.get("typ")) {
            if !typ.is_empty() && typ != "access" {
                return Err(invalid());
            }
        }

        let sub = claim_str(obj.get("sub")).ok_or_else(invalid)?;
        Uuid::parse_str(&sub).map_err(|_| invalid())?;

        let mut org = claim_str(obj.get("org"))
            .or_else(|| claim_str(obj.get("org_id")))
            .or_else(|| claim_str(obj.get("organization_id")))
            .unwrap_or_default();
        if org.is_empty() {
            org = self.default_org_id.clone();
        }
        Uuid::parse_str(&org).map_err(|_| invalid())?;

        let roles = claim_list(obj, &["roles", "role"]);
        let mut role = claim_str(obj.get("role"))
            .unwrap_or_default()
            .to_lowercase();
        if role.is_empty() {
            role = roles.first().cloned().unwrap_or_else(|| "user".to_string());
        }
        let name = claim_str(obj.get("name"))
            .or_else(|| claim_str(obj.get("full_name")))
            .filter(|s| !s.is_empty())
            .unwrap_or_else(|| "Pengguna".to_string());
        let photo_url = claim_str(obj.get("picture"))
            .or_else(|| claim_str(obj.get("photo_url")))
            .filter(|s| !s.is_empty());

        Ok(AuthUser {
            user_id: sub,
            org_id: org,
            name,
            role,
            photo_url,
        })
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

fn claim_timestamp(raw: Option<&Value>) -> Option<i64> {
    match raw? {
        Value::Number(n) => n.as_i64().or_else(|| n.as_f64().map(|f| f as i64)),
        Value::String(s) => s.trim().parse::<i64>().ok(),
        _ => None,
    }
}

fn claim_str(raw: Option<&Value>) -> Option<String> {
    raw.and_then(Value::as_str)
        .map(|s| s.trim().to_string())
        .filter(|s| !s.is_empty())
}

fn claim_list(obj: &serde_json::Map<String, Value>, keys: &[&str]) -> Vec<String> {
    let mut out = Vec::new();
    for key in keys {
        match obj.get(*key) {
            Some(Value::Array(items)) => {
                for item in items {
                    if let Some(s) = item.as_str() {
                        push_unique_lower(&mut out, s);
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
    out
}

fn push_unique_lower(out: &mut Vec<String>, raw: &str) {
    let s = raw.trim().to_lowercase();
    if !s.is_empty() && !out.iter().any(|v| v == &s) {
        out.push(s);
    }
}

fn claim_audience(raw: Option<&Value>, expected: &str) -> bool {
    match raw {
        Some(Value::String(s)) => s == expected,
        Some(Value::Array(items)) => items.iter().any(|v| v.as_str() == Some(expected)),
        _ => false,
    }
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
        let result = (|| {
            let header = req.headers().get_one("Authorization");
            let token = parse_bearer(header)?;
            let verifier = req
                .rocket()
                .state::<std::sync::Arc<TokenVerifier>>()
                .ok_or_else(|| AppError::Internal("token verifier is not configured".into()))?;
            verifier.verify(&token)
        })();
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

    fn verifier() -> TokenVerifier {
        TokenVerifier::new(&AuthConfig {
            jwt_secret: "test-secret".into(),
            jwt_issuer: "edulink".into(),
            jwt_audience: String::new(),
            jwt_leeway_secs: 0,
            default_org_id: "00000000-0000-0000-0000-000000000001".into(),
        })
        .unwrap()
    }

    fn base_claims() -> Value {
        serde_json::json!({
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

    #[test]
    fn verifies_valid_token_and_extracts_identity() {
        let token = sign_token(&base_claims(), "test-secret");
        let user = verifier().verify(&token).unwrap();
        assert_eq!(user.user_id, "11111111-1111-4111-8111-111111111111");
        assert_eq!(user.org_id, "22222222-2222-4222-8222-222222222222");
        assert_eq!(user.name, "Budi");
        assert_eq!(user.role, "teacher");
        assert_eq!(user.photo_url.as_deref(), Some("https://cdn.test/a.png"));
    }

    #[test]
    fn falls_back_to_default_org_when_claim_missing() {
        let mut claims = base_claims();
        claims.as_object_mut().unwrap().remove("org_id");
        let token = sign_token(&claims, "test-secret");
        let user = verifier().verify(&token).unwrap();
        assert_eq!(user.org_id, "00000000-0000-0000-0000-000000000001");
    }

    #[test]
    fn rejects_missing_or_bad_signature() {
        let token = sign_token(&base_claims(), "test-secret");
        assert!(verifier().verify(&format!("{token}x")).is_err());
        let wrong = sign_token(&base_claims(), "other-secret");
        assert!(verifier().verify(&wrong).is_err());
        assert!(verifier().verify("not-a-jwt").is_err());
    }

    #[test]
    fn rejects_expired_token_and_respects_leeway() {
        let mut claims = base_claims();
        claims["exp"] = serde_json::json!(unix_now() - 3600);
        let token = sign_token(&claims, "test-secret");
        assert!(verifier().verify(&token).is_err());

        let mut with_leeway = verifier();
        with_leeway.leeway_secs = 7200;
        assert!(with_leeway.verify(&token).is_ok());
    }

    #[test]
    fn rejects_wrong_issuer_audience_and_non_access_typ() {
        let mut claims = base_claims();
        claims["iss"] = serde_json::json!("other");
        assert!(verifier()
            .verify(&sign_token(&claims, "test-secret"))
            .is_err());

        let mut claims = base_claims();
        claims["typ"] = serde_json::json!("refresh");
        assert!(verifier()
            .verify(&sign_token(&claims, "test-secret"))
            .is_err());

        let mut aud_cfg = verifier();
        aud_cfg.audience = "communication".into();
        let mut claims = base_claims();
        claims["aud"] = serde_json::json!("communication");
        assert!(aud_cfg.verify(&sign_token(&claims, "test-secret")).is_ok());
        claims["aud"] = serde_json::json!("other");
        assert!(aud_cfg.verify(&sign_token(&claims, "test-secret")).is_err());
    }

    #[test]
    fn rejects_invalid_sub_and_org_uuid() {
        let mut claims = base_claims();
        claims["sub"] = serde_json::json!("not-uuid");
        assert!(verifier()
            .verify(&sign_token(&claims, "test-secret"))
            .is_err());
        let mut claims = base_claims();
        claims["org"] = serde_json::json!("not-uuid");
        assert!(verifier()
            .verify(&sign_token(&claims, "test-secret"))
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
}
