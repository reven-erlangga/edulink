//! Video compression strategy: transcode with ffmpeg to an MP4 (H.264/AAC)
//! limited to the configured maximum height and quality.

use std::path::Path;
use std::time::Duration;

use async_trait::async_trait;
use tokio::process::Command;

use crate::features::assets::application::compressor::{
    CompressionError, CompressionInput, CompressionOutput, CompressionPolicy, Compressor,
};
use crate::features::assets::domain::asset::MediaKind;

const TRANSCODE_TIMEOUT: Duration = Duration::from_secs(600);

#[derive(Default)]
pub struct VideoCompressor;

impl VideoCompressor {
    pub fn new() -> Self {
        Self
    }
}

#[async_trait]
impl Compressor for VideoCompressor {
    fn kind(&self) -> MediaKind {
        MediaKind::Video
    }

    async fn compress(
        &self,
        input: CompressionInput,
        policy: &CompressionPolicy,
    ) -> Result<CompressionOutput, CompressionError> {
        let work_dir = tempfile::tempdir()
            .map_err(|e| CompressionError::Processing(format!("temp dir failed: {e}")))?;
        let input_ext = input_extension(&input.content_type, &input.filename);
        let input_path = work_dir.path().join(format!("input.{input_ext}"));
        let output_path = work_dir.path().join("output.mp4");

        tokio::fs::write(&input_path, &input.bytes)
            .await
            .map_err(|e| CompressionError::Processing(format!("write temp input failed: {e}")))?;

        run_ffmpeg(&input_path, &output_path, policy).await?;

        let bytes = tokio::fs::read(&output_path)
            .await
            .map_err(|e| CompressionError::Processing(format!("read output failed: {e}")))?;
        if bytes.is_empty() {
            return Err(CompressionError::Processing(
                "ffmpeg produced empty output".into(),
            ));
        }

        let (width, height, duration_seconds) = probe(&output_path, &policy.ffprobe_bin).await?;
        Ok(CompressionOutput {
            bytes,
            content_type: "video/mp4".to_string(),
            width,
            height,
            duration_seconds,
        })
    }
}

fn input_extension(content_type: &str, filename: &str) -> String {
    let mime = content_type
        .split(';')
        .next()
        .unwrap_or("")
        .trim()
        .to_lowercase();
    match mime.as_str() {
        "video/webm" => return "webm".into(),
        "video/quicktime" => return "mov".into(),
        "video/x-matroska" => return "mkv".into(),
        "video/x-msvideo" => return "avi".into(),
        "video/mpeg" => return "mpeg".into(),
        _ => {}
    }
    let ext = Path::new(filename)
        .extension()
        .and_then(|e| e.to_str())
        .unwrap_or("")
        .to_lowercase();
    match ext.as_str() {
        "mp4" | "m4v" | "webm" | "mov" | "mkv" | "avi" | "mpeg" | "mpg" => ext,
        _ => "mp4".to_string(),
    }
}

async fn run_ffmpeg(
    input: &Path,
    output: &Path,
    policy: &CompressionPolicy,
) -> Result<(), CompressionError> {
    // Height is clamped to an even number and width follows aspect ratio (-2).
    let scale = format!("scale=-2:'trunc(min({},ih)/2)*2'", policy.video_max_height);
    let mut cmd = Command::new(&policy.ffmpeg_bin);
    cmd.arg("-y")
        .arg("-hide_banner")
        .arg("-loglevel")
        .arg("error")
        .arg("-i")
        .arg(input)
        .arg("-vf")
        .arg(&scale)
        .arg("-c:v")
        .arg("libx264")
        .arg("-preset")
        .arg(&policy.video_preset)
        .arg("-crf")
        .arg(policy.video_crf.to_string())
        .arg("-pix_fmt")
        .arg("yuv420p")
        .arg("-c:a")
        .arg("aac")
        .arg("-b:a")
        .arg(&policy.video_audio_bitrate)
        .arg("-movflags")
        .arg("+faststart")
        .arg(output)
        .kill_on_drop(true);

    let result = tokio::time::timeout(TRANSCODE_TIMEOUT, cmd.output())
        .await
        .map_err(|_| CompressionError::Processing("ffmpeg timed out".into()))?;

    let output = match result {
        Ok(out) => out,
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => {
            return Err(CompressionError::Processing(format!(
                "ffmpeg binary not found: {}",
                policy.ffmpeg_bin
            )));
        }
        Err(e) => {
            return Err(CompressionError::Processing(format!(
                "run ffmpeg failed: {e}"
            )));
        }
    };

    if !output.status.success() {
        let stderr = String::from_utf8_lossy(&output.stderr);
        let tail: Vec<&str> = stderr.trim().lines().rev().take(4).collect();
        let tail: Vec<&str> = tail.into_iter().rev().collect();
        return Err(CompressionError::Processing(format!(
            "ffmpeg failed: {}",
            tail.join(" | ")
        )));
    }
    Ok(())
}

