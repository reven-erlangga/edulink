//! Image compression strategy: downscale to the configured maximum dimension
//! and re-encode with the configured quality.

use async_trait::async_trait;
use image::codecs::jpeg::JpegEncoder;
use image::codecs::png::{CompressionType, FilterType as PngFilterType, PngEncoder};
use image::codecs::webp::WebPEncoder;
use image::imageops::FilterType;
use image::{DynamicImage, ImageFormat};

use crate::features::assets::application::compressor::{
    CompressionError, CompressionInput, CompressionOutput, CompressionPolicy, Compressor,
};
use crate::features::assets::domain::asset::MediaKind;

#[derive(Default)]
pub struct ImageCompressor;

impl ImageCompressor {
    pub fn new() -> Self {
        Self
    }
}

#[async_trait]
impl Compressor for ImageCompressor {
    fn kind(&self) -> MediaKind {
        MediaKind::Image
    }

    async fn compress(
        &self,
        input: CompressionInput,
        policy: &CompressionPolicy,
    ) -> Result<CompressionOutput, CompressionError> {
        let quality = policy.image_quality;
        let max_dimension = policy.image_max_dimension;
        tokio::task::spawn_blocking(move || compress_blocking(&input.bytes, quality, max_dimension))
            .await
            .map_err(|e| CompressionError::Processing(format!("image task failed: {e}")))?
    }
}

fn compress_blocking(
    bytes: &[u8],
    quality: u8,
    max_dimension: u32,
) -> Result<CompressionOutput, CompressionError> {
    let format = image::guess_format(bytes)
        .map_err(|e| CompressionError::Unsupported(format!("unknown image format: {e}")))?;
    let image = image::load_from_memory_with_format(bytes, format)
        .map_err(|e| CompressionError::Processing(format!("decode image failed: {e}")))?;

    let (src_w, src_h) = (image.width(), image.height());
    if src_w == 0 || src_h == 0 {
        return Err(CompressionError::Processing("image has no pixels".into()));
    }

    let resized = if max_dimension > 0 && (src_w > max_dimension || src_h > max_dimension) {
        image.resize(max_dimension, max_dimension, FilterType::Lanczos3)
    } else {
        image
    };
    let (width, height) = (resized.width(), resized.height());

    let (out_bytes, out_content_type) = match format {
        ImageFormat::Png => {
            let mut out = Vec::new();
            resized
                .write_with_encoder(PngEncoder::new_with_quality(
                    &mut out,
                    CompressionType::Best,
                    PngFilterType::Adaptive,
                ))
                .map_err(|e| CompressionError::Processing(format!("encode png failed: {e}")))?;
            (out, "image/png".to_string())
        }
        ImageFormat::WebP => {
            let mut out = Vec::new();
            resized
                .write_with_encoder(WebPEncoder::new_lossless(&mut out))
                .map_err(|e| CompressionError::Processing(format!("encode webp failed: {e}")))?;
            (out, "image/webp".to_string())
        }
        _ => {
            let mut out = Vec::new();
            encode_jpeg(&resized, &mut out, quality)?;
            (out, "image/jpeg".to_string())
        }
    };

    Ok(CompressionOutput {
        bytes: out_bytes,
        content_type: out_content_type,
        width: Some(width),
        height: Some(height),
        duration_seconds: None,
    })
}

fn encode_jpeg(
    image: &DynamicImage,
    out: &mut Vec<u8>,
    quality: u8,
) -> Result<(), CompressionError> {
    let mut encoder = JpegEncoder::new_with_quality(out, quality.clamp(1, 100));
    encoder
        .encode_image(image)
        .map_err(|e| CompressionError::Processing(format!("encode jpeg failed: {e}")))
}

#[cfg(test)]
mod tests {
    use super::*;
    use image::{ImageBuffer, Rgb, RgbImage};

    fn policy(quality: u8, max_dimension: u32) -> CompressionPolicy {
        CompressionPolicy {
            image_quality: quality,
            image_max_dimension: max_dimension,
            video_crf: 28,
            video_preset: "veryfast".into(),
            video_max_height: 720,
            video_audio_bitrate: "96k".into(),
            ffmpeg_bin: "ffmpeg".into(),
            ffprobe_bin: "ffprobe".into(),
        }
    }

    fn sample_png(width: u32, height: u32) -> Vec<u8> {
        let mut img: RgbImage = ImageBuffer::new(width, height);
        for (x, y, px) in img.enumerate_pixels_mut() {
            *px = Rgb([(x % 256) as u8, (y % 256) as u8, ((x + y) % 256) as u8]);
        }
        let mut out = Vec::new();
        image::DynamicImage::ImageRgb8(img)
            .write_to(&mut std::io::Cursor::new(&mut out), ImageFormat::Png)
            .unwrap();
        out
    }

    fn sample_jpeg(width: u32, height: u32, quality: u8) -> Vec<u8> {
        let mut img: RgbImage = ImageBuffer::new(width, height);
        // Pseudo-random noise compresses poorly at high quality, so the
        // quality drop produces a clearly smaller output.
        let mut seed: u32 = 123456789;
        for px in img.pixels_mut() {
            seed = seed.wrapping_mul(1664525).wrapping_add(1013904223);
            *px = Rgb([(seed >> 16) as u8, (seed >> 8) as u8, seed as u8]);
        }
        let mut out = Vec::new();
        let mut encoder = JpegEncoder::new_with_quality(&mut out, quality);
        encoder.encode_image(&img).unwrap();
        out
    }

    #[tokio::test]
    async fn downscales_png_to_max_dimension() {
        let png = sample_png(800, 400);
        let out = ImageCompressor::new()
            .compress(
                CompressionInput {
                    bytes: png,
                    content_type: "image/png".into(),
                    filename: "sample.png".into(),
                },
                &policy(80, 200),
            )
            .await
            .unwrap();
        assert_eq!(out.content_type, "image/png");
        assert_eq!(out.width, Some(200));
        assert_eq!(out.height, Some(100));
        let decoded = image::load_from_memory(&out.bytes).unwrap();
        assert_eq!((decoded.width(), decoded.height()), (200, 100));
    }

    #[tokio::test]
    async fn jpeg_compression_reduces_size() {
        let jpeg = sample_jpeg(640, 480, 95);
        let out = ImageCompressor::new()
            .compress(
                CompressionInput {
                    bytes: jpeg.clone(),
                    content_type: "image/jpeg".into(),
                    filename: "sample.jpg".into(),
                },
                &policy(30, 1920),
            )
            .await
            .unwrap();
        assert_eq!(out.content_type, "image/jpeg");
        assert!(out.bytes.len() < jpeg.len(), "expected smaller jpeg");
        assert_eq!((out.width, out.height), (Some(640), Some(480)));
    }

    #[tokio::test]
    async fn rejects_non_image_bytes() {
        let err = ImageCompressor::new()
            .compress(
                CompressionInput {
                    bytes: b"not an image".to_vec(),
                    content_type: "image/jpeg".into(),
                    filename: "x.jpg".into(),
                },
                &policy(80, 100),
            )
            .await
            .unwrap_err();
        assert!(matches!(err, CompressionError::Unsupported(_)));
    }
}
