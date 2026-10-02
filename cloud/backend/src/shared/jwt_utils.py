import os
import time
import boto3
import jwt
from cryptography.hazmat.primitives.serialization import load_pem_private_key
from cryptography.hazmat.primitives.serialization import Encoding, PublicFormat

_cache: dict = {}


def _private_key_pem() -> str:
    if "pem" not in _cache:
        client = boto3.client("secretsmanager")
        resp = client.get_secret_value(SecretId=os.environ["JWT_SECRET_ARN"])
        _cache["pem"] = resp["SecretString"]
    return _cache["pem"]


def _public_key_pem() -> str:
    if "pub" not in _cache:
        private_key = load_pem_private_key(_private_key_pem().encode(), password=None)
        pub_bytes = private_key.public_key().public_bytes(Encoding.PEM, PublicFormat.SubjectPublicKeyInfo)
        _cache["pub"] = pub_bytes.decode()
    return _cache["pub"]


# Every token carries a "scope" claim naming what it may be used for. All three
# scopes are signed with the same RS256 key, so the claim is the only thing that
# keeps them from being interchangeable — verify_token requires the caller to
# state which one it expects.
SCOPE_CONSOLE = "console"   # cloud console session — fleet management
SCOPE_RUNTIME = "runtime"   # one supervisor, carries instance_id + role
SCOPE_LICENSE = "license"   # the license file on a supervisor's disk

_SCOPES = (SCOPE_CONSOLE, SCOPE_RUNTIME, SCOPE_LICENSE)

SESSION_TTL = 86400  # 24 hours


class WrongScope(Exception):
    """Raised when a token is valid but was not issued for the requested use."""


def sign_token(payload: dict, scope: str, exp_seconds: int | None = SESSION_TTL) -> str:
    """Sign a scoped token. exp_seconds=None issues a token with no expiry —
    used only for licenses, which are perpetual."""
    if scope not in _SCOPES:
        raise ValueError(f"unknown token scope: {scope}")
    now = int(time.time())
    claims = {**payload, "scope": scope, "iat": now}
    if exp_seconds is not None:
        claims["exp"] = now + exp_seconds
    return jwt.encode(claims, _private_key_pem(), algorithm="RS256")


def verify_token(token: str, expect_scope: str) -> dict:
    """Verify signature and expiry, then require the scope the caller asked for.

    expect_scope is deliberately required: a default would let a call site
    silently accept a license or runtime token where a console session is meant.
    """
    if expect_scope not in _SCOPES:
        raise ValueError(f"unknown token scope: {expect_scope}")
    claims = jwt.decode(token, _public_key_pem(), algorithms=["RS256"])
    if claims.get("scope") != expect_scope:
        raise WrongScope(f"expected a {expect_scope} token")
    return claims


def public_key_pem() -> str:
    """Expose the public key so it can be distributed to runtime binaries."""
    return _public_key_pem()
