"""Unit ObjectStorage dengan fake boto client (tanpa MinIO)."""
from __future__ import annotations

import io

import pytest
from botocore.exceptions import ClientError

from app.services.storage import ObjectStorage, StorageError


def _err(code: str, status: int = 404) -> ClientError:
    return ClientError({"Error": {"Code": code}, "ResponseMetadata": {"HTTPStatusCode": status}}, "op")


class FakeBody(io.BytesIO):
    pass


class FakeClient:
    def __init__(self, bucket_missing: bool = True) -> None:
        self.bucket_missing = bucket_missing
        self.objects: dict[str, bytes] = {}
        self.mime: dict[str, str] = {}
        self.created = False
        self.fail_head_object = False

    def head_bucket(self, Bucket):  # noqa: N803
        if self.bucket_missing:
            raise _err("404")
        return {}

    def create_bucket(self, Bucket):  # noqa: N803
        self.bucket_missing = False
        self.created = True
        return {}

    def put_object(self, Bucket, Key, Body, **kw):  # noqa: N803, ANN001
        data = Body.read() if hasattr(Body, "read") else bytes(Body)
        self.objects[Key] = data
        self.mime[Key] = kw.get("ContentType", "")
        return {"ETag": '"abc"'}

    def head_object(self, Bucket, Key):  # noqa: N803
        if self.fail_head_object:
            raise _err("AccessDenied", 403)
        if Key not in self.objects:
            raise _err("NoSuchKey")
        return {"ContentLength": len(self.objects[Key]), "ContentType": self.mime[Key], "ETag": '"abc"'}

    def get_object(self, Bucket, Key, **kw):  # noqa: N803, ANN001
        if Key not in self.objects:
            raise _err("NoSuchKey")
        return {"Body": FakeBody(self.objects[Key]), "ContentLength": len(self.objects[Key])}

    def list_objects_v2(self, Bucket, Prefix=""):  # noqa: N803, ANN001
        contents = [{"Key": k} for k in sorted(self.objects) if k.startswith(Prefix)]
        return {"Contents": contents} if contents else {}

    def delete_object(self, Bucket, Key):  # noqa: N803
        self.objects.pop(Key, None)
        return {}

    def delete_objects(self, Bucket, Delete):  # noqa: N803, ANN001
        for o in Delete.get("Objects", []):
            self.objects.pop(o["Key"], None)
        return {}

    def generate_presigned_url(self, method=None, **kw):  # noqa: ANN001, ANN202
        return f"https://s3.test/{kw['Params']['Key']}?sig=1"

    def get_paginator(self, name):  # noqa: ANN001, ANN202
        fake = self

        class Paginator:
            def paginate(self, Bucket, Prefix=""):  # noqa: N803, ANN001, ANN202
                yield fake.list_objects_v2(Bucket=Bucket, Prefix=Prefix)

        return Paginator()


def _storage(fake: FakeClient) -> ObjectStorage:
    st = ObjectStorage()
    st._client = lambda: fake  # type: ignore[method-assign]
    return st


def test_bucket_create_and_crud():
    fake = FakeClient(bucket_missing=True)
    st = _storage(fake)
    st.ensure_bucket()
    assert fake.created
    st.ensure_bucket()  # cached
    assert st.health() is True
    assert st.put_bytes("a/b.txt", b"halo", "text/plain") == "a/b.txt"
    assert st.exists("a/b.txt") and not st.exists("a/x.txt")
    assert st.get_bytes("a/b.txt") == b"halo"
    head = st.head("a/b.txt")
    assert head and head["size"] == 4 and head["mime"] == "text/plain"
    assert st.head("a/x.txt") is None
    obj = st.get_object("a/b.txt")
    assert obj["content_length"] == 4
    assert b"".join(st.iter_body(obj["body"])) == b"halo"
    assert list(st.list_keys("a/")) == ["a/b.txt"]
    assert st.presigned_get_url("a/b.txt").startswith("https://s3.test/")
    assert st.presigned_put_url("a/b.txt", "image/png").startswith("https://s3.test/a/b.txt")
    st.delete("a/b.txt")
    assert not st.exists("a/b.txt")
    fake.fail_head_object = True
    with pytest.raises(StorageError):
        st.exists("a/b.txt")


def test_put_file_and_range_errors(tmp_path):
    fake = FakeClient(bucket_missing=False)
    st = _storage(fake)
    f = tmp_path / "x.bin"
    f.write_bytes(b"file-data")
    assert st.put_file("x.bin", f) == "x.bin"
    assert st.get_bytes("x.bin") == b"file-data"
    with pytest.raises(FileNotFoundError):
        st.get_object("missing.bin")
    fake.fail_head_object = True
    with pytest.raises(StorageError):
        st.head("x.bin")


def test_unavailable_bucket_health_false_and_ensure_raises():
    class DownClient(FakeClient):
        def head_bucket(self, Bucket):  # noqa: N803, ANN001
            raise _err("AccessDenied", 403)

    st = _storage(DownClient(bucket_missing=False))
    assert st.health() is False
    with pytest.raises(StorageError):
        st.ensure_bucket()


def test_get_bytes_missing_raises_file_not_found():
    st = _storage(FakeClient(bucket_missing=False))
    with pytest.raises(FileNotFoundError):
        st.get_bytes("nope.txt")


def test_delete_prefix_counts():
    fake = FakeClient(bucket_missing=False)
    st = _storage(fake)
    st.put_bytes("p/1", b"1")
    st.put_bytes("p/2", b"2")
    st.put_bytes("q/1", b"3")
    assert st.delete_prefix("p/") == 2
    assert list(st.list_keys("q/")) == ["q/1"]
