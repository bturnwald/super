import logging
import time
import uuid

from aws_lambda_powertools.event_handler.api_gateway import Router
from shared import db, jwt_utils
from shared.auth import require_auth

log = logging.getLogger(__name__)

router = Router()
_require_auth = require_auth(router)

VALID_ROLES = ("owner", "technician", "viewer")


# ── Provision ─────────────────────────────────────────────────────────────────
# Called by the runtime activation wizard — no user JWT required.
# The OTP is the credential.

@router.post("/instances/provision")
def provision():
    body = router.current_event.json_body or {}
    otp_code = (body.get("otp_code") or "").strip().upper()
    instance_id = (body.get("instance_id") or "").strip()
    nickname = (body.get("nickname") or "").strip() or None
    address = (body.get("address") or "").strip() or None

    if not otp_code or not instance_id:
        return {"error": "otp_code and instance_id are required"}, 400

    otp = db.get_otp(otp_code)
    if not otp:
        return {"error": "Invalid provisioning code"}, 400
    if otp.get("used"):
        return {"error": "Provisioning code has already been used"}, 400
    if int(otp.get("expires_ttl", 0)) < int(time.time()):
        return {"error": "Provisioning code has expired"}, 400

    if db.get_instance(instance_id):
        return {"error": "Instance already provisioned"}, 409

    integrator_id = otp["integrator_id"]
    db.put_instance(instance_id, integrator_id, nickname, address)
    db.put_instance_access(instance_id, integrator_id, role="owner",
                           invited_by=integrator_id, accepted=True)
    db.mark_otp_used(otp_code)

    license_token = _issue_license(instance_id, integrator_id)

    return {"license_token": license_token, "instance_id": instance_id}, 201


def _issue_license(instance_id: str, integrator_id: str) -> str:
    """Mint a license token. Licenses are perpetual — no expiry — so a
    supervisor keeps running whether or not it can reach the cloud. The scope
    claim is what confines it: a license grants nothing on the console API.
    """
    return jwt_utils.sign_token({
        "sub": instance_id,
        "instance_id": instance_id,
        "integrator_id": integrator_id,
    }, jwt_utils.SCOPE_LICENSE, exp_seconds=None)


# ── Heartbeat ─────────────────────────────────────────────────────────────────
# Accepts the license JWT (same RS256 key) as Bearer token.

@router.post("/instances/<instance_id>/heartbeat")
def heartbeat(instance_id: str):
    token = None
    auth_header = router.current_event.get_header_value("authorization") or ""
    if auth_header.lower().startswith("bearer "):
        token = auth_header[7:]

    if not token:
        return {"error": "Unauthorized"}, 401

    try:
        claims = jwt_utils.verify_token(token, jwt_utils.SCOPE_LICENSE)
    except Exception:
        return {"error": "Invalid token"}, 401

    if claims.get("instance_id") != instance_id:
        return {"error": "Token / instance mismatch"}, 403

    instance = db.get_instance(instance_id)
    if not instance:
        return {"error": "Unknown instance"}, 404
    if instance.get("status", "active") != "active":
        # Suspended instances stop reporting in. The supervisor keeps running —
        # its license is perpetual — this only stops us recording the check-in.
        return {"error": "Instance is not active"}, 403

    body = router.current_event.json_body or {}
    platform_version = body.get("platform_version") or None

    db.update_heartbeat(instance_id, platform_version)

    # The supervisor volunteers the accounts held on it and the sign-ins made
    # with them. This is what keeps local accounts from rotting the way they do
    # on every other BAS platform — an integrator can see them fleet-wide
    # instead of finding out during an incident. A failure to store either must
    # not fail the beat, or a supervisor would be marked offline over it.
    accounts = body.get("local_accounts")
    if isinstance(accounts, list):
        try:
            db.replace_local_accounts(instance_id, accounts)
        except Exception:
            log.exception("failed to store local account roster for %s", instance_id)

    events = body.get("auth_events")
    if isinstance(events, list) and events:
        try:
            db.put_auth_events(instance_id, events)
        except Exception:
            log.exception("failed to store auth events for %s", instance_id)
            # The supervisor only marks events reported on a 200, so failing
            # here keeps the backlog on the supervisor for the next beat.
            return {"error": "Could not record audit events"}, 503

    return {"ok": True}, 200


# ── Access list ───────────────────────────────────────────────────────────────
# Polled by the supervisor with its license JWT. A supervisor validates session
# tokens offline against the embedded public key, so without this it cannot tell
# that a user's access was revoked or their password changed until the token
# expires. This is how revocation reaches the runtime.

