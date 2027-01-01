//! Asset service integration port and adapters. Production uses the gRPC
//! client generated from `api/proto/asset/v1/asset.proto`; tests use an
//! in-memory adapter with the same semantics.

use std::collections::HashMap;
use std::sync::RwLock;
use std::time::Duration;

use async_trait::async_trait;
use tokio::sync::Mutex;
use uuid::Uuid;

use crate::config::AssetConfig;
use crate::proto::asset_service_client::AssetServiceClient;
use crate::proto::{Asset as ProtoAsset, GetAssetRequest, UploadAssetRequest};

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct AssetInfo {
    pub id: String,
    pub code: String,
    pub filename: String,
    pub content_type: String,
    pub size_bytes: i64,
    pub content_url: String,
}

#[derive(Debug, thiserror::Error)]
pub enum AssetError {
    #[error("asset not found: {0}")]
    NotFound(String),
    #[error("invalid asset request: {0}")]
    InvalidArgument(String),
    #[error("asset payload too large: {0}")]
    PayloadTooLarge(String),
    #[error("asset service unavailable: {0}")]
    Unavailable(String),
    #[error("asset service error: {0}")]
    Internal(String),
}

#[async_trait]
pub trait AssetGateway: Send + Sync {
    async fn upload(
        &self,
        filename: &str,
        content_type: &str,
        bytes: Vec<u8>,
        compress: bool,
    ) -> Result<AssetInfo, AssetError>;

    async fn get(&self, code: &str) -> Result<AssetInfo, AssetError>;
}

/// gRPC client for the Asset service using the generated protobuf contract.
pub struct GrpcAssetGateway {
    client: Mutex<AssetServiceClient<tonic::transport::Channel>>,
    timeout: Duration,
    base_url: String,
}

impl GrpcAssetGateway {
    pub fn connect(cfg: &AssetConfig) -> anyhow::Result<Self> {
        let uri = cfg.grpc_url.trim();
        if uri.is_empty() {
            anyhow::bail!("asset.grpc_url is required");
        }
        if !(uri.starts_with("http://") || uri.starts_with("https://")) {
            anyhow::bail!("asset.grpc_url must start with http:// or https://");
        }
        let timeout = Duration::from_secs(cfg.timeout_secs);
        let channel = tonic::transport::Endpoint::from_shared(uri.to_string())?
            .connect_timeout(timeout)
            .timeout(timeout)
            .connect_lazy();
        Ok(Self {
            client: Mutex::new(AssetServiceClient::new(channel)),
            timeout,
            base_url: cfg.base_url.trim().trim_end_matches('/').to_string(),
        })
    }

    async fn upload_inner(
        &self,
        req: UploadAssetRequest,
    ) -> Result<crate::proto::UploadAssetResponse, AssetError> {
        let mut client = self.client.lock().await;
        let resp = tokio::time::timeout(self.timeout, client.upload_asset(req))
            .await
            .map_err(|_| AssetError::Unavailable("waktu permintaan layanan aset habis".into()))?
            .map_err(map_status)?;
        Ok(resp.into_inner())
    }

    async fn get_inner(
        &self,
        req: GetAssetRequest,
    ) -> Result<crate::proto::GetAssetResponse, AssetError> {
        let mut client = self.client.lock().await;
        let resp = tokio::time::timeout(self.timeout, client.get_asset(req))
            .await
            .map_err(|_| AssetError::Unavailable("waktu permintaan layanan aset habis".into()))?
            .map_err(map_status)?;
        Ok(resp.into_inner())
    }
}

#[async_trait]
impl AssetGateway for GrpcAssetGateway {
    async fn upload(
        &self,
        filename: &str,
        content_type: &str,
        bytes: Vec<u8>,
        compress: bool,
    ) -> Result<AssetInfo, AssetError> {
        let resp = self
            .upload_inner(UploadAssetRequest {
                filename: filename.to_string(),
                content_type: content_type.to_string(),
                data: bytes,
                compress,
            })
            .await?;
        let asset = resp
            .asset
            .ok_or_else(|| AssetError::Internal("respons aset kosong".into()))?;
        Ok(asset_info_from_proto(asset, &self.base_url))
    }

    async fn get(&self, code: &str) -> Result<AssetInfo, AssetError> {
        let code = code.trim();
        if code.is_empty() {
            return Err(AssetError::InvalidArgument("kode aset kosong".into()));
        }
        let resp = self
            .get_inner(GetAssetRequest {
                code: code.to_string(),
            })
            .await?;
        let asset = resp
            .asset
            .ok_or_else(|| AssetError::Internal("respons aset kosong".into()))?;
        Ok(asset_info_from_proto(asset, &self.base_url))
    }
}

