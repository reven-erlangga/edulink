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

pub const MULTIPART_BOUNDARY: &str = "COMMUNICATIONBOUNDARY";

/// Encode a simple multipart/form-data body for the attachment upload endpoint.
pub fn multipart_body(field: &str, filename: &str, content_type: &str, data: &[u8]) -> Vec<u8> {
    let mut body = Vec::new();
    body.extend_from_slice(
        format!(
            "--{MULTIPART_BOUNDARY}\r\nContent-Disposition: form-data; name=\"{field}\"; filename=\"{filename}\"\r\nContent-Type: {content_type}\r\n\r\n"
        )
        .as_bytes(),
    );
    body.extend_from_slice(data);
    body.extend_from_slice(format!("\r\n--{MULTIPART_BOUNDARY}--\r\n").as_bytes());
    body
}

pub fn multipart_content_type() -> String {
    format!("multipart/form-data; boundary={MULTIPART_BOUNDARY}")
}

use std::collections::HashMap;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};

use communication::proto::asset_service_server::{AssetService, AssetServiceServer};
use communication::proto::{
    Asset as ProtoAsset, CompressAssetResponse, GetAssetContentResponse, GetAssetRequest,
    GetAssetResponse, UploadAssetRequest, UploadAssetResponse,
};
use tokio_stream::wrappers::TcpListenerStream;

/// State exposed by the in-process gRPC asset stub so tests can assert that
/// Communication actually called the Asset service over protobuf/gRPC.
#[derive(Default)]
pub struct StubAssetState {
    entries: Mutex<HashMap<String, (ProtoAsset, Vec<u8>)>>,
    counter: AtomicUsize,
    pub uploads: AtomicUsize,
    pub gets: AtomicUsize,
}

impl StubAssetState {
    pub fn stored_bytes(&self, code: &str) -> Option<Vec<u8>> {
        self.entries
            .lock()
            .unwrap()
            .get(code)
            .map(|(_, bytes)| bytes.clone())
    }

    pub fn asset(&self, code: &str) -> Option<ProtoAsset> {
        self.entries
            .lock()
            .unwrap()
            .get(code)
            .map(|(asset, _)| asset.clone())
    }
}

struct StubAssetService {
    state: Arc<StubAssetState>,
}

#[tonic::async_trait]
impl AssetService for StubAssetService {
    async fn upload_asset(
        &self,
        request: tonic::Request<UploadAssetRequest>,
    ) -> Result<tonic::Response<UploadAssetResponse>, tonic::Status> {
        let req = request.into_inner();
        if req.data.is_empty() {
            return Err(tonic::Status::invalid_argument("file is empty"));
        }
        self.state.uploads.fetch_add(1, Ordering::SeqCst);
        let n = self.state.counter.fetch_add(1, Ordering::SeqCst) + 1;
        let code = format!("AST-{n:012}");
        let filename = req
            .filename
            .rsplit(['/', '\\'])
            .next()
            .unwrap_or("lampiran")
            .trim()
            .to_string();
        let filename = if filename.is_empty() {
            "untitled".to_string()
        } else {
            filename
        };
        let content_type = if req.content_type.trim().is_empty() {
            "application/octet-stream".to_string()
        } else {
            req.content_type.trim().to_lowercase()
        };
        let asset = ProtoAsset {
            id: format!("asset-{n}"),
            code: code.clone(),
            filename,
            media_kind: "other".into(),
            content_type,
            original_size_bytes: req.data.len() as i64,
            size_bytes: req.data.len() as i64,
            width: None,
            height: None,
            duration_seconds: None,
            compressed: false,
            content_url: format!("/api/v1/assets/{code}/content"),
            created_at: "2027-01-01T00:00:00Z".into(),
            updated_at: "2027-01-01T00:00:00Z".into(),
        };
        self.state
            .entries
            .lock()
            .unwrap()
            .insert(code, (asset.clone(), req.data));
        Ok(tonic::Response::new(UploadAssetResponse {
            asset: Some(asset),
        }))
    }

    async fn get_asset(
        &self,
        request: tonic::Request<GetAssetRequest>,
    ) -> Result<tonic::Response<GetAssetResponse>, tonic::Status> {
        self.state.gets.fetch_add(1, Ordering::SeqCst);
        let code = request.into_inner().code;
        let asset = self
            .state
            .asset(&code)
            .ok_or_else(|| tonic::Status::not_found("asset not found"))?;
        Ok(tonic::Response::new(GetAssetResponse {
            asset: Some(asset),
        }))
    }

    async fn get_asset_content(
        &self,
        request: tonic::Request<GetAssetRequest>,
    ) -> Result<tonic::Response<GetAssetContentResponse>, tonic::Status> {
        let code = request.into_inner().code;
        let guard = self.state.entries.lock().unwrap();
        let (asset, bytes) = guard
            .get(&code)
            .cloned()
            .ok_or_else(|| tonic::Status::not_found("asset not found"))?;
        Ok(tonic::Response::new(GetAssetContentResponse {
            asset: Some(asset),
            data: bytes,
        }))
    }

    async fn compress_asset(
        &self,
        request: tonic::Request<GetAssetRequest>,
    ) -> Result<tonic::Response<CompressAssetResponse>, tonic::Status> {
        let code = request.into_inner().code;
        let asset = self
            .state
            .asset(&code)
            .ok_or_else(|| tonic::Status::not_found("asset not found"))?;
        Ok(tonic::Response::new(CompressAssetResponse {
            asset: Some(asset),
        }))
    }
}

/// Start an in-process gRPC AssetService stub on an ephemeral port.
pub async fn start_asset_stub() -> (String, Arc<StubAssetState>, tokio::task::JoinHandle<()>) {
    let state = Arc::new(StubAssetState::default());
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr = listener.local_addr().unwrap();
    let service = StubAssetService {
        state: state.clone(),
    };
    let handle = tokio::spawn(async move {
        let _ = tonic::transport::Server::builder()
            .add_service(AssetServiceServer::new(service))
            .serve_with_incoming(TcpListenerStream::new(listener))
            .await;
    });
    (format!("http://{addr}"), state, handle)
}
