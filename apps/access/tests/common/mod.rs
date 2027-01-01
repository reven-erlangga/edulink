//! Shared test helpers: config fixture, HS256 token minting, and a minimal
//! Hydra introspection mock server.

#![allow(dead_code)]

use std::sync::{Arc, Mutex};
use std::time::{SystemTime, UNIX_EPOCH};

use access::config::Config;
use base64::engine::general_purpose::URL_SAFE_NO_PAD;
use base64::Engine;
use hmac::{Hmac, Mac};
use serde_json::{json, Value};
use sha2::Sha256;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::TcpListener;
use uuid::Uuid;

pub const TEST_SECRET: &str = "test-access-jwt-secret";
pub const TEST_ISSUER: &str = "edulink";

pub fn test_config() -> Config {
    let mut cfg = Config::default();
    cfg.server.http_addr = "127.0.0.1:0".to_string();
    cfg.auth.jwt_secret = TEST_SECRET.to_string();
    cfg.auth.jwt_issuer = TEST_ISSUER.to_string();
    cfg.auth.jwt_audience = String::new();
    cfg.auth.jwt_leeway_secs = 0;
    cfg.auth.hydra_introspection_url = String::new();
    cfg
}

pub fn unix_now() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap()
        .as_secs() as i64
}

pub fn sign_hs256(secret: &str, claims: &Value) -> String {
    let header = json!({ "alg": "HS256", "typ": "JWT" });
    let header_b64 = URL_SAFE_NO_PAD.encode(serde_json::to_vec(&header).unwrap());
    let payload_b64 = URL_SAFE_NO_PAD.encode(serde_json::to_vec(claims).unwrap());
    let signing_input = format!("{header_b64}.{payload_b64}");
    let mut mac = Hmac::<Sha256>::new_from_slice(secret.as_bytes()).unwrap();
    mac.update(signing_input.as_bytes());
    let signature = URL_SAFE_NO_PAD.encode(mac.finalize().into_bytes());
    format!("{signing_input}.{signature}")
}

/// Mint a legacy HS256 access token compatible with the `access` service.
pub fn token_for(secret: &str, user_id: Uuid, org_id: Uuid, roles: &[&str]) -> String {
    token_with_exp(secret, user_id, org_id, roles, 900)
}

pub fn token_with_exp(
    secret: &str,
    user_id: Uuid,
    org_id: Uuid,
    roles: &[&str],
    expires_in_secs: i64,
) -> String {
    let now = unix_now();
    let claims = json!({
        "typ": "access",
        "sub": user_id.to_string(),
        "org": org_id.to_string(),
        "roles": roles,
        "email": format!("user-{}@example.test", &user_id.to_string()[..8]),
        "name": "Test User",
        "iat": now,
        "exp": now + expires_in_secs,
        "iss": TEST_ISSUER,
    });
    sign_hs256(secret, &claims)
}

pub fn owner_token(user_id: Uuid, org_id: Uuid) -> String {
    token_for(TEST_SECRET, user_id, org_id, &["owner"])
}

pub fn teacher_token(user_id: Uuid, org_id: Uuid) -> String {
    token_for(TEST_SECRET, user_id, org_id, &["teacher"])
}

pub struct MockHydraState {
    pub body: String,
    pub status: u16,
    pub hits: usize,
    pub last_authorization: Option<String>,
    pub last_body: String,
}

pub struct MockHydra {
    pub url: String,
    pub state: Arc<Mutex<MockHydraState>>,
}

impl MockHydra {
    pub fn set_response(&self, status: u16, body: Value) {
        let mut st = self.state.lock().unwrap();
        st.status = status;
        st.body = body.to_string();
    }

    pub fn hits(&self) -> usize {
        self.state.lock().unwrap().hits
    }

    pub fn last_body(&self) -> String {
        self.state.lock().unwrap().last_body.clone()
    }

    pub fn last_authorization(&self) -> Option<String> {
        self.state.lock().unwrap().last_authorization.clone()
    }
}

/// Start a tiny HTTP server that answers Hydra introspection POSTs with the
/// configured JSON body.
pub async fn start_mock_hydra(initial_body: Value) -> MockHydra {
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr = listener.local_addr().unwrap();
    let state = Arc::new(Mutex::new(MockHydraState {
        body: initial_body.to_string(),
        status: 200,
        hits: 0,
        last_authorization: None,
        last_body: String::new(),
    }));
    let server_state = state.clone();
    tokio::spawn(async move {
        loop {
            let Ok((mut socket, _)) = listener.accept().await else {
                break;
            };
            let state = server_state.clone();
            tokio::spawn(async move {
                let mut buf: Vec<u8> = Vec::new();
                let mut tmp = [0u8; 2048];
                let mut header_end: Option<usize> = None;
                let mut content_length = 0usize;
                loop {
                    let n = match socket.read(&mut tmp).await {
                        Ok(0) | Err(_) => break,
                        Ok(n) => n,
                    };
                    buf.extend_from_slice(&tmp[..n]);
                    if header_end.is_none() {
                        if let Some(pos) = find_subslice(&buf, b"\r\n\r\n") {
                            header_end = Some(pos + 4);
                        }
                    }
                    if let Some(end) = header_end {
                        if content_length == 0 {
                            let headers = String::from_utf8_lossy(&buf[..end]).to_lowercase();
                            for line in headers.lines() {
                                if let Some(v) = line.strip_prefix("content-length:") {
                                    content_length = v.trim().parse().unwrap_or(0);
                                }
                            }
                        }
                        if buf.len() >= end + content_length {
                            break;
                        }
                    }
                }
                let Some(end) = header_end else {
                    return;
                };
                let headers = String::from_utf8_lossy(&buf[..end]).to_string();
                let body = String::from_utf8_lossy(&buf[end..]).to_string();
                let (status, response_body) = {
                    let mut st = state.lock().unwrap();
                    st.hits += 1;
                    st.last_authorization = headers
                        .lines()
                        .find(|l| l.to_ascii_lowercase().starts_with("authorization:"))
                        .map(|l| l.to_string());
                    st.last_body = body;
                    (st.status, st.body.clone())
                };
                let reason = if status == 200 { "OK" } else { "Error" };
                let response = format!(
                    "HTTP/1.1 {status} {reason}\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{response_body}",
                    response_body.len()
                );
                let _ = socket.write_all(response.as_bytes()).await;
                let _ = socket.shutdown().await;
            });
        }
    });
    MockHydra {
        url: format!("http://{addr}/admin/oauth2/introspect"),
        state,
    }
}

fn find_subslice(haystack: &[u8], needle: &[u8]) -> Option<usize> {
    haystack
        .windows(needle.len())
        .position(|window| window == needle)
}
