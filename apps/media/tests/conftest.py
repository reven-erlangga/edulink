from __future__ import annotations

import pytest

from tests.helpers import build_test_env


@pytest.fixture()
def env():
    return build_test_env()
