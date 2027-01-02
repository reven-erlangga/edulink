"""Object-storage adapters: memory (tests/dev), filesystem, and S3/MinIO."""
from __future__ import annotations

import hashlib
import io
import mimetypes
import re
import shutil
import threading
from pathlib import Path
from typing import Any, Iterable, Iterator

from app.config import Config

RANGE_RE = re.compile(r"^bytes=(\d*)-(\d*)$")


class StorageError(RuntimeError):
    """Object storage unavailable / operation failed (mapped to HTTP 503)."""


def _etag(data: bytes) -> str:
    return hashlib.md5(data).hexdigest()


def parse_range(header: str | None, total: int) -> tuple[int, int] | None:
    """Parse a single bytes Range header; return inclusive (start,end) or None."""
    if not header:
        return None
    raw = header.strip().lower()
    m = RANGE_RE.match(raw)
    if not m or total <= 0:
        raise ValueError("range tidak valid")
    start_raw, end_raw = m.group(1), m.group(2)
    if not start_raw and not end_raw:
        raise ValueError("range tidak valid")
    if not start_raw:
        length = int(end_raw)
        if length <= 0:
            raise ValueError("range tidak valid")
        start = max(0, total - length)
        end = total - 1
    else:
        start = int(start_raw)
        end = int(end_raw) if end_raw else total - 1
    if start >= total or start > end:
        raise ValueError("range tidak valid")
    end = min(end, total - 1)
    return start, end


class MemoryStorage:
    def __init__(self) -> None:
        self._lock = threading.RLock()
        self.objects: dict[str, dict[str, Any]] = {}

    def health(self) -> bool:
        return True

    def put_bytes(self, key: str, data: bytes, content_type: str = "application/octet-stream",
                  cache_control: str | None = None) -> str:
        with self._lock:
            self.objects[key] = {
                "data": bytes(data),
                "mime": content_type or "application/octet-stream",
                "cache": cache_control or "",
                "etag": _etag(data),
            }
        return key

    def put_file(self, key: str, path: str | Path, content_type: str = "application/octet-stream",
                 cache_control: str | None = None) -> str:
        return self.put_bytes(key, Path(path).read_bytes(), content_type, cache_control)

    def exists(self, key: str) -> bool:
        with self._lock:
            return key in self.objects

    def head(self, key: str) -> dict[str, Any] | None:
        with self._lock:
            obj = self.objects.get(key)
            if obj is None:
                return None
            return {"key": key, "size": len(obj["data"]), "mime": obj["mime"], "etag": obj["etag"]}

    def get_bytes(self, key: str) -> bytes:
        with self._lock:
            obj = self.objects.get(key)
            if obj is None:
                raise FileNotFoundError(key)
            return obj["data"]

    def get_object(self, key: str, byte_range: str | None = None) -> dict[str, Any]:
        with self._lock:
            obj = self.objects.get(key)
            if obj is None:
                raise FileNotFoundError(key)
            data: bytes = obj["data"]
            total = len(data)
            parsed = parse_range(byte_range, total)
            content_range = None
            if parsed is not None:
                start, end = parsed
                body_data = data[start:end + 1]
                content_range = f"bytes {start}-{end}/{total}"
            else:
                body_data = data
            return {
                "body": io.BytesIO(body_data),
                "content_type": obj["mime"],
                "content_length": len(body_data),
                "content_range": content_range,
                "accept_ranges": "bytes",
                "etag": obj["etag"],
            }

    def iter_body(self, body: Any, chunk_size: int = 64 * 1024) -> Iterator[bytes]:
        try:
            while True:
                chunk = body.read(chunk_size)
                if not chunk:
                    break
                yield chunk
        finally:
            try:
                body.close()
            except Exception:  # noqa: BLE001
                pass

    def list_keys(self, prefix: str = "") -> list[str]:
        with self._lock:
            return sorted(k for k in self.objects if k.startswith(prefix))

    def delete(self, key: str) -> None:
        with self._lock:
            self.objects.pop(key, None)

    def delete_prefix(self, prefix: str) -> int:
        with self._lock:
            keys = [k for k in self.objects if k.startswith(prefix)]
            for key in keys:
                self.objects.pop(key, None)
            return len(keys)


