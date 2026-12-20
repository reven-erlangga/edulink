"""Video pembelajaran: probe + transcode HLS tersegmentasi (multi-rendition).

"Memisahkan part" seperti YouTube: video dipecah menjadi segmen `.ts` pendek
(default 6 detik) + playlist `.m3u8` per resolusi + master playlist adaptif.
Browser hanya mengunduh segmen yang dibutuhkan (seek/awal cepat) dan dapat
berpindah resolusi sesuai bandwidth.

Semua artefak disimpan di object storage (MinIO) lewat `app.services.storage`.
"""
from __future__ import annotations

import asyncio
import json
import shutil
import subprocess
import tempfile
import time
from pathlib import Path
from typing import Any
from urllib.parse import urlparse

import structlog

from app.core.config import settings
from app.services.storage import get_storage

logger = structlog.get_logger()

_VIDEO_MIME_EXT = {
    "video/mp4": "mp4",
    "video/webm": "webm",
    "video/quicktime": "mov",
    "video/x-matroska": "mkv",
    "video/x-msvideo": "avi",
    "video/mpeg": "mpeg",
}
_EXT_VIDEO_MIME = {
    "mp4": "video/mp4",
    "m4v": "video/mp4",
    "webm": "video/webm",
    "mov": "video/quicktime",
    "mkv": "video/x-matroska",
    "avi": "video/x-msvideo",
    "mpeg": "video/mpeg",
    "mpg": "video/mpeg",
}
_ALLOWED_VIDEO_EXT = frozenset(_EXT_VIDEO_MIME)

_CONTENT_TYPES = {
    ".m3u8": "application/vnd.apple.mpegurl",
    ".ts": "video/mp2t",
    ".m4s": "video/iso.segment",
    ".mp4": "video/mp4",
    ".jpg": "image/jpeg",
    ".jpeg": "image/jpeg",
    ".png": "image/png",
}


class VideoProcessingError(RuntimeError):
    pass


def video_content_type(filename: str, provided_mime: str | None) -> tuple[str, str] | None:
    """Return (mime, ext) yang diizinkan, atau None bila bukan video didukung."""
    ext = Path(filename or "").suffix.lower().lstrip(".")
    mime = (provided_mime or "").split(";")[0].strip().lower()
    if mime not in _VIDEO_MIME_EXT or mime == "application/octet-stream":
        if ext in _ALLOWED_VIDEO_EXT:
            mime = _EXT_VIDEO_MIME[ext]
        else:
            return None
    if ext not in _ALLOWED_VIDEO_EXT:
        ext = _VIDEO_MIME_EXT.get(mime, "")
        if ext not in _ALLOWED_VIDEO_EXT:
            return None
    return _EXT_VIDEO_MIME.get(ext, mime), ext


def sniff_video_bytes(head: bytes, ext: str) -> bool:
    """Validasi magic bytes wadah video umum (mp4/mov ftyp, webm/mkv EBML, avi RIFF)."""
    if len(head) < 12:
        return False
    if head[4:8] == b"ftyp":  # mp4/mov/m4v
        return True
    if head[:4] == b"\x1a\x45\xdf\xa3":  # webm/mkv (EBML)
        return True
    if head[:4] == b"RIFF" and head[8:12] == b"AVI ":
        return True
    if head[:4] == b"\x00\x00\x01\xba":  # mpeg-ps
        return True
    return ext in _ALLOWED_VIDEO_EXT and False


def _run(cmd: list[str], timeout: int = 3600) -> subprocess.CompletedProcess[str]:
    try:
        proc = subprocess.run(
            cmd,
            capture_output=True,
            text=True,
            timeout=timeout,
            check=False,
        )
    except FileNotFoundError as exc:
        raise VideoProcessingError(f"binary tidak ditemukan: {cmd[0]}") from exc
    except subprocess.TimeoutExpired as exc:
        raise VideoProcessingError("proses video melebihi batas waktu") from exc
    if proc.returncode != 0:
        tail = (proc.stderr or "").strip().splitlines()[-6:]
        raise VideoProcessingError("ffmpeg/ffprobe gagal: " + " | ".join(tail))
    return proc


def probe_video(path: str | Path) -> dict[str, Any]:
    cfg = settings()
    proc = _run(
        [
            cfg.ffprobe_bin,
            "-v",
            "error",
            "-print_format",
            "json",
            "-show_format",
            "-show_streams",
            str(path),
        ],
        timeout=120,
    )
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


