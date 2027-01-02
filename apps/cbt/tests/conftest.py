from __future__ import annotations

import uuid

import pytest

from app.config import Config
from app.features.cbt.repository import MemoryCbtRepository
from app.features.cbt.service import CbtService
from app.main import create_app
from tests.helpers import FakeNotifier, ORG, SECRET, seed_refs

@pytest.fixture()
def env():
    cfg = Config(host="127.0.0.1", port=0, db_store="memory", jwt_secret=SECRET, jwt_issuer="edulink",
                 messaging_url="", max_violations=3, event_debounce_seconds=3,
                 proctor_arm_delay_ms=1200, heartbeat_seconds=15, submit_grace_seconds=20)
    repo = MemoryCbtRepository()
    seed_refs(repo)
    notifier = FakeNotifier()
    app = create_app(cfg, repo=repo, notifier=notifier)
    app.config.update(TESTING=True)
    service: CbtService = app.extensions["cbt_service"]
    return {
        "cfg": cfg, "repo": repo, "notifier": notifier, "app": app, "service": service,
        "client": app.test_client(),
    }
