from __future__ import annotations

import logging
from typing import Any

import requests

from app.features.cbt.service import ExamNotifier

log = logging.getLogger("cbt.integrations")


class MessagingNotifier(ExamNotifier):
    """Publishes exam notifications through the Messaging service HTTP API."""

    def __init__(self, base_url: str, timeout_seconds: int = 3) -> None:
        self.base_url = base_url.rstrip("/")
        self.timeout = max(1, int(timeout_seconds))

    def notify_exam_published(self, *, token: str, org_id: str, school_id: str, title: str, body: str,
                              link: str, recipients: list[dict[str, Any]]) -> None:
        headers = {"Authorization": f"Bearer {token}", "Content-Type": "application/json"}
        for student in recipients:
            user_id = student.get("user_id")
            if not user_id:
                continue
            try:
                res = requests.post(
                    f"{self.base_url}/api/v1/notifications",
                    headers=headers,
                    json={
                        "user_id": user_id,
                        "title": title,
                        "body": body,
                        "category": "exam",
                        "link": link,
                        "school_id": school_id,
                    },
                    timeout=self.timeout,
                )
                if res.status_code >= 400:
                    log.warning("messaging notification failed for %s: HTTP %s", user_id, res.status_code)
            except Exception as exc:  # noqa: BLE001
                log.warning("messaging notification failed for %s: %s", user_id, exc)