class FSStorage:
    def __init__(self, root: str) -> None:
        if not root.strip():
            raise StorageError("storage dir wajib diisi")
        self.root = Path(root).resolve()
        self.root.mkdir(parents=True, exist_ok=True)
        self._lock = threading.RLock()

    def _path(self, key: str) -> Path:
        clean = key.replace("\\", "/").lstrip("/")
        parts = Path(clean).parts
        if not clean or ".." in parts or clean.startswith("/"):
            raise StorageError("key objek tidak valid")
        full = (self.root / clean).resolve()
        if full != self.root and self.root not in full.parents:
            raise StorageError("key objek tidak valid")
        return full

    def health(self) -> bool:
        try:
            self.root.mkdir(parents=True, exist_ok=True)
            return self.root.is_dir()
        except Exception:  # noqa: BLE001
            return False

    def put_bytes(self, key: str, data: bytes, content_type: str = "application/octet-stream",
                  cache_control: str | None = None) -> str:
        p = self._path(key)
        with self._lock:
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_bytes(data)
            meta = p.with_name(p.name + ".meta")
            meta.write_text(f"{content_type or 'application/octet-stream'}\n{cache_control or ''}\n{_etag(data)}",
                            encoding="utf-8")
        return key

    def put_file(self, key: str, path: str | Path, content_type: str = "application/octet-stream",
                 cache_control: str | None = None) -> str:
        return self.put_bytes(key, Path(path).read_bytes(), content_type, cache_control)

    def exists(self, key: str) -> bool:
        try:
            return self._path(key).is_file()
        except StorageError:
            return False

    def _meta(self, key: str, p: Path) -> dict[str, Any]:
        mime = mimetypes.guess_type(key)[0] or "application/octet-stream"
        cache = ""
        etag = ""
        meta = p.with_name(p.name + ".meta")
        if meta.is_file():
            lines = meta.read_text(encoding="utf-8").splitlines()
            if len(lines) >= 1 and lines[0]:
                mime = lines[0]
            if len(lines) >= 2:
                cache = lines[1]
            if len(lines) >= 3:
                etag = lines[2]
        data = p.read_bytes()
        return {
            "mime": mime, "cache": cache, "etag": etag or _etag(data),
            "size": len(data),
        }

    def head(self, key: str) -> dict[str, Any] | None:
        try:
            p = self._path(key)
        except StorageError:
            return None
        if not p.is_file():
            return None
        meta = self._meta(key, p)
        return {"key": key, "size": meta["size"], "mime": meta["mime"], "etag": meta["etag"]}

    def get_bytes(self, key: str) -> bytes:
        p = self._path(key)
        if not p.is_file():
            raise FileNotFoundError(key)
        return p.read_bytes()

    def get_object(self, key: str, byte_range: str | None = None) -> dict[str, Any]:
        p = self._path(key)
        if not p.is_file():
            raise FileNotFoundError(key)
        meta = self._meta(key, p)
        data = p.read_bytes()
        total = len(data)
        parsed = parse_range(byte_range, total)
        content_range = None
        if parsed is not None:
            start, end = parsed
            body_data = data[start:end + 1]
            content_range = f"bytes {start}-{end}/{total}"
        else:
            body_data = data
        return {
            "body": io.BytesIO(body_data),
            "content_type": meta["mime"],
            "content_length": len(body_data),
            "content_range": content_range,
            "accept_ranges": "bytes",
            "etag": meta["etag"],
        }

    def iter_body(self, body: Any, chunk_size: int = 64 * 1024) -> Iterator[bytes]:
        try:
            while True:
                chunk = body.read(chunk_size)
                if not chunk:
                    break
                yield chunk
        finally:
            try:
                body.close()
            except Exception:  # noqa: BLE001
                pass

    def list_keys(self, prefix: str = "") -> list[str]:
        out: list[str] = []
        with self._lock:
            for p in self.root.rglob("*"):
                if not p.is_file() or p.name.endswith(".meta"):
                    continue
                rel = p.relative_to(self.root).as_posix()
                if rel.startswith(prefix):
                    out.append(rel)
        return sorted(out)

    def _prune_empty_dirs(self) -> None:
        dirs = sorted(
            [p for p in self.root.rglob("*") if p.is_dir()],
            key=lambda p: len(p.parts), reverse=True,
        )
        for d in dirs:
            try:
                if not any(d.iterdir()):
                    d.rmdir()
            except OSError:
                pass

    def delete(self, key: str) -> None:
        p = self._path(key)
        with self._lock:
            if p.exists():
                p.unlink()
            meta = p.with_name(p.name + ".meta")
            if meta.exists():
                meta.unlink()
            self._prune_empty_dirs()

    def delete_prefix(self, prefix: str) -> int:
        keys = self.list_keys(prefix)
        with self._lock:
            for key in keys:
                p = self._path(key)
                if p.exists():
                    p.unlink()
                meta = p.with_name(p.name + ".meta")
                if meta.exists():
                    meta.unlink()
            self._prune_empty_dirs()
        return len(keys)


