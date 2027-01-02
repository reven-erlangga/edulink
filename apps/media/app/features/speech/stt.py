"""Lightweight in-process STT engine (backend/app/services/speech.py port)."""
from __future__ import annotations

import concurrent.futures
import io
import logging
import threading
import time
import wave
from dataclasses import dataclass
from typing import Any

from app.config import Config

log = logging.getLogger("media.stt")

ALLOWED_AUDIO_MIME = {
    "audio/webm", "video/webm", "audio/ogg", "application/ogg",
    "audio/mp4", "video/mp4", "audio/m4a", "audio/x-m4a", "audio/aac",
    "audio/wav", "audio/x-wav", "audio/wave", "audio/mpeg",
}


class SpeechError(Exception):
    def __init__(self, code: str, message: str) -> None:
        super().__init__(message)
        self.code = code
        self.message = message


@dataclass
class TranscriptResult:
    text: str
    language: str
    duration_ms: int
    provider: str


_MODEL_CACHE: dict[tuple, object] = {}
_MODEL_LOCK = threading.Lock()
_TRANSCRIBE_LOCK = threading.Lock()


def roster_prompt(roster_hint: list[str] | None) -> str | None:
    if not roster_hint:
        return None
    names: list[str] = []
    seen: set[str] = set()
    for raw in roster_hint:
        n = str(raw or "").strip()
        if n and n.lower() not in seen:
            seen.add(n.lower())
            names.append(n)
        if len(names) >= 80:
            break
    if not names:
        return None
    prompt = "Presensi kelas bahasa Indonesia. Daftar nama siswa: " + ", ".join(names) + "."
    return prompt[:1200]


def _wav_duration_seconds(audio_bytes: bytes) -> float | None:
    if len(audio_bytes) < 12 or audio_bytes[:4] != b"RIFF" or audio_bytes[8:12] != b"WAVE":
        return None
    try:
        with wave.open(io.BytesIO(audio_bytes), "rb") as wf:
            frames = wf.getnframes()
            rate = wf.getframerate()
            if rate > 0:
                return float(frames) / float(rate)
    except Exception:  # noqa: BLE001
        return None
    return None


def probe_audio_duration_seconds(audio_bytes: bytes) -> float | None:
    """Probe duration via PyAV when available, falling back to stdlib WAV."""
    wav_dur = _wav_duration_seconds(audio_bytes)
    if wav_dur is not None:
        return wav_dur
    try:
        import av  # type: ignore

        with av.open(io.BytesIO(audio_bytes)) as container:
            if container.duration:
                return float(container.duration) / float(av.time_base)
            best = 0.0
            for stream in container.streams.audio:
                dur = getattr(stream, "duration", None)
                rate = getattr(stream, "time_base", None)
                if dur and rate:
                    best = max(best, float(dur * rate))
            return best or None
    except Exception:  # noqa: BLE001
        return None


def validate_audio_bytes(audio_bytes: bytes, max_seconds: int) -> float | None:
    """Validate container audio and enforce max duration when readable."""
    if not audio_bytes:
        raise SpeechError("BAD_AUDIO", "Audio kosong")
    wav_dur = _wav_duration_seconds(audio_bytes)
    if wav_dur is not None:
        if max_seconds > 0 and wav_dur > float(max_seconds) + 1.0:
            raise SpeechError("AUDIO_TOO_LONG", f"Durasi audio melebihi {max_seconds} detik")
        return wav_dur
    try:
        import av  # type: ignore

        with av.open(io.BytesIO(audio_bytes)) as container:
            if not container.streams.audio:
                raise SpeechError("BAD_AUDIO", "File tidak memiliki trek audio")
            dur = None
            if container.duration:
                dur = float(container.duration) / float(av.time_base)
            else:
                for stream in container.streams.audio:
                    if getattr(stream, "duration", None) and getattr(stream, "time_base", None):
                        dur = max(dur or 0.0, float(stream.duration * stream.time_base))
    except SpeechError:
        raise
    except ImportError as exc:
        # Without PyAV only WAV validation is possible; reject unknown bytes.
        raise SpeechError("BAD_AUDIO", "Audio tidak valid / tidak dapat dibaca") from exc
    except Exception as exc:  # noqa: BLE001
        raise SpeechError("BAD_AUDIO", "Audio tidak valid / tidak dapat dibaca") from exc
    if dur is not None and max_seconds > 0 and dur > float(max_seconds) + 1.0:
        raise SpeechError("AUDIO_TOO_LONG", f"Durasi audio melebihi {max_seconds} detik")
    return dur


