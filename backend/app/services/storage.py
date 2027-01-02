"""Object storage S3-compatible (MinIO EnvKit / S3 / R2).

Semua file user (avatar, lampiran chat, materi, video + segmen HLS) disimpan di
MinIO; API hanya menyajikan stream/proxy sehingga bucket tetap privat dan URL
stabil (tidak kedaluwarsa seperti presigned URL).

Konfigurasi lewat env `EDULINK_S3_*` (default MinIO EnvKit 127.0.0.1:9500).
"""
from __future__ import annotations

import threading
from functools import lru_cache
from pathlib import Path
from typing import Any, Iterable, Iterator

import boto3
from botocore.config import Config
from botocore.exceptions import ClientError

from app.core.config import settings


class StorageError(RuntimeError):
    """Kesalahan object storage (dipetakan ke HTTP 503 oleh endpoint)."""


class ObjectStorage:
    def __init__(self) -> None:
        self._local = threading.local()
        self._bucket_lock = threading.Lock()
        self._bucket_ready = False

    # ── boto3 client (thread-local: aman untuk threadpool upload/transcode) ──
    def _build_client(self, endpoint: str) -> Any:
        cfg = settings()
        return boto3.client(
            "s3",
            endpoint_url=endpoint,
            aws_access_key_id=cfg.s3_access_key,
            aws_secret_access_key=cfg.s3_secret_key,
            region_name=cfg.s3_region,
            config=Config(
                signature_version="s3v4",
                s3={"addressing_style": "path"},
                retries={"max_attempts": 3, "mode": "standard"},
                connect_timeout=3,
                read_timeout=60,
            ),
        )

    def _client(self) -> Any:
        client = getattr(self._local, "client", None)
        if client is None:
            client = self._build_client(settings().s3_endpoint)
            self._local.client = client
        return client

    def _presign_client(self) -> Any:
        """Client whose endpoint appears in the signed URL (browser reachable)."""
        public = (settings().s3_public_endpoint or "").strip()
        if not public:
            return self._client()
        client = getattr(self._local, "presign_client", None)
        if client is None or getattr(self._local, "presign_endpoint", None) != public:
            client = self._build_client(public)
            self._local.presign_client = client
            self._local.presign_endpoint = public
        return client

    @property
    def bucket(self) -> str:
        return str(settings().s3_bucket)

    def ensure_bucket(self) -> None:
        if self._bucket_ready:
            return
        with self._bucket_lock:
            if self._bucket_ready:
                return
            client = self._client()
            try:
                client.head_bucket(Bucket=self.bucket)
            except ClientError as exc:
                code = str((exc.response.get("Error") or {}).get("Code") or "")
                status = (exc.response.get("ResponseMetadata") or {}).get("HTTPStatusCode")
                if code in ("404", "NoSuchBucket", "NotFound") or status == 404:
                    try:
                        client.create_bucket(Bucket=self.bucket)
                    except ClientError as create_exc:
                        ccode = str((create_exc.response.get("Error") or {}).get("Code") or "")
                        if ccode not in ("BucketAlreadyOwnedByYou", "BucketAlreadyExists"):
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

    # ── tulis ────────────────────────────────────────────────────────────────
    def put_bytes(
        self,
        key: str,
        data: bytes,
        content_type: str = "application/octet-stream",
        cache_control: str | None = None,
    ) -> str:
        self.ensure_bucket()
        extra: dict[str, Any] = {"ContentType": content_type or "application/octet-stream"}
        if cache_control:
            extra["CacheControl"] = cache_control
        try:
            self._client().put_object(Bucket=self.bucket, Key=key, Body=data, **extra)
        except ClientError as exc:
            raise StorageError(f"gagal menyimpan objek: {exc}") from exc
        return key

    def put_file(
        self,
        key: str,
        path: str | Path,
        content_type: str = "application/octet-stream",
        cache_control: str | None = None,
    ) -> str:
        self.ensure_bucket()
        extra: dict[str, Any] = {"ContentType": content_type or "application/octet-stream"}
        if cache_control:
            extra["CacheControl"] = cache_control
        try:
            with open(path, "rb") as fh:
                self._client().put_object(Bucket=self.bucket, Key=key, Body=fh, **extra)
        except ClientError as exc:
            raise StorageError(f"gagal menyimpan file: {exc}") from exc
        return key

    # ── baca / metadata ──────────────────────────────────────────────────────
    def exists(self, key: str) -> bool:
        try:
            self.ensure_bucket()
            self._client().head_object(Bucket=self.bucket, Key=key)
            return True
        except ClientError as exc:
            code = str((exc.response.get("Error") or {}).get("Code") or "")
            status = (exc.response.get("ResponseMetadata") or {}).get("HTTPStatusCode")
            if code in ("404", "NoSuchKey", "NotFound") or status == 404:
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
        except ClientError as exc:
            code = str((exc.response.get("Error") or {}).get("Code") or "")
            status = (exc.response.get("ResponseMetadata") or {}).get("HTTPStatusCode")
            if code in ("404", "NoSuchKey", "NotFound") or status == 404:
                return None
            raise StorageError(f"gagal membaca metadata objek: {exc}") from exc

    def get_bytes(self, key: str) -> bytes:
        self.ensure_bucket()
        try:
            obj = self._client().get_object(Bucket=self.bucket, Key=key)
            return bytes(obj["Body"].read())
        except ClientError as exc:
            code = str((exc.response.get("Error") or {}).get("Code") or "")
            status = (exc.response.get("ResponseMetadata") or {}).get("HTTPStatusCode")
            if code in ("404", "NoSuchKey", "NotFound") or status == 404:
                raise FileNotFoundError(key) from exc
            raise StorageError(f"gagal membaca objek: {exc}") from exc

    def get_object(self, key: str, byte_range: str | None = None) -> dict[str, Any]:
        """Ambil objek (opsional Range: bytes=start-end) untuk streaming."""
        self.ensure_bucket()
        kwargs: dict[str, Any] = {"Bucket": self.bucket, "Key": key}
        if byte_range:
            kwargs["Range"] = byte_range
        try:
            obj = self._client().get_object(**kwargs)
        except ClientError as exc:
            code = str((exc.response.get("Error") or {}).get("Code") or "")
            status = (exc.response.get("ResponseMetadata") or {}).get("HTTPStatusCode")
            if code in ("404", "NoSuchKey", "NotFound") or status == 404:
                raise FileNotFoundError(key) from exc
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

    def list_keys(self, prefix: str) -> Iterable[str]:
        self.ensure_bucket()
        try:
            paginator = self._client().get_paginator("list_objects_v2")
            for page in paginator.paginate(Bucket=self.bucket, Prefix=prefix):
                for item in page.get("Contents") or []:
                    yield str(item["Key"])
        except ClientError as exc:
            raise StorageError(f"gagal list objek: {exc}") from exc

    # ── hapus ────────────────────────────────────────────────────────────────
    def delete(self, key: str) -> None:
        self.ensure_bucket()
        try:
            self._client().delete_object(Bucket=self.bucket, Key=key)
        except ClientError as exc:
            raise StorageError(f"gagal menghapus objek: {exc}") from exc

    def delete_prefix(self, prefix: str) -> int:
        keys = [k for k in self.list_keys(prefix)]
        if not keys:
            return 0
        self.ensure_bucket()
        removed = 0
        try:
            for i in range(0, len(keys), 500):
                batch = keys[i : i + 500]
                resp = self._client().delete_objects(
                    Bucket=self.bucket,
                    Delete={"Objects": [{"Key": k} for k in batch], "Quiet": True},
                )
                removed += len(batch) - len(resp.get("Errors") or [])
        except ClientError as exc:
            raise StorageError(f"gagal menghapus prefix objek: {exc}") from exc
        return removed

    def presigned_get_url(self, key: str, expires_seconds: int = 3600) -> str:
        self.ensure_bucket()
        url: str = self._presign_client().generate_presigned_url(
            "get_object",
            Params={"Bucket": self.bucket, "Key": key},
            ExpiresIn=expires_seconds,
        )
        return url

    def presigned_put_url(
        self,
        key: str,
        content_type: str = "application/octet-stream",
        expires_seconds: int = 900,
    ) -> str:
        """Short-lived browser upload URL for the presigned upload flow (plans/35 §10)."""
        self.ensure_bucket()
        url: str = self._presign_client().generate_presigned_url(
            "put_object",
            Params={"Bucket": self.bucket, "Key": key, "ContentType": content_type},
            ExpiresIn=expires_seconds,
        )
        return url


@lru_cache
def get_storage() -> ObjectStorage:
    return ObjectStorage()
