//! Shared test helpers: deterministic identities and HS256 JWT signing.

#![allow(dead_code)]

use base64::engine::general_purpose::URL_SAFE_NO_PAD;
use base64::Engine;
use hmac::{Hmac, Mac};
use serde_json::{json, Value};
use sha2::Sha256;

type HmacSha256 = Hmac<Sha256>;

pub const SECRET: &str = "test-communication-secret";
pub const ORG_A: &str = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
pub const ORG_B: &str = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";
pub const ALICE: &str = "11111111-1111-4111-8111-111111111111";
pub const BOB: &str = "22222222-2222-4222-8222-222222222222";
pub const CAROL: &str = "33333333-3333-4333-8333-333333333333";
pub const DAVE: &str = "44444444-4444-4444-8444-444444444444";

pub fn unix_now() -> i64 {
    std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .unwrap()
        .as_secs() as i64
}

pub fn sign_claims(claims: &Value, secret: &str) -> String {
    let header = json!({ "alg": "HS256", "typ": "JWT" });
    let header_b64 = URL_SAFE_NO_PAD.encode(header.to_string().as_bytes());
    let payload_b64 = URL_SAFE_NO_PAD.encode(claims.to_string().as_bytes());
    let signing_input = format!("{header_b64}.{payload_b64}");
    let mut mac = HmacSha256::new_from_slice(secret.as_bytes()).unwrap();
    mac.update(signing_input.as_bytes());
    let sig = URL_SAFE_NO_PAD.encode(mac.finalize().into_bytes());
    format!("{signing_input}.{sig}")
}

pub fn token_for(user_id: &str, org_id: &str, name: &str, role: &str) -> String {
    sign_claims(
        &json!({
            "sub": user_id,
            "org_id": org_id,
            "iss": "edulink",
            "exp": unix_now() + 3600,
            "name": name,
            "role": role,
            "roles": format!("{role},user"),
        }),
        SECRET,
    )
}

pub fn alice() -> String {
    token_for(ALICE, ORG_A, "Alice", "teacher")
}

pub fn bob() -> String {
    token_for(BOB, ORG_A, "Bob", "student")
}

pub fn carol() -> String {
    token_for(CAROL, ORG_A, "Carol", "parent")
}

pub fn dave() -> String {
    token_for(DAVE, ORG_A, "Dave", "staff")
}

pub fn outsider() -> String {
    token_for(CAROL, ORG_B, "Carol Lain", "teacher")
}
