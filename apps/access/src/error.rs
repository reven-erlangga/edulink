//! Error types for the Access service.
//!
//! Stable error types for the Access service.
//! Status codes are provided as u16 values for compatibility with Rocket 0.5.

use thiserror::Error;

/// Base error type for all access-service errors.
#[derive(Debug, Error)]
pub enum AccessError {
    #[error("Validasi gagal: {message}")]
    ValidationFailed { message: String },

    #[error("Permintah tidak valid: {message}")]
    BadRequest { message: String },

    #[error("Tidak diotorisasi: {message}")]
    PermissionDenied { message: String },

    #[error("Data tidak ditemukan: {message}")]
    NotFound { message: String },

    #[error("Konflik: {message}")]
    Conflict { message: String },

    #[error("Beban terlalu besar: {message}")]
    PayloadTooLarge { message: String },

    #[error("Tersedia layanan: {message}")]
    ServiceUnavailable { message: String },

    #[error("Simpan gagal: {message}")]
    StorageError { message: String },

    #[error("JWT tidak valid: {message}")]
    InvalidToken { message: String },

    #[error("JWT kadaluarsa: {message}")]
    TokenExpired { message: String },

    #[error("Terjadi kesalahan internal: {message}")]
    InternalError { message: String }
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
}