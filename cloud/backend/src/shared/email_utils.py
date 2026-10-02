import os
import boto3
import resend

_api_key_cache: str | None = None


def _api_key() -> str:
    global _api_key_cache
    if _api_key_cache is None:
        client = boto3.client("secretsmanager")
        resp = client.get_secret_value(SecretId=os.environ["RESEND_SECRET_ARN"])
        _api_key_cache = resp["SecretString"]
    return _api_key_cache


def send_verification_email(to: str, token: str) -> None:
    base = os.environ.get("APP_BASE_URL", "https://stratum.ecologik.io")
    url = f"{base}/verify-email?token={token}"
    _send(
        to=to,
        subject="Verify your Stratum account",
        html=f"""
        <p>Click the button below to verify your Stratum account email address.</p>
        <p><a href="{url}" style="background:#5E6AD2;color:#fff;padding:10px 20px;border-radius:5px;text-decoration:none;">Verify Email</a></p>
        <p>Or paste this link: {url}</p>
        <p>This link expires in 1 hour.</p>
        """,
    )


def send_password_reset_email(to: str, token: str) -> None:
    base = os.environ.get("APP_BASE_URL", "https://stratum.ecologik.io")
    url = f"{base}/reset-password?token={token}"
    _send(
        to=to,
        subject="Reset your Stratum password",
        html=f"""
        <p>You requested a password reset for your Stratum account.</p>
        <p><a href="{url}" style="background:#5E6AD2;color:#fff;padding:10px 20px;border-radius:5px;text-decoration:none;">Reset Password</a></p>
        <p>Or paste this link: {url}</p>
        <p>This link expires in 30 minutes. If you didn't request this, ignore this email.</p>
        """,
    )


def _send(to: str, subject: str, html: str) -> None:
    resend.api_key = _api_key()
    resend.Emails.send({
        "from": os.environ["RESEND_FROM"],
        "to": to,
        "subject": subject,
        "html": html,
    })
