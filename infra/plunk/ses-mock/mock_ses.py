#!/usr/bin/env python3
"""Local AWS SES/STS mock for Plunk development and E2E tests.

Plunk's @aws-sdk/client-ses version does not honor AWS_ENDPOINT_URL, so Compose
maps email.us-east-1.amazonaws.com and sts.us-east-1.amazonaws.com to this
container via network aliases. The server generates a local CA + certificate at
runtime (trusted by Plunk via NODE_EXTRA_CA_CERTS) and forwards SendRawEmail
messages to Mailpit over SMTP.
"""

from __future__ import annotations

import base64
import email
import email.policy
import email.utils
import json
import os
import re
import smtplib
import ssl
import subprocess
import sys
import time
import urllib.parse
import uuid
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from xml.sax.saxutils import escape

CERT_DIR = Path(os.environ.get("CERT_DIR", "/certs"))
CA_CERT = CERT_DIR / "ca.crt"
CA_KEY = CERT_DIR / "ca.key"
SERVER_CERT = CERT_DIR / "server.crt"
SERVER_KEY = CERT_DIR / "server.key"
SERVER_CSR = CERT_DIR / "server.csr"
SERVER_EXT = CERT_DIR / "server.ext"
CA_SERIAL = CERT_DIR / "ca.srl"

SMTP_HOST = os.environ.get("MAILPIT_HOST", "plunk-mailpit")
SMTP_PORT = int(os.environ.get("MAILPIT_PORT", "1025"))
MOCK_PORT = int(os.environ.get("MOCK_PORT", "443"))
SES_NS = "http://ses.amazonaws.com/doc/2010-12-01/"
STS_NS = "https://sts.amazonaws.com/doc/2011-06-15/"


def run_openssl(args: list[str]) -> None:
    subprocess.run(
        ["openssl", *args],
        check=True,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
    )


def ensure_certs() -> None:
    if all(p.exists() for p in (CA_CERT, CA_KEY, SERVER_CERT, SERVER_KEY)):
        return
    CERT_DIR.mkdir(parents=True, exist_ok=True)
    os.chmod(CERT_DIR, 0o755)
    run_openssl(
        [
            "req",
            "-x509",
            "-newkey",
            "rsa:2048",
            "-nodes",
            "-keyout",
            str(CA_KEY),
            "-out",
            str(CA_CERT),
            "-days",
            "3650",
            "-subj",
            "/CN=EduLink Plunk Local SES Mock CA",
            "-addext",
            "basicConstraints=critical,CA:TRUE",
            "-addext",
            "keyUsage=critical,keyCertSign,cRLSign",
        ]
    )
    run_openssl(
        [
            "req",
            "-newkey",
            "rsa:2048",
            "-nodes",
            "-keyout",
            str(SERVER_KEY),
            "-out",
            str(SERVER_CSR),
            "-subj",
            "/CN=email.us-east-1.amazonaws.com",
        ]
    )
    SERVER_EXT.write_text(
        "\n".join(
            [
                "basicConstraints=CA:FALSE",
                "keyUsage=digitalSignature,keyEncipherment",
                "extendedKeyUsage=serverAuth",
                "subjectAltName=DNS:email.us-east-1.amazonaws.com,DNS:sts.us-east-1.amazonaws.com,DNS:localhost,IP:127.0.0.1",
            ]
        )
        + "\n",
        encoding="utf-8",
    )
    run_openssl(
        [
            "x509",
            "-req",
            "-in",
            str(SERVER_CSR),
            "-CA",
            str(CA_CERT),
            "-CAkey",
            str(CA_KEY),
            "-CAcreateserial",
            "-out",
            str(SERVER_CERT),
            "-days",
            "3650",
            "-sha256",
            "-extfile",
            str(SERVER_EXT),
        ]
    )
    CA_CERT.chmod(0o644)
    SERVER_CERT.chmod(0o644)
    SERVER_KEY.chmod(0o600)


def xml_response(action: str, namespace: str, result_xml: str = "", extra: str = "") -> str:
    result = f"<{action}Result>{result_xml}</{action}Result>" if result_xml else f"<{action}Result/>"
    return (
        '<?xml version="1.0" encoding="UTF-8"?>\n'
        f'<{action}Response xmlns="{namespace}">'
        f"{result}{extra}"
        f"<ResponseMetadata><RequestId>{uuid.uuid4()}</RequestId></ResponseMetadata>"
        f"</{action}Response>"
    )


def error_response(action: str, namespace: str, code: str, message: str, status: int = 400) -> tuple[int, str]:
    body = (
        '<?xml version="1.0" encoding="UTF-8"?>\n'
        f'<ErrorResponse xmlns="{namespace}">'
        f"<Error><Type>Sender</Type><Code>{escape(code)}</Code><Message>{escape(message)}</Message></Error>"
        f"<RequestId>{uuid.uuid4()}</RequestId>"
        "</ErrorResponse>"
    )
    return status, body


