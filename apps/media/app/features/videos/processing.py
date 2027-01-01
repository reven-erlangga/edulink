"""Video probing + multi-rendition HLS transcoding pipeline (backend port)."""
from __future__ import annotations

import json
import logging
import shutil
import subprocess
import tempfile
import time
from pathlib import Path
from typing import Any
from urllib.parse import urlparse

from app.config import Config
from app.features.videos.domain import (
    CONTENT_TYPES, bitrate_for, pick_renditions,
)

log = logging.getLogger("media.video")


class VideoProcessingError(RuntimeError):
    pass


def _run(cmd: list[str], timeout: int = 3600) -> subprocess.CompletedProcess[str]:
    try:
        proc = subprocess.run(cmd, capture_output=True, text=True, timeout=timeout, check=False)
    except FileNotFoundError as exc:
        raise VideoProcessingError(f"binary tidak ditemukan: {cmd[0]}") from exc
    except subprocess.TimeoutExpired as exc:
        raise VideoProcessingError("proses video melebihi batas waktu") from exc
    if proc.returncode != 0:
        tail = (proc.stderr or "").strip().splitlines()[-6:]
        raise VideoProcessingError("ffmpeg/ffprobe gagal: " + " | ".join(tail))
    return proc


def probe_video(path: str | Path, ffprobe_bin: str = "ffprobe") -> dict[str, Any]:
    proc = _run([
        ffprobe_bin, "-v", "error", "-print_format", "json",
        "-show_format", "-show_streams", str(path),
    ], timeout=120)
    try:
        data = json.loads(proc.stdout or "{}")
    except ValueError as exc:
        raise VideoProcessingError("output ffprobe tidak valid") from exc
    streams = data.get("streams") or []
    video_stream = next((s for s in streams if s.get("codec_type") == "video"), None)
    if video_stream is None:
        raise VideoProcessingError("file tidak memiliki stream video")
    audio_stream = next((s for s in streams if s.get("codec_type") == "audio"), None)
    fmt = data.get("format") or {}
    duration = 0.0
    for raw in (fmt.get("duration"), video_stream.get("duration")):
        try:
            if raw is not None and float(raw) > 0:
                duration = float(raw)
                break
        except (TypeError, ValueError):
            continue
    width = int(video_stream.get("width") or 0)
    height = int(video_stream.get("height") or 0)
    if width <= 0 or height <= 0:
        raise VideoProcessingError("dimensi video tidak terbaca")
    return {
        "duration": round(duration, 3),
        "width": width,
        "height": height,
        "has_audio": audio_stream is not None,
        "video_codec": video_stream.get("codec_name"),
    }


def build_hls(source_path: str | Path, out_dir: str | Path, *,
              ffmpeg_bin: str = "ffmpeg", ffprobe_bin: str = "ffprobe",
              segment_seconds: int = 6,
              rendition_heights: str | None = None) -> dict[str, Any]:
    source = Path(source_path)
    out = Path(out_dir)
    out.mkdir(parents=True, exist_ok=True)
    seg = max(1, min(int(segment_seconds or 6), 30))
    info = probe_video(source, ffprobe_bin)
    src_w, src_h = int(info["width"]), int(info["height"])
    heights = pick_renditions(src_h, rendition_heights)
    master_lines = ["#EXTM3U", "#EXT-X-VERSION:3"]
    renditions: list[dict[str, Any]] = []
    total_segments = 0
    for height in heights:
        name = f"{height}p"
        rdir = out / name
        rdir.mkdir(parents=True, exist_ok=True)
        vkbps, maxrate = bitrate_for(height)
        out_width = max(2, int(round((src_w * height / src_h) / 2) * 2))
        cmd = [
            ffmpeg_bin, "-y", "-hide_banner", "-loglevel", "error",
            "-i", str(source), "-map", "0:v:0", "-map", "0:a:0?",
            "-vf", f"scale=-2:{height}:flags=lanczos",
            "-c:v", "libx264", "-preset", "veryfast", "-profile:v", "main",
            "-pix_fmt", "yuv420p", "-b:v", f"{vkbps}k", "-maxrate", f"{maxrate}k",
            "-bufsize", f"{maxrate * 2}k",
            "-force_key_frames", f"expr:gte(t,n_forced*{seg})",
            "-c:a", "aac", "-b:a", "96k", "-ac", "2",
            "-f", "hls", "-hls_time", str(seg), "-hls_playlist_type", "vod",
            "-hls_flags", "independent_segments",
            "-hls_segment_filename", str(rdir / "seg_%05d.ts"),
            str(rdir / "index.m3u8"),
        ]
        _run(cmd)
        playlist = rdir / "index.m3u8"
        if not playlist.is_file():
            raise VideoProcessingError(f"playlist HLS {name} tidak terbentuk")
        segments = sorted(p.name for p in rdir.glob("seg_*.ts"))
        if not segments:
            raise VideoProcessingError(f"segmen HLS {name} kosong")
        total_segments = max(total_segments, len(segments))
        bandwidth = vkbps * 1000 + 128_000
        renditions.append({
            "name": name, "height": height, "width": out_width,
            "bandwidth": bandwidth, "playlist": f"{name}/index.m3u8",
            "segments": len(segments),
        })
        master_lines.append(
            f'#EXT-X-STREAM-INF:BANDWIDTH={bandwidth},RESOLUTION={out_width}x{height},NAME="{name}"'
        )
        master_lines.append(f"{name}/index.m3u8")
    (out / "master.m3u8").write_text("\n".join(master_lines) + "\n", encoding="utf-8")

    thumb = out / "thumb.jpg"
    seek = min(1.0, max(0.0, float(info["duration"]) * 0.1)) if info["duration"] else 0.0
    try:
        _run([
            ffmpeg_bin, "-y", "-hide_banner", "-loglevel", "error",
            "-ss", f"{seek:.2f}", "-i", str(source), "-frames:v", "1",
            "-vf", "scale='min(640,iw)':-2", "-q:v", "3", str(thumb),
        ], timeout=120)
    except VideoProcessingError:
        thumb = Path("/nonexistent")
    return {
        "duration_seconds": float(info["duration"]),
        "width": src_w,
        "height": src_h,
        "renditions": renditions,
        "segments_count": total_segments,
        "segment_seconds": seg,
        "master_file": out / "master.m3u8",
        "thumbnail_file": thumb if thumb.is_file() else None,
    }


