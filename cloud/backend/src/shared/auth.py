from functools import wraps
from aws_lambda_powertools.event_handler.api_gateway import Router
from shared import db, jwt_utils

# Module-level router reference — set by main.py after app is created.
# Each handler module that needs current_event uses its own router instance,
# so we resolve the bearer token from the router that owns the current request.
_current_router: Router | None = None


def set_router(router: Router) -> None:
    global _current_router
    _current_router = router


def _extract_bearer(router: Router) -> str | None:
    header = router.current_event.get_header_value("authorization") or ""
    if header.lower().startswith("bearer "):
        return header[7:]
    return None


def require_auth(router: Router):
    """Decorator factory for console-session endpoints.

    Only console-scoped tokens are accepted. Runtime tokens (scoped to a single
    supervisor) and license tokens (permanent, sitting on a supervisor's disk)
    are signed with the same key, so without the scope check either would grant
    full console access to whoever holds it.

    Pass the handler module's own router instance.
    """
    def decorator(f):
        @wraps(f)
        def wrapper(*args, **kwargs):
            token = _extract_bearer(router)
            if not token:
                return {"error": "Unauthorized"}, 401
            try:
                claims = jwt_utils.verify_token(token, jwt_utils.SCOPE_CONSOLE)
            except Exception:
                return {"error": "Invalid or expired token"}, 401

            # JWTs are stateless, so changing a password cannot retract one that
            # is already out there. The token carries the version it was issued
            # under; a password change bumps the stored version and every older
            # token stops matching. Costs one read per authenticated request.
            user = db.get_user_by_id(claims.get("sub"))
            if not user:
                return {"error": "Invalid or expired token"}, 401
            if int(claims.get("tv", -1)) != int(user.get("token_version", 0)):
                return {"error": "Session ended — please log in again"}, 401

            kwargs["claims"] = claims
            return f(*args, **kwargs)
        return wrapper
    return decorator