def decode_to_float32_16k_mono(audio_bytes: bytes):
    """Decode audio in memory to numpy float32 16kHz mono (requires PyAV+numpy)."""
    import av  # type: ignore
    import numpy as np  # type: ignore

    resampler = av.AudioResampler(format="flt", layout="mono", rate=16000)
    chunks: list = []
    with av.open(io.BytesIO(audio_bytes)) as container:
        if not container.streams.audio:
            raise SpeechError("BAD_AUDIO", "File tidak memiliki trek audio")
        stream = container.streams.audio[0]
        for frame in container.decode(stream):
            for out in resampler.resample(frame):
                chunks.append(out.to_ndarray().reshape(-1))
        for out in resampler.resample(None):
            chunks.append(out.to_ndarray().reshape(-1))
    if not chunks:
        raise SpeechError("BAD_AUDIO", "Audio tidak memiliki sampel yang dapat dibaca")
    audio = np.concatenate(chunks).astype(np.float32, copy=False)
    if audio.size == 0:
        raise SpeechError("BAD_AUDIO", "Audio kosong setelah decode")
    return audio


def _transcribe_local(cfg: Config, audio_bytes: bytes, language: str,
                      roster_hint: list[str] | None) -> TranscriptResult:
    try:
        from faster_whisper import WhisperModel  # type: ignore
    except Exception as exc:  # noqa: BLE001
        raise SpeechError("STT_UNAVAILABLE", "Mesin STT lokal tidak tersedia / gagal memproses audio") from exc

    key = (cfg.stt_model, cfg.stt_device, cfg.stt_compute_type, cfg.stt_model_dir)
    with _MODEL_LOCK:
        model = _MODEL_CACHE.get(key)
        if model is None:
            kwargs: dict[str, Any] = {}
            if cfg.stt_model_dir:
                kwargs["download_root"] = cfg.stt_model_dir
            model = WhisperModel(
                cfg.stt_model or "small", device=cfg.stt_device or "cpu",
                compute_type=cfg.stt_compute_type or "int8", **kwargs,
            )
            _MODEL_CACHE[key] = model
    lang = (language or "id-ID").split("-")[0].lower() or "id"
    prompt = roster_prompt(roster_hint)
    started = time.monotonic()
    with _TRANSCRIBE_LOCK:
        segments, info = model.transcribe(
            decode_to_float32_16k_mono(audio_bytes),
            language=lang, beam_size=1, best_of=1, temperature=0.0,
            vad_filter=True, condition_on_previous_text=False,
            initial_prompt=prompt, without_timestamps=True,
        )
        text = " ".join((seg.text or "").strip() for seg in segments).strip()
    audio_dur = float(getattr(info, "duration", 0.0) or 0.0)
    duration_ms = int(audio_dur * 1000) if audio_dur > 0 else int((time.monotonic() - started) * 1000)
    return TranscriptResult(
        text=text, language=language or "id-ID", duration_ms=duration_ms, provider="faster-whisper",
    )


class SttEngine:
    def __init__(self, cfg: Config) -> None:
        self.cfg = cfg

    def transcribe(self, audio_bytes: bytes, content_type: str | None = None, *,
                   language: str = "id-ID", roster_hint: list[str] | None = None,
                   max_seconds: int = 30) -> TranscriptResult:
        if not audio_bytes:
            raise SpeechError("BAD_AUDIO", "Audio kosong")
        provider = (self.cfg.stt_provider or "local").strip().lower()
        if provider == "stub":
            text = (self.cfg.stt_stub_text or "").strip()
            dur = probe_audio_duration_seconds(audio_bytes)
            return TranscriptResult(
                text=text, language=language, duration_ms=int((dur or 0) * 1000), provider="stub",
            )
        if provider != "local":
            raise SpeechError("STT_UNAVAILABLE", f"Provider STT tidak dikenal: {provider}")
        validate_audio_bytes(audio_bytes, max_seconds)
        timeout = max(5, int(self.cfg.stt_timeout_seconds or 45))
        try:
            with concurrent.futures.ThreadPoolExecutor(max_workers=1) as pool:
                fut = pool.submit(_transcribe_local, self.cfg, audio_bytes, language, roster_hint)
                return fut.result(timeout=timeout)
        except SpeechError:
            raise
        except concurrent.futures.TimeoutError as exc:
            raise SpeechError("STT_TIMEOUT", "Transkripsi suara melebihi batas waktu") from exc
        except Exception as exc:  # noqa: BLE001
            log.warning("stt_local_failed error_type=%s", type(exc).__name__)
            raise SpeechError("STT_UNAVAILABLE", "Mesin STT lokal tidak tersedia / gagal memproses audio") from exc
