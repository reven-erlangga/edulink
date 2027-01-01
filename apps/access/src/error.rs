//! Application error type shared by the access feature. Each variant maps to a
//! stable machine code and a safe JSON HTTP response body
//! (`{"error": {"code": "...", "message": "..."}}`).

use rocket::http::Status;
use rocket::response::{self, Responder, Response};
use rocket::serde::json::Json;
use rocket::Request;
use serde::Serialize;
use thiserror::Error;

/// Base error type for all access-service errors.
#[derive(Debug, Error)]
pub enum AccessError {
    #[error("Validasi gagal: {message}")]
    ValidationFailed { message: String },

    #[error("Permintaan tidak valid: {message}")]
    BadRequest { message: String },

    #[error("Tidak diotorisasi: {message}")]
    PermissionDenied { message: String },

    #[error("Data tidak ditemukan: {message}")]
    NotFound { message: String },

    #[error("Konflik: {message}")]
    Conflict { message: String },

    #[error("Beban terlalu besar: {message}")]
    PayloadTooLarge { message: String },

    #[error("Layanan tidak tersedia: {message}")]
    ServiceUnavailable { message: String },

    #[error("Penyimpanan gagal: {message}")]
    StorageError { message: String },

    #[error("Token tidak valid: {message}")]
    InvalidToken { message: String },

    #[error("Token kedaluwarsa: {message}")]
    TokenExpired { message: String },

    #[error("Terjadi kesalahan internal: {message}")]
    InternalError { message: String },
}

impl AccessError {
    /// Get the HTTP status code for this error.
    pub fn code(&self) -> u16 {
        match self {
            AccessError::ValidationFailed { .. } => 400,
            AccessError::BadRequest { .. } => 400,
            AccessError::PermissionDenied { .. } => 403,
            AccessError::NotFound { .. } => 404,
            AccessError::Conflict { .. } => 409,
            AccessError::PayloadTooLarge { .. } => 413,
            AccessError::ServiceUnavailable { .. } => 503,
            AccessError::StorageError { .. } => 503,
            AccessError::InvalidToken { .. } => 401,
            AccessError::TokenExpired { .. } => 401,
            AccessError::InternalError { .. } => 500,
        }
    }

    /// Get a human-readable reason phrase for the status code.
    pub fn reason(&self) -> &'static str {
        match self.code() {
            400 => "Bad Request",
            401 => "Unauthorized",
            403 => "Forbidden",
            404 => "Not Found",
            409 => "Conflict",
            413 => "Payload Too Large",
            500 => "Internal Server Error",
            503 => "Service Unavailable",
            _ => "Unknown",
        }
    }

    /// Stable machine-readable error code returned in JSON error bodies.
    pub fn error_code(&self) -> &'static str {
        match self {
            AccessError::ValidationFailed { .. } => "VALIDATION_FAILED",
            AccessError::BadRequest { .. } => "BAD_REQUEST",
            AccessError::PermissionDenied { .. } => "PERMISSION_DENIED",
            AccessError::NotFound { .. } => "NOT_FOUND",
            AccessError::Conflict { .. } => "CONFLICT",
            AccessError::PayloadTooLarge { .. } => "PAYLOAD_TOO_LARGE",
            AccessError::ServiceUnavailable { .. } => "SERVICE_UNAVAILABLE",
            AccessError::StorageError { .. } => "STORAGE_ERROR",
            AccessError::InvalidToken { .. } => "TOKEN_INVALID",
            AccessError::TokenExpired { .. } => "TOKEN_EXPIRED",
            AccessError::InternalError { .. } => "INTERNAL_ERROR",
        }
    }

    /// Rocket HTTP status matching [`AccessError::code`].
    pub fn status(&self) -> Status {
        match self.code() {
            400 => Status::BadRequest,
            401 => Status::Unauthorized,
            403 => Status::Forbidden,
            404 => Status::NotFound,
            409 => Status::Conflict,
            413 => Status::PayloadTooLarge,
            503 => Status::ServiceUnavailable,
            _ => Status::InternalServerError,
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

impl<'r> Responder<'r, 'static> for AccessError {
    fn respond_to(self, req: &'r Request<'_>) -> response::Result<'static> {
        let status = self.status();
        let body = Json(ErrorResponse::new(self.error_code(), self.to_string()));
        Response::build_from(body.respond_to(req)?)
            .status(status)
            .ok()
    }
}

/// JSON 404 catcher for unknown routes.
#[rocket::catch(404)]
pub fn not_found() -> Json<ErrorResponse> {
    Json(ErrorResponse::new("NOT_FOUND", "route not found"))
}

/// JSON 422 catcher for malformed request payloads.
#[rocket::catch(422)]
pub fn unprocessable() -> (Status, Json<ErrorResponse>) {
    (
        Status::UnprocessableEntity,
        Json(ErrorResponse::new(
            "VALIDATION_FAILED",
            "payload permintaan tidak valid",
        )),
    )
}

/// JSON 500 catcher for unhandled errors.
#[rocket::catch(500)]
pub fn internal() -> (Status, Json<ErrorResponse>) {
    (
        Status::InternalServerError,
        Json(ErrorResponse::new(
            "INTERNAL_ERROR",
            "terjadi kesalahan internal",
        )),
    )
}