def _parse_heights(raw: str | None) -> list[int]:
    out: list[int] = []
    for part in str(raw or "").split(","):
        part = part.strip().lower().replace("p", "")
        if part.isdigit() and int(part) >= 144:
            out.append(int(part))
    return sorted(set(out)) or [360, 720, 1080]


def pick_renditions(source_height: int, raw_heights: str | None = None) -> list[int]:
    heights = _parse_heights(raw_heights)
    allowed = [h for h in heights if h <= source_height]
    if not allowed:
        even = max(144, source_height - (source_height % 2))
        allowed = [even]
    return allowed


def _bitrate_for(height: int) -> tuple[int, int]:
    """(video_kbps, maxrate_kbps) berdasarkan tinggi output."""
    if height >= 1080:
        return 5000, 5350
    if height >= 720:
        return 2500, 2675
    if height >= 480:
        return 1400, 1500
    if height >= 360:
        return 800, 856
    return 450, 500


def build_hls(
    source_path: str | Path,
    out_dir: str | Path,
    *,
    segment_seconds: int = 6,
    rendition_heights: str | None = None,
) -> dict[str, Any]:
    """Transcode `source_path` menjadi HLS multi-rendition tersegmentasi.

    Output: `master.m3u8`, `<height>p/index.m3u8`, `seg_XXXXX.ts`, `thumb.jpg`.
    """
    cfg = settings()
    source = Path(source_path)
    out = Path(out_dir)
    out.mkdir(parents=True, exist_ok=True)
    seg = max(1, min(int(segment_seconds or 6), 30))

    info = probe_video(source)
    src_w, src_h = int(info["width"]), int(info["height"])
    heights = pick_renditions(src_h, rendition_heights)
    master_lines = ["#EXTM3U", "#EXT-X-VERSION:3"]
    renditions: list[dict[str, Any]] = []
    total_segments = 0

    for height in heights:
        name = f"{height}p"
        rdir = out / name
        rdir.mkdir(parents=True, exist_ok=True)
        vkbps, maxrate = _bitrate_for(height)
        out_width = max(2, int(round((src_w * height / src_h) / 2) * 2))
        scale = f"scale=-2:{height}:flags=lanczos"
        cmd = [
            cfg.ffmpeg_bin,
            "-y",
            "-hide_banner",
            "-loglevel",
            "error",
            "-i",
            str(source),
            "-map",
            "0:v:0",
            "-map",
            "0:a:0?",
            "-vf",
            scale,
            "-c:v",
            "libx264",
            "-preset",
            "veryfast",
            "-profile:v",
            "main",
            "-pix_fmt",
            "yuv420p",
            "-b:v",
            f"{vkbps}k",
            "-maxrate",
            f"{maxrate}k",
            "-bufsize",
            f"{maxrate * 2}k",
            "-force_key_frames",
            f"expr:gte(t,n_forced*{seg})",
            "-c:a",
            "aac",
            "-b:a",
            "96k",
            "-ac",
            "2",
            "-f",
            "hls",
            "-hls_time",
            str(seg),
            "-hls_playlist_type",
            "vod",
            "-hls_flags",
            "independent_segments",
            "-hls_segment_filename",
            str(rdir / "seg_%05d.ts"),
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
        renditions.append(
            {
                "name": name,
                "height": height,
                "width": out_width,
                "bandwidth": bandwidth,
                "playlist": f"{name}/index.m3u8",
                "segments": len(segments),
            }
        )
        master_lines.append(
            f"#EXT-X-STREAM-INF:BANDWIDTH={bandwidth},RESOLUTION={out_width}x{height},NAME=\"{name}\""
        )
        master_lines.append(f"{name}/index.m3u8")

    (out / "master.m3u8").write_text("\n".join(master_lines) + "\n", encoding="utf-8")

    # Thumbnail (poster) untuk kartu video / poster HLS.
    thumb = out / "thumb.jpg"
    seek = min(1.0, max(0.0, float(info["duration"]) * 0.1)) if info["duration"] else 0.0
    try:
        _run(
            [
                cfg.ffmpeg_bin,
                "-y",
                "-hide_banner",
                "-loglevel",
                "error",
                "-ss",
                f"{seek:.2f}",
                "-i",
                str(source),
                "-frames:v",
                "1",
                "-vf",
                "scale='min(640,iw)':-2",
                "-q:v",
                "3",
                str(thumb),
            ],
            timeout=120,
        )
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


def process_video_to_storage(
    source_key: str,
    hls_prefix: str,
    *,
    segment_seconds: int = 6,
    rendition_heights: str | None = None,
) -> dict[str, Any]:
    """Unduh source dari MinIO → transcode HLS → unggah semua part ke MinIO."""
    storage = get_storage()
    cfg = settings()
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
            source_path,
            out_dir,
            segment_seconds=segment_seconds,
            rendition_heights=rendition_heights
            or cfg.video_rendition_heights,
        )

        # Bersihkan artefak lama (retry) lalu unggah semua file HLS + thumb.
        storage.delete_prefix(hls_prefix.rstrip("/") + "/")
        base_prefix = hls_prefix.rstrip("/")
        video_root = base_prefix[:-4] if base_prefix.endswith("/hls") else base_prefix
        for file in _relative_files(out_dir):
            rel = file.relative_to(out_dir).as_posix()
            if rel == "thumb.jpg":
                continue  # thumbnail disimpan di root video, bukan di prefix HLS
            key = f"{base_prefix}/{rel}"
            storage.put_file(
                key,
                file,
                _CONTENT_TYPES.get(file.suffix.lower(), "application/octet-stream"),
                cache_control="public, max-age=31536000, immutable"
                if file.suffix.lower() in (".ts", ".jpg", ".jpeg")
                else "public, max-age=60",
            )
        thumb_key = None
        thumb_file: Path | None = manifest.get("thumbnail_file")
        if thumb_file is not None and thumb_file.is_file():
            thumb_key = f"{video_root}/thumb.jpg"
            storage.put_file(
                thumb_key,
                thumb_file,
                "image/jpeg",
                cache_control="public, max-age=86400",
            )
        manifest.update(
            {
                "hls_prefix": base_prefix,
                "thumbnail_key": thumb_key,
                "processing_ms": int((time.monotonic() - started) * 1000),
            }
        )
        manifest.pop("master_file", None)
        manifest.pop("thumbnail_file", None)
        return manifest
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