def parse_params(handler: BaseHTTPRequestHandler) -> dict[str, str]:
    parsed = urllib.parse.urlparse(handler.path)
    params = {
        k: v[-1]
        for k, v in urllib.parse.parse_qs(parsed.query, keep_blank_values=True).items()
    }
    if handler.command == "POST":
        length = int(handler.headers.get("Content-Length", "0") or "0")
        raw = handler.rfile.read(length) if length > 0 else b""
        decoded = raw.decode("utf-8", "replace")
        content_type = handler.headers.get("Content-Type", "")
        if "json" in content_type and decoded:
            try:
                data = json.loads(decoded)
                if isinstance(data, dict):
                    params.update({str(k): str(v) for k, v in data.items()})
            except json.JSONDecodeError:
                pass
        elif decoded:
            params.update(
                {
                    k: v[-1]
                    for k, v in urllib.parse.parse_qs(
                        decoded, keep_blank_values=True
                    ).items()
                }
            )
    return params


def raw_message_b64(params: dict[str, str]) -> str | None:
    if params.get("RawMessage.Data"):
        return params["RawMessage.Data"]
    for key, value in params.items():
        if key.endswith("RawMessage.Data") or key == "RawMessage[Data]":
            return value
    return None


def member_values(params: dict[str, str], prefix: str) -> list[str]:
    pattern = re.compile(rf"^{re.escape(prefix)}\.member\.(\d+)$")
    found: list[tuple[int, str]] = []
    for key, value in params.items():
        match = pattern.match(key)
        if match:
            found.append((int(match.group(1)), value))
    found.sort(key=lambda item: item[0])
    return [value for _, value in found]


def forward_to_mailpit(raw: bytes, params: dict[str, str]) -> None:
    message = email.message_from_bytes(raw, policy=email.policy.default)
    from_addr = email.utils.parseaddr(str(message.get("From", "")))[1]
    if not from_addr:
        from_addr = params.get("Source", "noreply@edulink.local")
    recipients: list[str] = []
    for header in ("To", "Cc", "Bcc"):
        for _, address in email.utils.getaddresses(message.get_all(header, [])):
            if address and address not in recipients:
                recipients.append(address)
    for address in member_values(params, "Destinations"):
        if address and address not in recipients:
            recipients.append(address)
    if not recipients:
        recipients.append("undisclosed-recipients:;")

    last_error: Exception | None = None
    for attempt in range(3):
        try:
            with smtplib.SMTP(SMTP_HOST, SMTP_PORT, timeout=10) as smtp:
                smtp.sendmail(from_addr, recipients, raw)
            return
        except Exception as exc:  # noqa: BLE001 - retried and surfaced as SES failure
            last_error = exc
            if attempt < 2:
                time.sleep(0.5)
    raise RuntimeError(f"Mailpit forward failed: {last_error}")