@router.get("/instances/<instance_id>/access")
def instance_access(instance_id: str):
    token = None
    auth_header = router.current_event.get_header_value("authorization") or ""
    if auth_header.lower().startswith("bearer "):
        token = auth_header[7:]

    if not token:
        return {"error": "Unauthorized"}, 401

    try:
        claims = jwt_utils.verify_token(token, jwt_utils.SCOPE_LICENSE)
    except Exception:
        return {"error": "Invalid token"}, 401

    if claims.get("instance_id") != instance_id:
        return {"error": "Token / instance mismatch"}, 403

    instance = db.get_instance(instance_id)
    if not instance:
        return {"error": "Unknown instance"}, 404

    members = []
    for access in db.list_instance_members(instance_id):
        if not access.get("accepted"):
            continue
        user = db.get_user_by_id(access["user_id"])
        if not user:
            continue
        members.append({
            "user_id": access["user_id"],
            "role": access["role"],
            "token_version": int(user.get("token_version", 0)),
        })

    return {
        "members": members,
        "local_accounts_enabled": db.local_accounts_enabled(instance),
    }, 200


# ── Local accounts (console view) ─────────────────────────────────────────────
# Read-only. The accounts live on the supervisor and are administered there;
# this is the fleet-wide view of what exists and when it was last used.

@router.get("/instances/<instance_id>/local-accounts")
@_require_auth
def instance_local_accounts(instance_id: str, claims: dict):
    access = _get_caller_access(instance_id, claims.get("sub"))
    if not access:
        return {"error": "Not found"}, 404

    instance = db.get_instance(instance_id)
    if not instance:
        return {"error": "Not found"}, 404

    record = db.get_local_accounts(instance_id) or {}
    return {
        "accounts": record.get("accounts", []),
        "reported_at": record.get("reported_at"),
        "local_accounts_enabled": db.local_accounts_enabled(instance),
    }, 200


@router.put("/instances/<instance_id>/local-accounts-policy")
@_require_auth
def set_local_accounts_policy(instance_id: str, claims: dict):
    access = _get_caller_access(instance_id, claims.get("sub"))
    if not access:
        return {"error": "Not found"}, 404
    if access.get("role") != "owner":
        return {"error": "Only an owner can change this setting"}, 403

    body = router.current_event.json_body or {}
    enabled = body.get("enabled")
    if not isinstance(enabled, bool):
        return {"error": "enabled must be true or false"}, 400

    db.set_local_accounts_enabled(instance_id, enabled)

    # Deliberately not a promise that local sign-in is now impossible: the
    # supervisor picks this up on its next access sync, and the break-glass
    # account created at activation is exempt by design.
    return {
        "local_accounts_enabled": enabled,
        "note": (
            "Takes effect on the supervisor within 5 minutes. The break-glass "
            "account created at activation is not affected."
        ),
    }, 200


@router.get("/instances/<instance_id>/auth-events")
@_require_auth
def instance_auth_events(instance_id: str, claims: dict):
    access = _get_caller_access(instance_id, claims.get("sub"))
    if not access:
        return {"error": "Not found"}, 404

    params = router.current_event.query_string_parameters or {}
    try:
        limit = min(int(params.get("limit", 100)), 500)
    except (TypeError, ValueError):
        limit = 100

    return {"events": db.list_auth_events(instance_id, limit)}, 200


# ── List instances ────────────────────────────────────────────────────────────

@router.get("/integrators/me/instances")
@_require_auth
def list_instances(claims: dict):
    user_id = claims.get("sub")
    access_items = db.list_user_instances(user_id)
    result = []
    for access in access_items:
        if not access.get("accepted"):
            continue
        instance = db.get_instance(access["instance_id"])
        if instance:
            result.append(_serialize(instance, role=access["role"]))
    return {"instances": result}, 200


# ── Get instance ──────────────────────────────────────────────────────────────

@router.get("/instances/<instance_id>")
@_require_auth
def get_instance(instance_id: str, claims: dict):
    user_id = claims.get("sub")
    access = db.get_instance_access(instance_id, user_id)
    if not access or not access.get("accepted"):
        return {"error": "Not found"}, 404
    instance = db.get_instance(instance_id)
    if not instance:
        return {"error": "Not found"}, 404
    return _serialize(instance, role=access["role"]), 200


# ── Members ───────────────────────────────────────────────────────────────────

@router.get("/instances/<instance_id>/members")
@_require_auth
def list_members(instance_id: str, claims: dict):
    user_id = claims.get("sub")
    if not _get_caller_access(instance_id, user_id):
        return {"error": "Forbidden"}, 403
    members = db.list_instance_members(instance_id)
    return {"members": [_serialize_member(m) for m in members]}, 200