fn map_status(status: tonic::Status) -> AssetError {
    match status.code() {
        tonic::Code::NotFound => AssetError::NotFound(status.message().to_string()),
        tonic::Code::InvalidArgument => AssetError::InvalidArgument(status.message().to_string()),
        tonic::Code::FailedPrecondition => {
            AssetError::InvalidArgument(status.message().to_string())
        }
        tonic::Code::OutOfRange | tonic::Code::ResourceExhausted => {
            AssetError::PayloadTooLarge(status.message().to_string())
        }
        tonic::Code::Unavailable | tonic::Code::DeadlineExceeded => {
            AssetError::Unavailable("layanan aset tidak tersedia".into())
        }
        _ => AssetError::Internal(status.message().to_string()),
    }
}

fn asset_info_from_proto(asset: ProtoAsset, base_url: &str) -> AssetInfo {
    let base = base_url.trim().trim_end_matches('/');
    let raw_url = if asset.content_url.trim().is_empty() {
        format!("/api/v1/assets/{}/content", asset.code)
    } else {
        asset.content_url
    };
    let content_url =
        if raw_url.starts_with("http://") || raw_url.starts_with("https://") || base.is_empty() {
            raw_url
        } else if raw_url.starts_with('/') {
            format!("{base}{raw_url}")
        } else {
            format!("{base}/{raw_url}")
        };
    AssetInfo {
        id: asset.id,
        code: asset.code,
        filename: asset.filename,
        content_type: asset.content_type,
        size_bytes: asset.size_bytes,
        content_url,
    }
}

/// Gateway that always reports the asset service as unavailable (when
/// `asset.grpc_url` is left empty in local dev).
pub struct UnavailableAssetGateway {
    message: String,
}

impl UnavailableAssetGateway {
    pub fn new(message: impl Into<String>) -> Self {
        Self {
            message: message.into(),
        }
    }
}

#[async_trait]
impl AssetGateway for UnavailableAssetGateway {
    async fn upload(
        &self,
        _filename: &str,
        _content_type: &str,
        _bytes: Vec<u8>,
        _compress: bool,
    ) -> Result<AssetInfo, AssetError> {
        Err(AssetError::Unavailable(self.message.clone()))
    }

    async fn get(&self, _code: &str) -> Result<AssetInfo, AssetError> {
        Err(AssetError::Unavailable(self.message.clone()))
    }
}

struct StoredAsset {
    info: AssetInfo,
    bytes: Vec<u8>,
}

/// In-memory asset adapter used by unit and feature tests. Generates
/// `AST-` Crockford codes just like the asset service and keeps uploaded
/// bytes for assertions.
pub struct MemoryAssetGateway {
    inner: RwLock<HashMap<String, StoredAsset>>,
    base_url: String,
}

impl MemoryAssetGateway {
    pub fn new(base_url: impl Into<String>) -> Self {
        Self {
            inner: RwLock::new(HashMap::new()),
            base_url: base_url.into().trim_end_matches('/').to_string(),
        }
    }

    pub fn count(&self) -> usize {
        self.inner.read().unwrap().len()
    }

    pub fn stored_bytes(&self, code: &str) -> Option<Vec<u8>> {
        self.inner
            .read()
            .unwrap()
            .get(code)
            .map(|s| s.bytes.clone())
    }
}

impl Default for MemoryAssetGateway {
    fn default() -> Self {
        Self::new("http://asset.test")
    }
}

const CODE_ALPHABET: &[u8] = b"0123456789ABCDEFGHJKMNPQRSTVWXYZ";

fn generate_code() -> String {
    let bytes = Uuid::new_v4().into_bytes();
    let mut code = String::with_capacity(16);
    code.push_str("AST-");
    for byte in bytes.iter().take(12) {
        code.push(CODE_ALPHABET[(byte & 0x1f) as usize] as char);
    }
    code
}

fn normalize_content_type(raw: &str) -> String {
    let base = raw.split(';').next().unwrap_or("").trim().to_lowercase();
    if base.is_empty() {
        "application/octet-stream".to_string()
    } else {
        base
    }
}

fn sanitize_filename(raw: &str) -> String {
    let base = raw.rsplit(['/', '\\']).next().unwrap_or("").trim();
    let cleaned: String = base
        .chars()
        .filter(|c| !c.is_control() && *c != '"')
        .collect();
    let cleaned = cleaned.trim();
    if cleaned.is_empty() {
        "untitled".to_string()
    } else {
        cleaned.chars().take(200).collect()
    }
}

