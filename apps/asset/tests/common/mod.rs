//! Shared test helpers: generated media fixtures and multipart encoding.

#![allow(dead_code)]

use std::io::Cursor;
use std::process::Command;

use image::codecs::jpeg::JpegEncoder;
use image::{ImageBuffer, ImageFormat, Rgb, RgbImage};

/// Deterministic noise-filled JPEG that shrinks clearly when quality drops.
pub fn sample_jpeg(width: u32, height: u32, quality: u8) -> Vec<u8> {
    let mut img: RgbImage = ImageBuffer::new(width, height);
    let mut seed: u32 = 987654321;
    for px in img.pixels_mut() {
        seed = seed.wrapping_mul(1664525).wrapping_add(1013904223);
        *px = Rgb([(seed >> 16) as u8, (seed >> 8) as u8, seed as u8]);
    }
    let mut out = Vec::new();
    let mut encoder = JpegEncoder::new_with_quality(&mut out, quality);
    encoder.encode_image(&img).unwrap();
    out
}

/// Gradient PNG used to verify downscaling and lossless re-encoding.
pub fn sample_png(width: u32, height: u32) -> Vec<u8> {
    let mut img: RgbImage = ImageBuffer::new(width, height);
    for (x, y, px) in img.enumerate_pixels_mut() {
        *px = Rgb([(x % 256) as u8, (y % 256) as u8, ((x + y) % 256) as u8]);
    }
    let mut out = Vec::new();
    image::DynamicImage::ImageRgb8(img)
        .write_to(&mut Cursor::new(&mut out), ImageFormat::Png)
        .unwrap();
    out
}

pub fn ffmpeg_available() -> bool {
    Command::new("ffmpeg")
        .arg("-version")
        .output()
        .map(|o| o.status.success())
        .unwrap_or(false)
}

/// Generate a short MP4 sample with ffmpeg. Returns None when unavailable.
pub fn sample_mp4(width: u32, height: u32, seconds: u32) -> Option<Vec<u8>> {
    if !ffmpeg_available() {
        return None;
    }
    let dir = tempfile::tempdir().unwrap();
    let output = dir.path().join("sample.mp4");
    let status = Command::new("ffmpeg")
        .args([
            "-y",
            "-hide_banner",
            "-loglevel",
            "error",
            "-f",
            "lavfi",
            "-i",
            &format!("testsrc=size={width}x{height}:rate=15:duration={seconds}"),
            "-c:v",
            "mpeg4",
            "-q:v",
            "3",
        ])
        .arg(&output)
        .status()
        .unwrap();
    assert!(status.success(), "ffmpeg sample generation failed");
    Some(std::fs::read(output).unwrap())
}

/// Encode a simple multipart/form-data body for the asset upload endpoint.
pub fn multipart_body(
    field: &str,
    filename: &str,
    content_type: &str,
    data: &[u8],
    extra_fields: &[(&str, &str)],
) -> Vec<u8> {
    let boundary = "EDULINKASSETBOUNDARY";
    let mut body = Vec::new();
    for (key, value) in extra_fields {
        body.extend_from_slice(
            format!(
                "--{boundary}\r\nContent-Disposition: form-data; name=\"{key}\"\r\n\r\n{value}\r\n"
            )
            .as_bytes(),
        );
    }
    body.extend_from_slice(
        format!(
            "--{boundary}\r\nContent-Disposition: form-data; name=\"{field}\"; filename=\"{filename}\"\r\nContent-Type: {content_type}\r\n\r\n"
        )
        .as_bytes(),
    );
    body.extend_from_slice(data);
    body.extend_from_slice(format!("\r\n--{boundary}--\r\n").as_bytes());
    body
}

pub const MULTIPART_CONTENT_TYPE: &str = "multipart/form-data; boundary=EDULINKASSETBOUNDARY";
