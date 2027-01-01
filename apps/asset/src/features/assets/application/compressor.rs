//! Compression strategy port and registry. Each media kind maps to one
//! `Compressor` implementation (strategy pattern): images use the pure-Rust
//! `image` encoder, videos use ffmpeg. Policies come from configuration, never
//! from hardcoded values in the service logic.

use async_trait::async_trait;

use crate::config::CompressionConfig;
use crate::features::assets::domain::asset::MediaKind;

#[derive(Debug, Clone)]
pub struct CompressionPolicy {
    pub image_quality: u8,
    pub image_max_dimension: u32,
    pub video_crf: u8,
    pub video_preset: String,
    pub video_max_height: u32,
    pub video_audio_bitrate: String,
    pub ffmpeg_bin: String,
    pub ffprobe_bin: String,
}

impl From<&CompressionConfig> for CompressionPolicy {
    fn from(cfg: &CompressionConfig) -> Self {
        Self {
            image_quality: cfg.image_quality,
            image_max_dimension: cfg.image_max_dimension,
            video_crf: cfg.video_crf,
            video_preset: cfg.video_preset.clone(),
            video_max_height: cfg.video_max_height,
            video_audio_bitrate: cfg.video_audio_bitrate.clone(),
            ffmpeg_bin: cfg.ffmpeg_bin.clone(),
            ffprobe_bin: cfg.ffprobe_bin.clone(),
        }
    }
}

#[derive(Debug, Clone)]
pub struct CompressionInput {
    pub bytes: Vec<u8>,
    pub content_type: String,
    pub filename: String,
}

#[derive(Debug, Clone)]
pub struct CompressionOutput {
    pub bytes: Vec<u8>,
    pub content_type: String,
    pub width: Option<u32>,
    pub height: Option<u32>,
    pub duration_seconds: Option<f64>,
}

#[derive(Debug, thiserror::Error)]
pub enum CompressionError {
    #[error("unsupported media: {0}")]
    Unsupported(String),
    #[error("compression processing failed: {0}")]
    Processing(String),
}

#[async_trait]
pub trait Compressor: Send + Sync {
    fn kind(&self) -> MediaKind;

    async fn compress(
        &self,
        input: CompressionInput,
        policy: &CompressionPolicy,
    ) -> Result<CompressionOutput, CompressionError>;
}

/// Selects the compressor strategy for a media kind.
#[derive(Default)]
pub struct CompressionRegistry {
    compressors: Vec<Box<dyn Compressor>>,
}

impl CompressionRegistry {
    pub fn new(compressors: Vec<Box<dyn Compressor>>) -> Self {
        Self { compressors }
    }

    pub fn supports(&self, kind: MediaKind) -> bool {
        self.compressors.iter().any(|c| c.kind() == kind)
    }

    pub async fn compress(
        &self,
        kind: MediaKind,
        input: CompressionInput,
        policy: &CompressionPolicy,
    ) -> Result<CompressionOutput, CompressionError> {
        let compressor = self
            .compressors
            .iter()
            .find(|c| c.kind() == kind)
            .ok_or_else(|| CompressionError::Unsupported(format!("{:?}", kind)))?;
        compressor.compress(input, policy).await
    }
}