def handle_action(action: str, params: dict[str, str]) -> tuple[int, str, str]:
    """Return (http_status, content_type, body)."""
    if action == "GetCallerIdentity":
        result = (
            "<Arn>arn:aws:iam::123456789012:root</Arn>"
            "<UserId>AIDALOCALMOCK0000000</UserId>"
            "<Account>123456789012</Account>"
        )
        return 200, "text/xml", xml_response(action, STS_NS, result)

    if action == "SendRawEmail":
        encoded = raw_message_b64(params)
        if not encoded:
            status, body = error_response(action, SES_NS, "MissingParameter", "RawMessage.Data is required")
            return status, "text/xml", body
        try:
            raw = base64.b64decode(encoded)
            forward_to_mailpit(raw, params)
        except Exception as exc:  # noqa: BLE001
            print(f"[plunk-ses-mock] SendRawEmail failed: {exc}", flush=True)
            status, body = error_response(
                action, SES_NS, "MessageRejected", "Local mail capture unavailable", 500
            )
            return status, "text/xml", body
        print("[plunk-ses-mock] SendRawEmail captured", flush=True)
        return 200, "text/xml", xml_response(
            action, SES_NS, f"<MessageId>{uuid.uuid4()}</MessageId>"
        )

    if action == "GetSendQuota":
        result = (
            "<Max24HourSend>50000.0</Max24HourSend>"
            "<MaxSendRate>14.0</MaxSendRate>"
            "<SentLast24Hours>0.0</SentLast24Hours>"
        )
        return 200, "text/xml", xml_response(action, SES_NS, result)

    if action == "DescribeConfigurationSet":
        name = escape(params.get("ConfigurationSetName", "plunk-configuration-set"))
        result = (
            f"<ConfigurationSet><Name>{name}</Name>"
            "<SendingOptions><SendingEnabled>true</SendingEnabled></SendingOptions>"
            "</ConfigurationSet>"
        )
        return 200, "text/xml", xml_response(action, SES_NS, result)

    if action == "VerifyDomainDkim":
        tokens = "".join(
            f"<member>{escape(f'local{index}' + '0' * (32 - len(f'local{index}')))}</member>"
            for index in range(1, 4)
        )
        return 200, "text/xml", xml_response(action, SES_NS, f"<DkimTokens>{tokens}</DkimTokens>")

    if action == "GetIdentityVerificationAttributes":
        identities = member_values(params, "Identities")
        entries = "".join(
            f"<entry><key>{escape(identity)}</key><value>"
            "<VerificationStatus>Success</VerificationStatus>"
            "<VerificationToken>local-token</VerificationToken>"
            "</value></entry>"
            for identity in identities
        )
        return 200, "text/xml", xml_response(
            action, SES_NS, f"<VerificationAttributes>{entries}</VerificationAttributes>"
        )

    if action == "GetIdentityDkimAttributes":
        identities = member_values(params, "Identities")
        entries = []
        for identity in identities:
            tokens = "".join(
                f"<member>{escape(f'local{index}' + '0' * (32 - len(f'local{index}')))}</member>"
                for index in range(1, 4)
            )
            entries.append(
                f"<entry><key>{escape(identity)}</key><value>"
                "<DkimEnabled>true</DkimEnabled>"
                "<DkimVerificationStatus>Success</DkimVerificationStatus>"
                f"<DkimTokens>{tokens}</DkimTokens>"
                "</value></entry>"
            )
        return 200, "text/xml", xml_response(
            action, SES_NS, f"<DkimAttributes>{''.join(entries)}</DkimAttributes>"
        )

    if action == "GetIdentityMailFromDomainAttributes":
        identities = member_values(params, "Identities")
        entries = "".join(
            f"<entry><key>{escape(identity)}</key><value>"
            f"<MailFromDomain>plunk.{escape(identity)}</MailFromDomain>"
            "<MailFromDomainStatus>Success</MailFromDomainStatus>"
            "<BehaviorOnMXFailure>UseDefaultValue</BehaviorOnMXFailure>"
            "</value></entry>"
            for identity in identities
        )
        return 200, "text/xml", xml_response(
            action, SES_NS, f"<MailFromDomainAttributes>{entries}</MailFromDomainAttributes>"
        )

    if action == "ListIdentities":
        identities = member_values(params, "Identities")
        members = "".join(f"<member>{escape(identity)}</member>" for identity in identities)
        return 200, "text/xml", xml_response(
            action, SES_NS, f"<Identities>{members}</Identities>"
        )

    # Remaining SES mutations (SetIdentityMailFromDomain, DeleteIdentity,
    # SetIdentityFeedbackForwardingEnabled, VerifyEmailIdentity, ...) are
    # accepted with an empty result for local development.
    return 200, "text/xml", xml_response(action, SES_NS)


class Handler(BaseHTTPRequestHandler):
    server_version = "PlunkSESMock/1.0"

    def log_message(self, format: str, *args: object) -> None:
        # Suppress default per-request access logs; action results are logged.
        return

    def send_body(self, status: int, content_type: str, body: str) -> None:
        encoded = body.encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", f"{content_type}; charset=utf-8")
        self.send_header("Content-Length", str(len(encoded)))
        self.end_headers()
        self.wfile.write(encoded)

    def do_GET(self) -> None:  # noqa: N802 - BaseHTTPRequestHandler API
        if urllib.parse.urlparse(self.path).path == "/health":
            self.send_body(200, "application/json", '{"status":"ok"}')
            return
        params = parse_params(self)
        action = params.get("Action", "")
        status, content_type, body = handle_action(action, params)
        self.send_body(status, content_type, body)

    def do_POST(self) -> None:  # noqa: N802 - BaseHTTPRequestHandler API
        params = parse_params(self)
        action = params.get("Action", "")
        if not action:
            status, body = error_response("UnknownOperation", SES_NS, "MissingAction", "Action is required")
            self.send_body(status, "text/xml", body)
            return
        status, content_type, body = handle_action(action, params)
        print(f"[plunk-ses-mock] {action} -> HTTP {status}", flush=True)
        self.send_body(status, content_type, body)


def main() -> int:
    ensure_certs()
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain(certfile=str(SERVER_CERT), keyfile=str(SERVER_KEY))
    httpd = ThreadingHTTPServer(("0.0.0.0", MOCK_PORT), Handler)
    httpd.socket = context.wrap_socket(httpd.socket, server_side=True)
    print(
        f"[plunk-ses-mock] HTTPS listening on :{MOCK_PORT}; forwarding to {SMTP_HOST}:{SMTP_PORT}",
        flush=True,
    )
    try:
        httpd.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        httpd.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