#[async_trait]
impl AssetGateway for MemoryAssetGateway {
    async fn upload(
        &self,
        filename: &str,
        content_type: &str,
        bytes: Vec<u8>,
        _compress: bool,
    ) -> Result<AssetInfo, AssetError> {
        if bytes.is_empty() {
            return Err(AssetError::InvalidArgument("file is empty".into()));
        }
        let filename = sanitize_filename(filename);
        let content_type = normalize_content_type(content_type);
        let mut guard = self.inner.write().unwrap();
        let code = loop {
            let candidate = generate_code();
            if !guard.contains_key(&candidate) {
                break candidate;
            }
        };
        let info = AssetInfo {
            id: Uuid::new_v4().to_string(),
            code: code.clone(),
            filename,
            content_type,
            size_bytes: bytes.len() as i64,
            content_url: format!("{}/api/v1/assets/{code}/content", self.base_url),
        };
        guard.insert(
            code.clone(),
            StoredAsset {
                info: info.clone(),
                bytes,
            },
        );
        Ok(info)
    }

    async fn get(&self, code: &str) -> Result<AssetInfo, AssetError> {
        let code = code.trim().to_uppercase();
        if code.is_empty() {
            return Err(AssetError::InvalidArgument("kode aset kosong".into()));
        }
        self.inner
            .read()
            .unwrap()
            .get(&code)
            .map(|s| s.info.clone())
            .ok_or_else(|| AssetError::NotFound("asset not found".into()))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test]
    async fn memory_gateway_uploads_and_resolves_codes() {
        let gw = MemoryAssetGateway::new("http://asset.test/");
        let info = gw
            .upload(
                "../../modul.pdf",
                " Application/PDF; x=1 ",
                b"hello".to_vec(),
                false,
            )
            .await
            .unwrap();
        assert!(info.code.starts_with("AST-"));
        assert_eq!(info.filename, "modul.pdf");
        assert_eq!(info.content_type, "application/pdf");
        assert_eq!(info.size_bytes, 5);
        assert_eq!(
            info.content_url,
            format!("http://asset.test/api/v1/assets/{}/content", info.code)
        );
        assert_eq!(gw.count(), 1);
        assert_eq!(gw.stored_bytes(&info.code).unwrap(), b"hello");

        let fetched = gw.get(&info.code.to_lowercase()).await.unwrap();
        assert_eq!(fetched, info);
        assert!(matches!(
            gw.get("AST-MISSING").await,
            Err(AssetError::NotFound(_))
        ));
        assert!(matches!(
            gw.upload("x.txt", "text/plain", vec![], false).await,
            Err(AssetError::InvalidArgument(_))
        ));
    }

    #[tokio::test]
    async fn unavailable_gateway_returns_unavailable() {
        let gw = UnavailableAssetGateway::new("off");
        assert!(matches!(
            gw.get("AST-AAAAAAAAAAAA").await,
            Err(AssetError::Unavailable(_))
        ));
        assert!(matches!(
            gw.upload("a.txt", "text/plain", b"x".to_vec(), false).await,
            Err(AssetError::Unavailable(_))
        ));
    }

    #[test]
    fn maps_grpc_status_and_asset_urls() {
        assert!(matches!(
            map_status(tonic::Status::not_found("no")),
            AssetError::NotFound(_)
        ));
        assert!(matches!(
            map_status(tonic::Status::invalid_argument("bad")),
            AssetError::InvalidArgument(_)
        ));
        assert!(matches!(
            map_status(tonic::Status::out_of_range("big")),
            AssetError::PayloadTooLarge(_)
        ));
        assert!(matches!(
            map_status(tonic::Status::unavailable("down")),
            AssetError::Unavailable(_)
        ));
        assert!(matches!(
            map_status(tonic::Status::internal("boom")),
            AssetError::Internal(_)
        ));

        let proto = ProtoAsset {
            id: "id".into(),
            code: "AST-AAAAAAAAAAAA".into(),
            filename: "a.txt".into(),
            media_kind: "other".into(),
            content_type: "text/plain".into(),
            original_size_bytes: 1,
            size_bytes: 1,
            width: None,
            height: None,
            duration_seconds: None,
            compressed: false,
            content_url: "/api/v1/assets/AST-AAAAAAAAAAAA/content".into(),
            created_at: String::new(),
            updated_at: String::new(),
        };
        let info = asset_info_from_proto(proto.clone(), "http://localhost:8103/");
        assert_eq!(
            info.content_url,
            "http://localhost:8103/api/v1/assets/AST-AAAAAAAAAAAA/content"
        );
        let relative = asset_info_from_proto(proto, "");
        assert_eq!(
            relative.content_url,
            "/api/v1/assets/AST-AAAAAAAAAAAA/content"
        );
    }
}