@router.post("/instances/<instance_id>/members")
@_require_auth
def invite_member(instance_id: str, claims: dict):
    user_id = claims.get("sub")
    access = _get_caller_access(instance_id, user_id)
    if not access or access["role"] != "owner":
        return {"error": "Forbidden"}, 403

    body = router.current_event.json_body or {}
    email = (body.get("email") or "").strip().lower()
    role = body.get("role") or "viewer"

    if not email:
        return {"error": "email is required"}, 400
    if role not in VALID_ROLES:
        return {"error": f"role must be one of {VALID_ROLES}"}, 400
    if role == "owner":
        return {"error": "Use the transfer endpoint to change ownership"}, 400

    target = db.get_user_by_email(email)
    if not target:
        return {"error": "No Stratum account found for that email"}, 404
    if not target.get("verified"):
        return {"error": "That user has not verified their email yet"}, 400

    target_id = target["user_id"]
    if target_id == user_id:
        return {"error": "Cannot invite yourself"}, 400

    existing = db.get_instance_access(instance_id, target_id)
    if existing:
        return {"error": "That user already has access to this instance"}, 409

    db.put_instance_access(instance_id, target_id, role=role,
                           invited_by=user_id, accepted=True)
    return {"message": "Member added"}, 201


@router.patch("/instances/<instance_id>/members/<member_id>")
@_require_auth
def update_member(instance_id: str, member_id: str, claims: dict):
    user_id = claims.get("sub")
    access = _get_caller_access(instance_id, user_id)
    if not access or access["role"] != "owner":
        return {"error": "Forbidden"}, 403
    if member_id == user_id:
        return {"error": "Cannot change your own role — use the transfer endpoint"}, 400

    body = router.current_event.json_body or {}
    role = body.get("role") or ""
    if role not in VALID_ROLES:
        return {"error": f"role must be one of {VALID_ROLES}"}, 400
    if role == "owner":
        return {"error": "Use the transfer endpoint to change ownership"}, 400

    target = db.get_instance_access(instance_id, member_id)
    if not target:
        return {"error": "Member not found"}, 404

    db.update_instance_access_role(instance_id, member_id, role)
    return {"message": "Role updated"}, 200


@router.delete("/instances/<instance_id>/members/<member_id>")
@_require_auth
def remove_member(instance_id: str, member_id: str, claims: dict):
    user_id = claims.get("sub")
    caller_access = _get_caller_access(instance_id, user_id)
    if not caller_access:
        return {"error": "Forbidden"}, 403

    is_self = member_id == user_id
    is_owner = caller_access["role"] == "owner"

    if not is_self and not is_owner:
        return {"error": "Forbidden"}, 403

    target = db.get_instance_access(instance_id, member_id)
    if not target:
        return {"error": "Member not found"}, 404

    if target["role"] == "owner":
        return {"error": "Cannot remove the owner — transfer ownership first"}, 400

    db.delete_instance_access(instance_id, member_id)
    return {"message": "Member removed"}, 200


@router.post("/instances/<instance_id>/transfer")
@_require_auth
def transfer_ownership(instance_id: str, claims: dict):
    user_id = claims.get("sub")
    access = _get_caller_access(instance_id, user_id)
    if not access or access["role"] != "owner":
        return {"error": "Forbidden"}, 403

    body = router.current_event.json_body or {}
    to_user_id = (body.get("to_user_id") or "").strip()
    if not to_user_id:
        return {"error": "to_user_id is required"}, 400
    if to_user_id == user_id:
        return {"error": "Already the owner"}, 400

    target = db.get_instance_access(instance_id, to_user_id)
    if not target:
        return {"error": "Target user does not have access to this instance"}, 404

    try:
        db.transfer_ownership(instance_id, user_id, to_user_id)
    except Exception:
        return {"error": "Transfer failed — please try again"}, 500

    return {"message": "Ownership transferred"}, 200


# ── Helpers ───────────────────────────────────────────────────────────────────

def _get_caller_access(instance_id: str, user_id: str) -> dict | None:
    access = db.get_instance_access(instance_id, user_id)
    if not access or not access.get("accepted"):
        return None
    return access


def _serialize(item: dict, role: str | None = None) -> dict:
    out = {
        "id": item["instance_id"],
        "integrator_id": item["integrator_id"],
        "nickname": item.get("nickname"),
        "address": item.get("address"),
        "platform_version": item.get("platform_version"),
        "status": item.get("status", "active"),
        "provisioned_at": item.get("provisioned_at"),
        "last_heartbeat": item.get("last_heartbeat"),
        "local_accounts_enabled": db.local_accounts_enabled(item),
        # None until the supervisor has reported at least once.
        "local_accounts": db.local_accounts_summary(item),
    }
    if role is not None:
        out["role"] = role
    return out


def _serialize_member(item: dict) -> dict:
    return {
        "user_id": item["user_id"],
        "role": item["role"],
        "invited_by": item.get("invited_by"),
        "invited_at": item.get("invited_at"),
        "accepted": item.get("accepted", True),
    }
