import secrets
import string
import time
from datetime import datetime, timezone

from aws_lambda_powertools.event_handler.api_gateway import Router
from shared import db
from shared.auth import require_auth

router = Router()
_require_auth = require_auth(router)

# Unambiguous characters: no 0/O, 1/I/L
_OTP_CHARS = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
_OTP_TTL = 900  # 15 minutes


def _generate_code(length: int = 8) -> str:
    return "".join(secrets.choice(_OTP_CHARS) for _ in range(length))


@router.post("/integrators/me/otp")
@_require_auth
def generate_otp(claims: dict):
    integrator_id = claims.get("integrator_id") or claims.get("sub")
    if not integrator_id:
        return {"error": "Unauthorized"}, 401

    user = db.get_user_by_id(integrator_id)
    if not user or user.get("account_type") != "integrator":
        return {"error": "Only integrator accounts can provision instances"}, 403

    sub = db.get_subscription(integrator_id)
    if not sub or sub.get("status") not in ("trial", "active"):
        return {"error": "An active subscription is required to provision instances"}, 403

    owned = db.count_owned_instances(integrator_id)
    if owned >= int(sub.get("instance_limit", 0)):
        return {"error": "Instance limit reached for your subscription"}, 403

    code = _generate_code()
    expires_ttl = int(time.time()) + _OTP_TTL

    db.put_otp(code, integrator_id, expires_ttl)

    expires_iso = datetime.fromtimestamp(expires_ttl, tz=timezone.utc).isoformat()
    return {"code": code, "expires_at": expires_iso}, 201
