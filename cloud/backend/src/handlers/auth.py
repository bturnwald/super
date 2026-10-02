import logging
import secrets
import time
import uuid

from aws_lambda_powertools.event_handler.api_gateway import Router

log = logging.getLogger(__name__)
from shared import db, jwt_utils, email_utils
from shared.auth import require_auth
from shared.password import hash_password, verify_password

router = Router()
_require_auth = require_auth(router)

# ── Register ──────────────────────────────────────────────────────────────────

@router.post("/auth/register")
def register():
    body = router.current_event.json_body or {}
    email = (body.get("email") or "").strip().lower()
    password = body.get("password") or ""
    name = (body.get("name") or "").strip()

    if not email or not password or not name:
        return {"error": "email, password, and name are required"}, 400
    if len(password) < 8:
        return {"error": "password must be at least 8 characters"}, 400

    if db.get_user_by_email(email):
        return {"error": "An account with that email already exists"}, 409

    account_type = body.get("account_type") or "integrator"
    if account_type not in ("integrator", "owner"):
        account_type = "integrator"

    user_id = str(uuid.uuid4())
    db.put_user(user_id, email, name, hash_password(password), account_type)
    db.put_subscription(user_id)

    verify_token = secrets.token_urlsafe(32)
    db.put_token(verify_token, user_id, "EMAIL_VERIFY", int(time.time()) + 3600)

    try:
        email_utils.send_verification_email(email, verify_token)
    except Exception as e:
        log.error("Failed to send verification email to %s: %s", email, e)

    return {"user_id": user_id, "message": "Check your email to verify your account"}, 201


# ── Verify email ──────────────────────────────────────────────────────────────

@router.post("/auth/verify-email")
def verify_email():
    body = router.current_event.json_body or {}
    token = body.get("token") or ""

    if not token:
        return {"error": "token is required"}, 400

    record = db.get_token(token)
    if not record or record.get("type") != "EMAIL_VERIFY":
        return {"error": "Invalid or expired token"}, 400
    if int(record.get("expires_ttl", 0)) < int(time.time()):
        return {"error": "Token has expired"}, 400

    db.set_user_verified(record["user_id"])
    db.delete_token(token)

    return {"message": "Email verified"}, 200


# ── Login ─────────────────────────────────────────────────────────────────────

@router.post("/auth/login")
def login():
    body = router.current_event.json_body or {}
    email = (body.get("email") or "").strip().lower()
    password = body.get("password") or ""
    scope = body.get("scope") or "console"          # "console" | "runtime"
    instance_id = body.get("instance_id") or None

    if not email or not password:
        return {"error": "email and password are required"}, 400

    user = db.get_user_by_email(email)
    if not user or not verify_password(password, user["password_hash"]):
        return {"error": "Invalid email or password"}, 401

    if not user.get("verified"):
        return {"error": "Email not verified — check your inbox"}, 403

    account_type = user.get("account_type", "integrator")
    token_version = int(user.get("token_version", 0))

    if scope == "runtime":
        if not instance_id:
            return {"error": "instance_id is required for runtime scope"}, 400
        access = db.get_instance_access(instance_id, user["user_id"])
        if not access or not access.get("accepted"):
            return {"error": "You don't have access to this instance"}, 403
        # Scoped to this one instance. The supervisor re-checks both the scope
        # and the instance_id, so this grant is enforced at the point of use.
        token = jwt_utils.sign_token({
            "sub": user["user_id"],
            "email": user["email"],
            "instance_id": instance_id,
            "role": access["role"],
            "tv": token_version,
        }, jwt_utils.SCOPE_RUNTIME)
    else:
        token = jwt_utils.sign_token({
            "sub": user["user_id"],
            "email": user["email"],
            "integrator_id": user["user_id"],
            "account_type": account_type,
            "tv": token_version,
        }, jwt_utils.SCOPE_CONSOLE)

    expires_at = int(time.time()) + jwt_utils.SESSION_TTL
    return {
        "token": token,
        "expires_at": expires_at,
        "integrator_id": user["user_id"],
        "account_type": account_type,
    }, 200