class S3Storage:
    """S3-compatible storage (MinIO/S3) using boto3 lazily."""

    def __init__(self, cfg: Config) -> None:
        self.endpoint = cfg.s3_endpoint
        self.access_key = cfg.s3_access_key
        self.secret_key = cfg.s3_secret_key
        self.region = cfg.s3_region
        self.bucket = cfg.s3_bucket
        self._client_obj: Any = None
        self._lock = threading.RLock()
        self._bucket_ready = False

    def _client(self) -> Any:
        if self._client_obj is not None:
            return self._client_obj
        try:
            import boto3  # type: ignore
            from botocore.config import Config as BotoConfig  # type: ignore
        except Exception as exc:  # noqa: BLE001
            raise StorageError("boto3 tidak terpasang untuk storage s3") from exc
        with self._lock:
            if self._client_obj is None:
                self._client_obj = boto3.client(
                    "s3",
                    endpoint_url=self.endpoint,
                    aws_access_key_id=self.access_key,
                    aws_secret_access_key=self.secret_key,
                    region_name=self.region,
                    config=BotoConfig(
                        signature_version="s3v4",
                        s3={"addressing_style": "path"},
                        retries={"max_attempts": 3, "mode": "standard"},
                        connect_timeout=3,
                        read_timeout=60,
                    ),
                )
        return self._client_obj

    def _client_error(self, exc: Exception) -> tuple[str, int | None]:
        response = getattr(exc, "response", {}) or {}
        code = str((response.get("Error") or {}).get("Code") or "")
        status = (response.get("ResponseMetadata") or {}).get("HTTPStatusCode")
        return code, status

    def _is_not_found(self, exc: Exception) -> bool:
        code, status = self._client_error(exc)
        return code in ("404", "NoSuchBucket", "NoSuchKey", "NotFound") or status == 404

    def ensure_bucket(self) -> None:
        if self._bucket_ready:
            return
        client = self._client()
        try:
            client.head_bucket(Bucket=self.bucket)
        except Exception as exc:  # noqa: BLE001
            if self._is_not_found(exc):
                try:
                    client.create_bucket(Bucket=self.bucket)
                except Exception as create_exc:  # noqa: BLE001
                    code, _ = self._client_error(create_exc)
                    if code not in ("BucketAlreadyOwnedByYou", "BucketAlreadyExists"):
                        raise StorageError(f"gagal membuat bucket: {create_exc}") from create_exc
            else:
                raise StorageError(f"object storage tidak dapat diakses: {exc}") from exc
        self._bucket_ready = True

    def health(self) -> bool:
        try:
            self.ensure_bucket()
            self._client().head_bucket(Bucket=self.bucket)
            return True
        except Exception:  # noqa: BLE001
            return False

    def put_bytes(self, key: str, data: bytes, content_type: str = "application/octet-stream",
                  cache_control: str | None = None) -> str:
        self.ensure_bucket()
        extra: dict[str, Any] = {"ContentType": content_type or "application/octet-stream"}
        if cache_control:
            extra["CacheControl"] = cache_control
        try:
            self._client().put_object(Bucket=self.bucket, Key=key, Body=data, **extra)
        except Exception as exc:  # noqa: BLE001
            raise StorageError(f"gagal menyimpan objek: {exc}") from exc
        return key

    def put_file(self, key: str, path: str | Path, content_type: str = "application/octet-stream",
                 cache_control: str | None = None) -> str:
        self.ensure_bucket()
        extra: dict[str, Any] = {"ContentType": content_type or "application/octet-stream"}
        if cache_control:
            extra["CacheControl"] = cache_control
        try:
            with open(path, "rb") as fh:
                self._client().put_object(Bucket=self.bucket, Key=key, Body=fh, **extra)
        except Exception as exc:  # noqa: BLE001
            raise StorageError(f"gagal menyimpan file: {exc}") from exc
        return key

    def exists(self, key: str) -> bool:
        try:
            self.ensure_bucket()
            self._client().head_object(Bucket=self.bucket, Key=key)
            return True
        except Exception as exc:  # noqa: BLE001
            if self._is_not_found(exc):
                return False
            raise StorageError(f"gagal memeriksa objek: {exc}") from exc

    def head(self, key: str) -> dict[str, Any] | None:
        try:
            self.ensure_bucket()
            obj = self._client().head_object(Bucket=self.bucket, Key=key)
            return {
                "key": key,
                "size": int(obj.get("ContentLength") or 0),
                "mime": obj.get("ContentType") or "application/octet-stream",
                "etag": str(obj.get("ETag") or "").strip('"'),
            }
        except Exception as exc:  # noqa: BLE001
            if self._is_not_found(exc):
                return None
            raise StorageError(f"gagal membaca metadata objek: {exc}") from exc

    def get_bytes(self, key: str) -> bytes:
        self.ensure_bucket()
        try:
            obj = self._client().get_object(Bucket=self.bucket, Key=key)
            return bytes(obj["Body"].read())
        except Exception as exc:  # noqa: BLE001
            if self._is_not_found(exc):
                raise FileNotFoundError(key) from exc
            raise StorageError(f"gagal membaca objek: {exc}") from exc

    def get_object(self, key: str, byte_range: str | None = None) -> dict[str, Any]:
        self.ensure_bucket()
        kwargs: dict[str, Any] = {"Bucket": self.bucket, "Key": key}
        if byte_range:
            kwargs["Range"] = byte_range
        try:
            obj = self._client().get_object(**kwargs)
        except Exception as exc:  # noqa: BLE001
            if self._is_not_found(exc):
                raise FileNotFoundError(key) from exc
            code, status = self._client_error(exc)
            if code in ("InvalidRange", "416") or status == 416:
                raise ValueError("range tidak valid") from exc
            raise StorageError(f"gagal streaming objek: {exc}") from exc
        return {
            "body": obj["Body"],
            "content_type": obj.get("ContentType") or "application/octet-stream",
            "content_length": int(obj.get("ContentLength") or 0),
            "content_range": obj.get("ContentRange"),
            "accept_ranges": obj.get("AcceptRanges") or "bytes",
            "etag": str(obj.get("ETag") or "").strip('"'),
        }

    def iter_body(self, body: Any, chunk_size: int = 64 * 1024) -> Iterator[bytes]:
        try:
            while True:
                chunk = body.read(chunk_size)
                if not chunk:
                    break
                yield chunk
        finally:
            try:
                body.close()
            except Exception:  # noqa: BLE001
                pass

    def list_keys(self, prefix: str = "") -> list[str]:
        self.ensure_bucket()
        try:
            paginator = self._client().get_paginator("list_objects_v2")
            keys: list[str] = []
            for page in paginator.paginate(Bucket=self.bucket, Prefix=prefix):
                for item in page.get("Contents") or []:
                    keys.append(str(item["Key"]))
            return sorted(keys)
        except Exception as exc:  # noqa: BLE001
            raise StorageError(f"gagal list objek: {exc}") from exc

    def delete(self, key: str) -> None:
        self.ensure_bucket()
        try:
            self._client().delete_object(Bucket=self.bucket, Key=key)
        except Exception as exc:  # noqa: BLE001
            raise StorageError(f"gagal menghapus objek: {exc}") from exc

    def delete_prefix(self, prefix: str) -> int:
        keys = self.list_keys(prefix)
        if not keys:
            return 0
        self.ensure_bucket()
        removed = 0
        try:
            for i in range(0, len(keys), 500):
                batch = keys[i:i + 500]
                resp = self._client().delete_objects(
                    Bucket=self.bucket,
                    Delete={"Objects": [{"Key": k} for k in batch], "Quiet": True},
                )
                removed += len(batch) - len(resp.get("Errors") or [])
        except Exception as exc:  # noqa: BLE001
            raise StorageError(f"gagal menghapus prefix objek: {exc}") from exc
        return removed


def build_storage(cfg: Config) -> MemoryStorage | FSStorage | S3Storage:
    driver = cfg.storage_driver.lower()
    if driver == "memory":
        return MemoryStorage()
    if driver == "fs":
        return FSStorage(cfg.storage_dir)
    if driver == "s3":
        return S3Storage(cfg)
    raise StorageError(f"storage driver tidak dikenal: {driver}")