async fn probe(
    path: &Path,
    ffprobe_bin: &str,
) -> Result<(Option<u32>, Option<u32>, Option<f64>), CompressionError> {
    let output = Command::new(ffprobe_bin)
        .arg("-v")
        .arg("error")
        .arg("-select_streams")
        .arg("v:0")
        .arg("-show_entries")
        .arg("stream=width,height:format=duration")
        .arg("-of")
        .arg("json")
        .arg(path)
        .output()
        .await
        .map_err(|e| CompressionError::Processing(format!("run ffprobe failed: {e}")))?;

    if !output.status.success() {
        // Probe is best-effort metadata enrichment.
        return Ok((None, None, None));
    }
    let value: serde_json::Value = match serde_json::from_slice(&output.stdout) {
        Ok(v) => v,
        Err(_) => return Ok((None, None, None)),
    };
    let width = value
        .pointer("/streams/0/width")
        .and_then(|v| v.as_u64())
        .map(|v| v as u32);
    let height = value
        .pointer("/streams/0/height")
        .and_then(|v| v.as_u64())
        .map(|v| v as u32);
    let duration_seconds = value
        .pointer("/format/duration")
        .and_then(|v| v.as_str())
        .and_then(|s| s.parse::<f64>().ok())
        .or_else(|| value.pointer("/format/duration").and_then(|v| v.as_f64()));
    Ok((width, height, duration_seconds))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn policy(max_height: u32) -> CompressionPolicy {
        CompressionPolicy {
            image_quality: 80,
            image_max_dimension: 1920,
            video_crf: 30,
            video_preset: "ultrafast".into(),
            video_max_height: max_height,
            video_audio_bitrate: "64k".into(),
            ffmpeg_bin: "ffmpeg".into(),
            ffprobe_bin: "ffprobe".into(),
        }
    }

    fn ffmpeg_available() -> bool {
        std::process::Command::new("ffmpeg")
            .arg("-version")
            .output()
            .map(|o| o.status.success())
            .unwrap_or(false)
    }

    fn make_sample_video() -> Vec<u8> {
        let dir = tempfile::tempdir().unwrap();
        let path = dir.path().join("sample.mp4");
        let status = std::process::Command::new("ffmpeg")
            .args([
                "-y",
                "-hide_banner",
                "-loglevel",
                "error",
                "-f",
                "lavfi",
                "-i",
                "testsrc=size=640x480:rate=15:duration=1",
                "-c:v",
                "mpeg4",
                "-q:v",
                "3",
            ])
            .arg(&path)
            .status()
            .unwrap();
        assert!(status.success(), "generate sample video");
        std::fs::read(path).unwrap()
    }

    #[test]
    fn picks_input_extension_from_mime_or_filename() {
        assert_eq!(input_extension("video/webm", "clip.bin"), "webm");
        assert_eq!(input_extension("video/mp4; codecs=avc1", "clip"), "mp4");
        assert_eq!(
            input_extension("application/octet-stream", "clip.MOV"),
            "mov"
        );
        assert_eq!(input_extension("", "unknown"), "mp4");
    }

    #[tokio::test]
    async fn compresses_video_to_configured_height() {
        if !ffmpeg_available() {
            eprintln!("skipping video compression test: ffmpeg not available");
            return;
        }
        let input = make_sample_video();
        let out = VideoCompressor::new()
            .compress(
                CompressionInput {
                    bytes: input,
                    content_type: "video/mp4".into(),
                    filename: "sample.mp4".into(),
                },
                &policy(240),
            )
            .await
            .unwrap();
        assert_eq!(out.content_type, "video/mp4");
        assert!(!out.bytes.is_empty());
        assert_eq!(out.height, Some(240));
        assert_eq!(out.width, Some(320));
        assert!(out.duration_seconds.unwrap_or(0.0) > 0.0);
        // MP4 container signature (`ftyp` at offset 4).
        assert_eq!(&out.bytes[4..8], b"ftyp");
    }

    #[tokio::test]
    async fn returns_processing_error_for_corrupt_video() {
        if !ffmpeg_available() {
            return;
        }
        let err = VideoCompressor::new()
            .compress(
                CompressionInput {
                    bytes: b"not a video".to_vec(),
                    content_type: "video/mp4".into(),
                    filename: "broken.mp4".into(),
                },
                &policy(240),
            )
            .await
            .unwrap_err();
        assert!(matches!(err, CompressionError::Processing(_)));
    }
}