# ── Me ────────────────────────────────────────────────────────────────────────

@router.get("/auth/me")
@_require_auth
def me(claims: dict):
    user_id = claims.get("sub")
    user = db.get_user_by_id(user_id) or {}
    return {
        "user_id": user_id,
        "email": user.get("email", claims.get("email")),
        "name": user.get("name"),
        "account_type": user.get("account_type", claims.get("account_type", "integrator")),
        "integrator_id": claims.get("integrator_id"),
    }, 200


@router.patch("/auth/me")
@_require_auth
def update_me(claims: dict):
    body = router.current_event.json_body or {}
    name = (body.get("name") or "").strip()

    if not name:
        return {"error": "name is required"}, 400

    user_id = claims.get("sub")
    db.update_user_name(user_id, name)
    return {"message": "Profile updated"}, 200


@router.post("/auth/change-password")
@_require_auth
def change_password(claims: dict):
    body = router.current_event.json_body or {}
    current_password = body.get("current_password") or ""
    new_password = body.get("new_password") or ""

    if not current_password or not new_password:
        return {"error": "current_password and new_password are required"}, 400
    if len(new_password) < 8:
        return {"error": "new password must be at least 8 characters"}, 400

    user_id = claims.get("sub")
    user = db.get_user_by_id(user_id)
    if not user or not verify_password(current_password, user["password_hash"]):
        return {"error": "Current password is incorrect"}, 400

    db.update_user_password(user_id, hash_password(new_password))

    # Ends every other session, including any runtime token already handed to a
    # supervisor. The caller keeps working: they get a token stamped with the
    # new version so changing your password doesn't log you out of the tab
    # you're changing it in.
    token_version = db.bump_token_version(user_id)
    token = jwt_utils.sign_token({
        "sub": user_id,
        "email": user["email"],
        "integrator_id": user_id,
        "account_type": user.get("account_type", "integrator"),
        "tv": token_version,
    }, jwt_utils.SCOPE_CONSOLE)

    return {"message": "Password updated", "token": token}, 200


# ── Forgot password ───────────────────────────────────────────────────────────

@router.post("/auth/forgot-password")
def forgot_password():
    body = router.current_event.json_body or {}
    email = (body.get("email") or "").strip().lower()

    if not email:
        return {"error": "email is required"}, 400

    user = db.get_user_by_email(email)
    if user:
        reset_token = secrets.token_urlsafe(32)
        db.put_token(reset_token, user["user_id"], "PASSWORD_RESET", int(time.time()) + 1800)
        try:
            email_utils.send_password_reset_email(email, reset_token)
        except Exception as e:
            log.error("Failed to send password reset email to %s: %s", email, e)

    # Always return 200 — no email enumeration
    return {"message": "If that email is registered, a reset link has been sent"}, 200


# ── Reset password ────────────────────────────────────────────────────────────

@router.post("/auth/reset-password")
def reset_password():
    body = router.current_event.json_body or {}
    token = body.get("token") or ""
    new_password = body.get("new_password") or ""

    if not token or not new_password:
        return {"error": "token and new_password are required"}, 400
    if len(new_password) < 8:
        return {"error": "password must be at least 8 characters"}, 400

    record = db.get_token(token)
    if not record or record.get("type") != "PASSWORD_RESET":
        return {"error": "Invalid or expired token"}, 400
    if int(record.get("expires_ttl", 0)) < int(time.time()):
        return {"error": "Token has expired"}, 400

    db.update_user_password(record["user_id"], hash_password(new_password))
    # A reset is the "someone else may have my account" path, so every existing
    # session ends — there is no session here to preserve.
    db.bump_token_version(record["user_id"])
    db.delete_token(token)

    return {"message": "Password updated"}, 200
