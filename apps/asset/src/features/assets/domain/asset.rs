//! Asset domain entity and value objects.

use std::fmt;
use std::str::FromStr;

use chrono::{DateTime, Utc};
use serde::{Deserialize, Serialize};
use uuid::Uuid;

/// Crockford Base32 alphabet (32 symbols, without ambiguous I, L, O, U).
const CODE_ALPHABET: &[u8] = b"0123456789ABCDEFGHJKMNPQRSTVWXYZ";
const CODE_PREFIX: &str = "AST-";
const CODE_RANDOM_LEN: usize = 12;

/// Unique, human-friendly asset code (for example `AST-7K3M9QW2XZ4B`).
#[derive(Debug, Clone, PartialEq, Eq, Hash, Serialize)]
#[serde(transparent)]
pub struct UniqueCode(String);

impl UniqueCode {
    /// Generate a random code from UUID v4 bytes.
    pub fn generate() -> Self {
        let bytes = Uuid::new_v4().into_bytes();
        let mut out = String::with_capacity(CODE_PREFIX.len() + CODE_RANDOM_LEN);
        out.push_str(CODE_PREFIX);
        for byte in bytes.iter().take(CODE_RANDOM_LEN) {
            out.push(CODE_ALPHABET[(byte & 0x1f) as usize] as char);
        }
        Self(out)
    }

    /// Parse and normalize an externally supplied code.
    pub fn parse(raw: &str) -> Option<Self> {
        let normalized = raw.trim().to_uppercase();
        if !normalized.starts_with(CODE_PREFIX)
            || normalized.len() != CODE_PREFIX.len() + CODE_RANDOM_LEN
        {
            return None;
        }
        let suffix = &normalized[CODE_PREFIX.len()..];
        if suffix.bytes().all(|b| CODE_ALPHABET.contains(&b)) {
            Some(Self(normalized))
        } else {
            None
        }
    }

    pub fn as_str(&self) -> &str {
        &self.0
    }
}

impl fmt::Display for UniqueCode {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.0)
    }
}

impl FromStr for UniqueCode {
    type Err = ();

    fn from_str(s: &str) -> Result<Self, Self::Err> {
        Self::parse(s).ok_or(())
    }
}

/// Top-level media category that decides which compressor strategy applies.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum MediaKind {
    Image,
    Video,
    Other,
}

impl MediaKind {
    pub fn as_str(self) -> &'static str {
        match self {
            MediaKind::Image => "image",
            MediaKind::Video => "video",
            MediaKind::Other => "other",
        }
    }

    pub fn from_db(raw: &str) -> Option<Self> {
        match raw {
            "image" => Some(MediaKind::Image),
            "video" => Some(MediaKind::Video),
            "other" => Some(MediaKind::Other),
            _ => None,
        }
    }

    /// Detect media kind from MIME content type, falling back to extension.
    pub fn detect(content_type: &str, filename: &str) -> Self {
        let mime = content_type
            .split(';')
            .next()
            .unwrap_or("")
            .trim()
            .to_lowercase();
        if mime.starts_with("image/") {
            return MediaKind::Image;
        }
        if mime.starts_with("video/") {
            return MediaKind::Video;
        }
        if !mime.is_empty() && mime != "application/octet-stream" {
            return MediaKind::Other;
        }
        let ext = filename.rsplit('.').next().unwrap_or("").to_lowercase();
        match ext.as_str() {
            "jpg" | "jpeg" | "png" | "gif" | "webp" | "bmp" | "tif" | "tiff" | "avif" | "heic" => {
                MediaKind::Image
            }
            "mp4" | "m4v" | "webm" | "mov" | "mkv" | "avi" | "mpeg" | "mpg" => MediaKind::Video,
            _ => MediaKind::Other,
        }
    }
}

/// Stored asset metadata. Binary content lives in object storage under
/// `storage_key`; this record is the source of truth for lookup by code.
#[derive(Debug, Clone)]
pub struct Asset {
    pub id: Uuid,
    pub code: UniqueCode,
    pub filename: String,
    pub media_kind: MediaKind,
    pub content_type: String,
    pub storage_key: String,
    pub original_size_bytes: i64,
    pub size_bytes: i64,
    pub width: Option<i32>,
    pub height: Option<i32>,
    pub duration_seconds: Option<f64>,
    pub compressed: bool,
    pub created_at: DateTime<Utc>,
    pub updated_at: DateTime<Utc>,
}

impl Asset {
    /// Build a new asset record with a freshly generated id and timestamps.
    #[allow(clippy::too_many_arguments)]
    pub fn new(
        code: UniqueCode,
        filename: String,
        media_kind: MediaKind,
        content_type: String,
        storage_key: String,
        original_size_bytes: i64,
        size_bytes: i64,
    ) -> Self {
        let now = Utc::now();
        Self {
            id: Uuid::new_v4(),
            code,
            filename,
            media_kind,
            content_type,
            storage_key,
            original_size_bytes,
            size_bytes,
            width: None,
            height: None,
            duration_seconds: None,
            compressed: false,
            created_at: now,
            updated_at: now,
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn generated_codes_are_unique_and_parseable() {
        let a = UniqueCode::generate();
        let b = UniqueCode::generate();
        assert_ne!(a, b);
        assert!(a.as_str().starts_with("AST-"));
        assert_eq!(a.as_str().len(), 16);
        assert_eq!(UniqueCode::parse(a.as_str()), Some(a));
        assert_eq!(
            UniqueCode::parse(&format!("  {}  ", b.as_str().to_lowercase())),
            Some(b)
        );
    }

    #[test]
    fn rejects_malformed_codes() {
        assert!(UniqueCode::parse("").is_none());
        assert!(UniqueCode::parse("AST-SHORT").is_none());
        assert!(UniqueCode::parse("AST-IIIIIIIIIIII").is_none()); // I not in alphabet
        assert!(UniqueCode::parse("XXX-ABCDEFGHJKM").is_none());
    }

    #[test]
    fn detects_media_kind_from_mime_and_extension() {
        assert_eq!(MediaKind::detect("image/jpeg", "x.bin"), MediaKind::Image);
        assert_eq!(
            MediaKind::detect("video/mp4; codecs=avc1", "x"),
            MediaKind::Video
        );
        assert_eq!(
            MediaKind::detect("application/octet-stream", "photo.PNG"),
            MediaKind::Image
        );
        assert_eq!(MediaKind::detect("", "clip.mov"), MediaKind::Video);
        assert_eq!(
            MediaKind::detect("text/plain", "notes.txt"),
            MediaKind::Other
        );
        assert_eq!(
            MediaKind::detect("application/octet-stream", "blob"),
            MediaKind::Other
        );
    }
}
