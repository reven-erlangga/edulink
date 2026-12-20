"""Mailer SMTP ringan (stdlib) — EnvKit Mailpit di dev, SMTP biasa di prod.

Aturan:
- Fail-open: email gagal TIDAK boleh menggagalkan mutation (undangan/reset
  tetap valid, token dikembalikan ke admin untuk disalurkan manual).
- PII: jangan log alamat email utuh — mask via `app.core.pii.mask_pii`.
- Konfig: `EDULINK_SMTP_*` utama, fallback `MAIL_*` / `MAIL_SMTP_*`
  (Laravel-style) agar satu .env bisa dipakai dua app.
- Dev default: 127.0.0.1:1025 tanpa auth & tanpa enkripsi (Mailpit).
  `MAIL_USERNAME=null` / `""` dianggap None (tanpa auth).
"""
from __future__ import annotations

import logging
import os
from typing import Any
import smtplib
from email.message import EmailMessage

from app.core.config import settings
from app.core.pii import mask_text as mask_pii

log = logging.getLogger(__name__)


def _none_if_null(v: str | None) -> str | None:
    if v is None:
        return None
    s = v.strip().strip("'\"")
    if not s or s.lower() in ("null", "none", "nil"):
        return None
    return s


def mail_config() -> dict[str, Any]:
    s = settings()
    host = os.getenv("MAIL_SMTP_HOST") or os.getenv("MAIL_HOST") or s.smtp_host
    port_raw = os.getenv("MAIL_SMTP_PORT") or os.getenv("MAIL_PORT") or str(s.smtp_port)
    try:
        port = int(str(port_raw).strip())
    except ValueError:
        port = 1025
    # 8025 adalah Web UI Mailpit — koreksi otomatis ke SMTP 1025 bila tertukar
    if port == 8025:
        log.warning("MAIL port 8025 adalah Web UI Mailpit — pakai SMTP 1025")
        port = 1025
    username = _none_if_null(os.getenv("MAIL_SMTP_USER") or os.getenv("MAIL_USERNAME") or s.smtp_username)
    password = _none_if_null(os.getenv("MAIL_SMTP_PASSWORD") or os.getenv("MAIL_PASSWORD") or s.smtp_password)
    encryption = _none_if_null(
        os.getenv("MAIL_SMTP_ENCRYPTION") or os.getenv("MAIL_ENCRYPTION") or s.smtp_encryption
    )
    mail_from = os.getenv("MAIL_FROM_ADDRESS") or s.mail_from
    mail_from_name = os.getenv("MAIL_FROM_NAME") or s.mail_from_name
    frontend_url = os.getenv("EDULINK_FRONTEND_URL") or s.frontend_url
    return {
        "host": host, "port": port, "username": username, "password": password,
        "encryption": (encryption or "").lower() or None,
        "mail_from": mail_from, "mail_from_name": mail_from_name,
        "frontend_url": frontend_url.rstrip("/"),
    }


def send_mail(to: str, subject: str, text: str, html: str | None = None) -> bool:
    """Kirim 1 email. Return True bila diterima server SMTP. Fail-open (False)."""
    cfg = mail_config()
    if not (to or "").strip():
        log.warning("send_mail skip: alamat tujuan kosong")
        return False
    msg = EmailMessage()
    msg["From"] = f"{cfg['mail_from_name']} <{cfg['mail_from']}>"
    msg["To"] = to.strip()
    msg["Subject"] = subject
    msg.set_content(text)
    if html:
        msg.add_alternative(html, subtype="html")
    try:
        if cfg["encryption"] in ("ssl", "smtps"):
            with smtplib.SMTP_SSL(cfg["host"], cfg["port"], timeout=8) as smtp:
                if cfg["username"]:
                    smtp.login(cfg["username"], cfg["password"] or "")
                smtp.send_message(msg)
        else:
            with smtplib.SMTP(cfg["host"], cfg["port"], timeout=8) as smtp:
                smtp.ehlo()
                if cfg["encryption"] in ("tls", "starttls"):
                    smtp.starttls()
                    smtp.ehlo()
                if cfg["username"]:
                    smtp.login(cfg["username"], cfg["password"] or "")
                smtp.send_message(msg)
        log.info("email terkirim ke %s subj=%s", mask_pii(to), subject)
        return True
    except Exception as e:  # noqa: BLE001 — fail-open, jangan gagalkan mutation
        log.warning("email gagal ke %s: %s", mask_pii(to), e)
        return False


# --- Template Bahasa Indonesia (id-ID) ---------------------------------------

def invitation_mail(full_name: str, org_name: str, role: str, token: str, frontend_url: str) -> tuple[str, str]:
    link = f"{frontend_url}/auth/activate?token={token}"
    subject = f"Undangan akun {org_name} — EduLink"
    text = (
        f"Halo {full_name},\n\n"
        f"Anda diundang sebagai {role} di {org_name}.\n"
        f"Aktivasi (berlaku 7 hari, sekali pakai):\n{link}\n\n"
        f"Jika tombol tidak bisa diklik, salin tautan ke browser.\n"
        f"Abaikan email ini jika Anda tidak mengenal undangan ini.\n\n"
        f"— {org_name} via EduLink"
    )
    return subject, text


def reset_mail(full_name: str, org_name: str, token: str, frontend_url: str) -> tuple[str, str]:
    link = f"{frontend_url}/auth/lupa-password?token={token}"
    subject = f"Reset password {org_name} — EduLink"
    text = (
        f"Halo {full_name},\n\n"
        f"Admin membuatkan tautan reset password untuk akun Anda di {org_name}.\n"
        f"Tautan (berlaku 24 jam, sekali pakai):\n{link}\n\n"
        f"Jika Anda tidak meminta ini, abaikan — akun tetap aman.\n\n"
        f"— {org_name} via EduLink"
    )
    return subject, text


def welcome_mail(full_name: str, org_name: str, frontend_url: str) -> tuple[str, str]:
    subject = f"Akun {org_name} aktif — selamat datang"
    text = (
        f"Halo {full_name},\n\n"
        f"Akun Anda di {org_name} sudah aktif. Masuk di:\n{frontend_url}/auth/masuk\n\n"
        f"— EduLink"
    )
    return subject, text
