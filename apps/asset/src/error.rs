//! Application-level error type shared across features. Each error maps to a
//! stable machine code and a safe HTTP response body (no internal details).

use rocket::http::Status;
use rocket::response::{self, Responder, Response};
use rocket::serde::json::Json;
use rocket::Request;
use serde::Serialize;

use crate::features::assets::application::compressor::CompressionError;
use crate::features::assets::domain::repository::RepositoryError;
use crate::features::assets::domain::storage::StorageError;

#[derive(Debug, thiserror::Error)]
pub enum AppError {
    #[error("validation failed: {0}")]
    Validation(String),
    #[error("asset not found")]
    NotFound,
    #[error("asset cannot be compressed: {0}")]
    NotCompressible(String),
    #[error("storage error: {0}")]
    Storage(String),
    #[error("database error: {0}")]
    Database(String),
    #[error("compression failed: {0}")]
    Compression(String),
    #[error("service unavailable: {0}")]
    Unavailable(String),
    #[error("internal error: {0}")]
    Internal(String),
}

impl AppError {
    pub fn status(&self) -> Status {
        match self {
            AppError::Validation(_) => Status::BadRequest,
            AppError::NotFound => Status::NotFound,
            AppError::NotCompressible(_) => Status::UnprocessableEntity,
            AppError::Storage(_)
            | AppError::Database(_)
            | AppError::Compression(_)
            | AppError::Internal(_) => Status::InternalServerError,
            AppError::Unavailable(_) => Status::ServiceUnavailable,
        }
    }

    pub fn code(&self) -> &'static str {
        match self {
            AppError::Validation(_) => "VALIDATION_FAILED",
            AppError::NotFound => "ASSET_NOT_FOUND",
            AppError::NotCompressible(_) => "NOT_COMPRESSIBLE",
            AppError::Storage(_) => "STORAGE_ERROR",
            AppError::Database(_) => "DATABASE_ERROR",
            AppError::Compression(_) => "COMPRESSION_FAILED",
            AppError::Unavailable(_) => "SERVICE_UNAVAILABLE",
            AppError::Internal(_) => "INTERNAL_ERROR",
        }
    }
}

impl From<RepositoryError> for AppError {
    fn from(err: RepositoryError) -> Self {
        match err {
            RepositoryError::Conflict => AppError::Internal("asset code conflict".into()),
            RepositoryError::Backend(msg) => AppError::Database(msg),
        }
    }
}

impl From<StorageError> for AppError {
    fn from(err: StorageError) -> Self {
        match err {
            StorageError::NotFound(key) => AppError::Storage(format!("object not found: {key}")),
            StorageError::Backend(msg) => AppError::Storage(msg),
        }
    }
}

impl From<CompressionError> for AppError {
    fn from(err: CompressionError) -> Self {
        match err {
            CompressionError::Unsupported(msg) => AppError::NotCompressible(msg),
            CompressionError::Processing(msg) => AppError::Compression(msg),
        }
    }
}

#[derive(Debug, Serialize)]
pub struct ErrorBody {
    pub code: &'static str,
    pub message: String,
}

#[derive(Debug, Serialize)]
pub struct ErrorResponse {
    pub error: ErrorBody,
}

impl ErrorResponse {
    pub fn new(code: &'static str, message: impl Into<String>) -> Self {
        Self {
            error: ErrorBody {
                code,
                message: message.into(),
            },
        }
    }
}

impl<'r> Responder<'r, 'static> for AppError {
    fn respond_to(self, _req: &'r Request<'_>) -> response::Result<'static> {
        let status = self.status();
        let code = self.code();
        let message = self.to_string();
        let body = Json(ErrorResponse::new(code, message));
        Response::build_from(body.respond_to(_req)?)
            .status(status)
            .ok()
    }
}

/// JSON 404 catcher for unknown routes.
#[rocket::catch(404)]
pub fn not_found() -> Json<ErrorResponse> {
    Json(ErrorResponse::new("NOT_FOUND", "route not found"))
}

/// JSON 413 catcher for payloads above Rocket's multipart file limit.
#[rocket::catch(413)]
pub fn payload_too_large() -> (Status, Json<ErrorResponse>) {
    (
        Status::PayloadTooLarge,
        Json(ErrorResponse::new(
            "PAYLOAD_TOO_LARGE",
            "upload exceeds the configured maximum size",
        )),
    )
}