async def process_and_update_video(
    db,
    organization_id,
    accessible_schools,
    video_id,
    source_key: str,
    hls_prefix: str,
    *,
    segment_seconds: int = 6,
    rendition_heights: str | None = None,
) -> None:
    """Background job: transcode + update status row `learning_videos`."""
    from sqlalchemy import text as sa_text

    from app.domains.tenant.services.scope import pinned_session

    try:
        manifest = await asyncio.to_thread(
            process_video_to_storage,
            source_key,
            hls_prefix,
            segment_seconds=segment_seconds,
            rendition_heights=rendition_heights,
        )
        async with pinned_session(db, organization_id, accessible_schools) as conn:
            await conn.execute(
                sa_text(
                    "UPDATE learning_videos SET status = 'ready', error_message = NULL, "
                    "duration_seconds = :dur, width = :w, height = :h, "
                    "renditions = CAST(:rend AS jsonb), segments_count = :seg_count, "
                    "segment_seconds = :seg, hls_prefix = :prefix, thumbnail_key = :thumb, "
                    "processing_ms = :ms, updated_at = now() WHERE id = :id"
                ),
                {
                    "dur": manifest["duration_seconds"],
                    "w": manifest["width"],
                    "h": manifest["height"],
                    "rend": json.dumps(manifest["renditions"]),
                    "seg_count": manifest["segments_count"],
                    "seg": manifest["segment_seconds"],
                    "prefix": manifest["hls_prefix"],
                    "thumb": manifest.get("thumbnail_key"),
                    "ms": manifest["processing_ms"],
                    "id": str(video_id),
                },
            )
            await conn.commit()
        logger.info(
            "video_processing_ready",
            video_id=str(video_id),
            renditions=len(manifest["renditions"]),
            segments=manifest["segments_count"],
            processing_ms=manifest["processing_ms"],
        )
    except Exception as exc:  # noqa: BLE001
        logger.exception("video_processing_failed", video_id=str(video_id))
        try:
            async with pinned_session(db, organization_id, accessible_schools) as conn:
                await conn.execute(
                    sa_text(
                        "UPDATE learning_videos SET status = 'failed', error_message = :err, "
                        "updated_at = now() WHERE id = :id"
                    ),
                    {"err": str(exc)[:500], "id": str(video_id)},
                )
                await conn.commit()
        except Exception:  # noqa: BLE001
            logger.exception("video_processing_failed_db_update", video_id=str(video_id))