def _relative_files(out_dir: Path) -> list[Path]:
    return sorted(p for p in out_dir.rglob("*") if p.is_file())


def process_video_to_storage(storage: Any, source_key: str, hls_prefix: str, *,
                             ffmpeg_bin: str = "ffmpeg", ffprobe_bin: str = "ffprobe",
                             segment_seconds: int = 6,
                             rendition_heights: str | None = None) -> dict[str, Any]:
    started = time.monotonic()
    tmp = Path(tempfile.mkdtemp(prefix="edulink_video_"))
    try:
        src_ext = Path(urlparse(source_key).path).suffix or ".mp4"
        source_path = tmp / f"source{src_ext}"
        obj = storage.get_object(source_key)
        with open(source_path, "wb") as fh:
            for chunk in storage.iter_body(obj["body"]):
                fh.write(chunk)
        out_dir = tmp / "hls"
        manifest = build_hls(
            source_path, out_dir, ffmpeg_bin=ffmpeg_bin, ffprobe_bin=ffprobe_bin,
            segment_seconds=segment_seconds, rendition_heights=rendition_heights,
        )
        storage.delete_prefix(hls_prefix.rstrip("/") + "/")
        base_prefix = hls_prefix.rstrip("/")
        video_root = base_prefix[:-4] if base_prefix.endswith("/hls") else base_prefix
        for file in _relative_files(out_dir):
            rel = file.relative_to(out_dir).as_posix()
            if rel == "thumb.jpg":
                continue
            key = f"{base_prefix}/{rel}"
            storage.put_file(
                key, file,
                CONTENT_TYPES.get(file.suffix.lower(), "application/octet-stream"),
                cache_control=(
                    "public, max-age=31536000, immutable"
                    if file.suffix.lower() in (".ts", ".jpg", ".jpeg")
                    else "public, max-age=60"
                ),
            )
        thumb_key = None
        thumb_file: Path | None = manifest.get("thumbnail_file")
        if thumb_file is not None and thumb_file.is_file():
            thumb_key = f"{video_root}/thumb.jpg"
            storage.put_file(thumb_key, thumb_file, "image/jpeg", "public, max-age=86400")
        manifest.update({
            "hls_prefix": base_prefix,
            "thumbnail_key": thumb_key,
            "processing_ms": int((time.monotonic() - started) * 1000),
        })
        manifest.pop("master_file", None)
        manifest.pop("thumbnail_file", None)
        return manifest
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


def process_and_update_video(repo: Any, storage: Any, cfg: Config, video_id: str,
                             source_key: str, hls_prefix: str, *,
                             segment_seconds: int = 6,
                             rendition_heights: str | None = None) -> None:
    try:
        manifest = process_video_to_storage(
            storage, source_key, hls_prefix,
            ffmpeg_bin=cfg.ffmpeg_bin, ffprobe_bin=cfg.ffprobe_bin,
            segment_seconds=segment_seconds,
            rendition_heights=rendition_heights or cfg.video_rendition_heights,
        )
        repo.update_ready(video_id, manifest)
        log.info(
            "video_processing_ready video_id=%s renditions=%s segments=%s processing_ms=%s",
            video_id, len(manifest["renditions"]), manifest["segments_count"], manifest["processing_ms"],
        )
    except Exception as exc:  # noqa: BLE001
        log.exception("video_processing_failed video_id=%s", video_id)
        try:
            repo.update_status(video_id, "failed", str(exc)[:500])
        except Exception:  # noqa: BLE001
            log.exception("video_processing_failed_db_update video_id=%s", video_id)
