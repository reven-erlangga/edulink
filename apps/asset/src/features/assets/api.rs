//! HTTP API for the asset feature (Rocket routes and DTOs).

use std::io::Cursor;
use std::sync::Arc;

use chrono::{DateTime, Utc};
use rocket::form::{Form, FromForm};
use rocket::fs::TempFile;
use rocket::http::{ContentType, Header, Status};
use rocket::response::{self, Responder, Response};
use rocket::serde::json::Json;
use rocket::tokio::io::AsyncReadExt;
use rocket::{get, post, Request, State};
use serde::Serialize;
use uuid::Uuid;

use crate::error::AppError;
use crate::features::assets::application::service::{AssetService, UploadAssetInput};
use crate::features::assets::domain::asset::{Asset, MediaKind};

#[derive(Clone)]
pub struct AppState {
    pub service: Arc<AssetService>,
}

#[derive(Debug, Serialize)]
pub struct AssetResponse {
    pub id: Uuid,
    pub code: String,
    pub filename: String,
    pub media_kind: MediaKind,
    pub content_type: String,
    pub original_size_bytes: i64,
    pub size_bytes: i64,
    pub width: Option<i32>,
    pub height: Option<i32>,
    pub duration_seconds: Option<f64>,
    pub compressed: bool,
    pub content_url: String,
    pub created_at: DateTime<Utc>,
    pub updated_at: DateTime<Utc>,
}

impl From<Asset> for AssetResponse {
    fn from(asset: Asset) -> Self {
        let content_url = format!("/api/v1/assets/{}/content", asset.code.as_str());
        Self {
            id: asset.id,
            code: asset.code.as_str().to_string(),
            filename: asset.filename,
            media_kind: asset.media_kind,
            content_type: asset.content_type,
            original_size_bytes: asset.original_size_bytes,
            size_bytes: asset.size_bytes,
            width: asset.width,
            height: asset.height,
            duration_seconds: asset.duration_seconds,
            compressed: asset.compressed,
            content_url,
            created_at: asset.created_at,
            updated_at: asset.updated_at,
        }
    }
}

#[derive(Debug, Serialize)]
pub struct HealthResponse {
    pub status: &'static str,
}

#[get("/healthz")]
pub async fn health(state: &State<AppState>) -> Result<Json<HealthResponse>, AppError> {
    state.service.health().await?;
    Ok(Json(HealthResponse { status: "ok" }))
}

#[derive(FromForm)]
pub struct UploadAssetForm<'r> {
    pub file: TempFile<'r>,
    pub compress: Option<String>,
}

#[post("/api/v1/assets", data = "<form>")]
pub async fn upload_asset(
    state: &State<AppState>,
    form: Form<UploadAssetForm<'_>>,
) -> Result<(Status, Json<AssetResponse>), AppError> {
    let form = form.into_inner();
    let filename = form
        .file
        .raw_name()
        .map(|name| name.dangerous_unsafe_unsanitized_raw().as_str().to_string())
        .unwrap_or_else(|| "untitled".to_string());
    let content_type = form
        .file
        .content_type()
        .map(|c| c.to_string())
        .unwrap_or_default();
    let compress = parse_optional_bool(form.compress.as_deref())?;

    let mut bytes = Vec::with_capacity(form.file.len() as usize);
    {
        let mut reader = form
            .file
            .open()
            .await
            .map_err(|e| AppError::Validation(format!("cannot read uploaded file: {e}")))?;
        reader
            .read_to_end(&mut bytes)
            .await
            .map_err(|e| AppError::Validation(format!("cannot read uploaded file: {e}")))?;
    }

    let asset = state
        .service
        .upload(UploadAssetInput {
            filename,
            content_type,
            bytes,
            compress,
        })
        .await?;
    Ok((Status::Created, Json(asset.into())))
}

#[get("/api/v1/assets/<code>")]
pub async fn get_asset(
    state: &State<AppState>,
    code: &str,
) -> Result<Json<AssetResponse>, AppError> {
    let asset = state.service.get(code).await?;
    Ok(Json(asset.into()))
}

#[get("/api/v1/assets/<code>/content")]
pub async fn get_asset_content(
    state: &State<AppState>,
    code: &str,
) -> Result<AssetContent, AppError> {
    let (asset, bytes) = state.service.get_content(code).await?;
    Ok(AssetContent { asset, bytes })
}

#[post("/api/v1/assets/<code>/compress")]
pub async fn compress_asset(
    state: &State<AppState>,
    code: &str,
) -> Result<Json<AssetResponse>, AppError> {
    let asset = state.service.compress(code).await?;
    Ok(Json(asset.into()))
}

/// Binary response for `GET /api/v1/assets/<code>/content`.
pub struct AssetContent {
    asset: Asset,
    bytes: Vec<u8>,
}

impl<'r> Responder<'r, 'static> for AssetContent {
    fn respond_to(self, _req: &'r Request<'_>) -> response::Result<'static> {
        let content_type = self
            .asset
            .content_type
            .parse::<ContentType>()
            .unwrap_or(ContentType::Binary);
        let safe_name = self.asset.filename.replace(['"', '\r', '\n'], "_");
        Response::build()
            .status(Status::Ok)
            .header(content_type)
            .header(Header::new(
                "Content-Disposition",
                format!("inline; filename=\"{safe_name}\""),
            ))
            .header(Header::new(
                "Cache-Control",
                "private, max-age=0, must-revalidate",
            ))
            .sized_body(self.bytes.len(), Cursor::new(self.bytes))
            .ok()
    }
}

fn parse_optional_bool(raw: Option<&str>) -> Result<bool, AppError> {
    match raw.map(|v| v.trim().to_lowercase()) {
        None => Ok(false),
        Some(v) if v.is_empty() => Ok(false),
        Some(v) if matches!(v.as_str(), "1" | "true" | "yes" | "on") => Ok(true),
        Some(v) if matches!(v.as_str(), "0" | "false" | "no" | "off") => Ok(false),
        Some(_) => Err(AppError::Validation(
            "compress must be a boolean (true or false)".into(),
        )),
    }
}
