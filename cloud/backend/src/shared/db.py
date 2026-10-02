import os
import time
from datetime import datetime, timezone
import boto3
from boto3.dynamodb.conditions import Key

TABLE_NAME = os.environ["TABLE_NAME"]

_table = None


def _get_table():
    global _table
    if _table is None:
        _table = boto3.resource("dynamodb").Table(TABLE_NAME)
    return _table


# ── Users ────────────────────────────────────────────────────────────────────

def put_user(user_id: str, email: str, name: str, password_hash: str, account_type: str = "user") -> None:
    now = int(time.time())
    _get_table().put_item(Item={
        "pk": f"USER:{user_id}",
        "sk": "USER",
        "user_id": user_id,
        "email": email,
        "name": name,
        "password_hash": password_hash,
        "account_type": account_type,
        "verified": False,
        # Bumped whenever every existing session for this user must stop
        # working. Tokens embed the value they were issued under, so a stale
        # token no longer matches and is refused.
        "token_version": 0,
        "created_at": now,
        "updated_at": now,
        # GSI1: email → user
        "gsi1pk": f"EMAIL:{email.lower()}",
        "gsi1sk": f"USER:{user_id}",
    })


def get_user_by_id(user_id: str) -> dict | None:
    resp = _get_table().get_item(Key={"pk": f"USER:{user_id}", "sk": "USER"})
    return resp.get("Item")


def get_user_by_email(email: str) -> dict | None:
    resp = _get_table().query(
        IndexName="gsi1",
        KeyConditionExpression=Key("gsi1pk").eq(f"EMAIL:{email.lower()}"),
        Limit=1,
    )
    items = resp.get("Items", [])
    return items[0] if items else None


def set_user_verified(user_id: str) -> None:
    _get_table().update_item(
        Key={"pk": f"USER:{user_id}", "sk": "USER"},
        UpdateExpression="SET verified = :t, updated_at = :now",
        ExpressionAttributeValues={":t": True, ":now": int(time.time())},
    )


def update_user_password(user_id: str, password_hash: str) -> None:
    _get_table().update_item(
        Key={"pk": f"USER:{user_id}", "sk": "USER"},
        UpdateExpression="SET password_hash = :h, updated_at = :now",
        ExpressionAttributeValues={":h": password_hash, ":now": int(time.time())},
    )


def bump_token_version(user_id: str) -> int:
    """Invalidate every token already issued to this user, and return the new
    version. ADD treats a missing attribute as 0, so accounts created before
    token_version existed are handled without a backfill."""
    resp = _get_table().update_item(
        Key={"pk": f"USER:{user_id}", "sk": "USER"},
        UpdateExpression="SET updated_at = :now ADD token_version :one",
        ExpressionAttributeValues={":one": 1, ":now": int(time.time())},
        ReturnValues="UPDATED_NEW",
    )
    return int(resp["Attributes"]["token_version"])


def update_user_name(user_id: str, name: str) -> None:
    _get_table().update_item(
        Key={"pk": f"USER:{user_id}", "sk": "USER"},
        UpdateExpression="SET #n = :name, updated_at = :now",
        ExpressionAttributeNames={"#n": "name"},
        ExpressionAttributeValues={":name": name, ":now": int(time.time())},
    )


# ── Subscriptions ─────────────────────────────────────────────────────────────

def put_subscription(user_id: str, plan: str = "trial", status: str = "trial", instance_limit: int = 3) -> None:
    now = int(time.time())
    _get_table().put_item(Item={
        "pk": f"USER:{user_id}",
        "sk": "SUBSCRIPTION",
        "plan": plan,
        "status": status,
        "instance_limit": instance_limit,
        "renewal_date": None,
        "created_at": now,
        "updated_at": now,
    })


def get_subscription(user_id: str) -> dict | None:
    resp = _get_table().get_item(Key={"pk": f"USER:{user_id}", "sk": "SUBSCRIPTION"})
    return resp.get("Item")


# ── Instances ─────────────────────────────────────────────────────────────────

def put_instance(instance_id: str, integrator_id: str, nickname: str | None, address: str | None) -> None:
    now = int(time.time())
    _get_table().put_item(Item={
        "pk": f"INSTANCE:{instance_id}",
        "sk": "INSTANCE",
        "instance_id": instance_id,
        "integrator_id": integrator_id,
        "nickname": nickname,
        "address": address,
        "platform_version": None,
        "status": "active",
        "provisioned_at": now,
        "last_heartbeat": None,
        # Whether accounts stored on the supervisor itself may be used to sign
        # in there. On by default: a supervisor that cannot authenticate anyone
        # without us has no way in during a WAN outage, which is exactly when
        # someone needs one. Owners who run a site where every operator has a
        # Stratum account can turn it off.
        "local_accounts_enabled": True,
        # GSI2: integrator → instances
        "gsi2pk": f"USER:{integrator_id}",
        "gsi2sk": f"INSTANCE:{instance_id}",
    })


def get_instance(instance_id: str) -> dict | None:
    resp = _get_table().get_item(Key={"pk": f"INSTANCE:{instance_id}", "sk": "INSTANCE"})
    return resp.get("Item")


def list_instances(integrator_id: str) -> list[dict]:
    resp = _get_table().query(
        IndexName="gsi2",
        KeyConditionExpression=Key("gsi2pk").eq(f"USER:{integrator_id}"),
    )
    return resp.get("Items", [])


def update_heartbeat(instance_id: str, platform_version: str | None) -> None:
    now = datetime.now(timezone.utc).isoformat()
    expr_values: dict = {":now": now}
    if platform_version:
        update_expr = "SET last_heartbeat = :now, platform_version = :v"
        expr_values[":v"] = platform_version
    else:
        update_expr = "SET last_heartbeat = :now"

    _get_table().update_item(
        Key={"pk": f"INSTANCE:{instance_id}", "sk": "INSTANCE"},
        UpdateExpression=update_expr,
        ExpressionAttributeValues=expr_values,
    )


def set_local_accounts_enabled(instance_id: str, enabled: bool) -> None:
    """Set the instance's local-accounts policy.

    The supervisor picks this up on its next access sync (within 5 minutes) and
    enforces it on every request, so switching it off ends local sessions
    already in flight. The break-glass account created at activation is exempt —
    a policy fetched over the network must never be the thing that locks an
    operator out of a building.
    """
    _get_table().update_item(
        Key={"pk": f"INSTANCE:{instance_id}", "sk": "INSTANCE"},
        UpdateExpression="SET local_accounts_enabled = :e",
        ExpressionAttributeValues={":e": bool(enabled)},
    )


def local_accounts_enabled(instance: dict) -> bool:
    """Read the policy off an instance record, defaulting to enabled.

    Instances provisioned before this field existed have no value for it, and
    reading that absence as "disabled" would lock local operators out of every
    one of them on the next sync.
    """
    value = instance.get("local_accounts_enabled")
    return True if value is None else bool(value)


# ── Local accounts (reported by the supervisor) ───────────────────────────────
# The roster a supervisor volunteers on each heartbeat. It is a read-only
# mirror: the accounts live on the supervisor, and the console holds this copy
# so an integrator can see every local account across their fleet from one
# screen instead of discovering them during an incident.

def replace_local_accounts(instance_id: str, accounts: list[dict]) -> None:
    reported_at = datetime.now(timezone.utc).isoformat()
    _get_table().put_item(Item={
        "pk": f"INSTANCE:{instance_id}",
        "sk": "LOCAL_ACCOUNTS",
        "instance_id": instance_id,
        "accounts": accounts,
        "reported_at": reported_at,
    })

    # Denormalise a summary onto the instance record so the fleet list can show
    # which instances have local accounts without reading the full roster for
    # every row. Written on the heartbeat path, which runs once a minute per
    # instance, so the extra write is cheap; the read it saves happens on every
    # console page load.
    _get_table().update_item(
        Key={"pk": f"INSTANCE:{instance_id}", "sk": "INSTANCE"},
        UpdateExpression=(
            "SET local_account_count = :c, local_account_enabled_count = :e, "
            "local_account_break_glass = :b, local_accounts_reported_at = :r"
        ),
        ExpressionAttributeValues={
            ":c": len(accounts),
            ":e": sum(1 for a in accounts if not a.get("disabled")),
            ":b": any(a.get("break_glass") for a in accounts),
            ":r": reported_at,
        },
    )


def get_local_accounts(instance_id: str) -> dict | None:
    resp = _get_table().get_item(Key={"pk": f"INSTANCE:{instance_id}", "sk": "LOCAL_ACCOUNTS"})
    return resp.get("Item")


def local_accounts_summary(instance: dict) -> dict | None:
    """Summarise an instance's reported local accounts for the fleet list.

    Returns None for an instance that has never reported — which is different
    from one that reported zero accounts, and the console says so: "no local
    accounts" is a finding, "not reported yet" is not.
    """
    reported_at = instance.get("local_accounts_reported_at")
    if not reported_at:
        return None
    return {
        "count": int(instance.get("local_account_count", 0)),
        "enabled_count": int(instance.get("local_account_enabled_count", 0)),
        "has_break_glass": bool(instance.get("local_account_break_glass", False)),
        "reported_at": reported_at,
    }


# ── Sign-in audit events (reported by the supervisor) ─────────────────────────

# Audit rows expire after a year. They are a security record, not telemetry, so
# they outlive ordinary logs — but they are also unbounded per instance, so they
# cannot live forever.
AUTH_EVENT_TTL_SECONDS = 365 * 24 * 3600


def put_auth_events(instance_id: str, events: list[dict]) -> None:
    """Store a batch of sign-in events reported by a supervisor.

    The sort key embeds the supervisor's own row id, so re-delivering a batch
    after a failed heartbeat overwrites rather than duplicates.
    """
    if not events:
        return
    expires = int(time.time()) + AUTH_EVENT_TTL_SECONDS
    with _get_table().batch_writer() as batch:
        for e in events:
            event_id = int(e.get("id", 0))
            ts = int(e.get("ts", 0))
            batch.put_item(Item={
                "pk": f"INSTANCE:{instance_id}",
                # Zero-padded so lexical order matches chronological order.
                "sk": f"AUTHEVENT:{ts:012d}:{event_id:012d}",
                "instance_id": instance_id,
                "event_id": event_id,
                "ts": ts,
                "kind": e.get("kind", ""),
                "source": e.get("source", "local"),
                "user_id": e.get("user_id", ""),
                "email": e.get("email", ""),
                "remote_addr": e.get("remote_addr", ""),
                "detail": e.get("detail", ""),
                "expires_ttl": expires,
            })


def list_auth_events(instance_id: str, limit: int = 100) -> list[dict]:
    """Return an instance's sign-in events, newest first."""
    resp = _get_table().query(
        KeyConditionExpression=Key("pk").eq(f"INSTANCE:{instance_id}")
        & Key("sk").begins_with("AUTHEVENT:"),
        ScanIndexForward=False,
        Limit=limit,
    )
    return resp.get("Items", [])


# ── OTPs ─────────────────────────────────────────────────────────────────────

def put_otp(code: str, integrator_id: str, expires_ttl: int) -> None:
    _get_table().put_item(Item={
        "pk": f"OTP:{code}",
        "sk": "OTP",
        "code": code,
        "integrator_id": integrator_id,
        "used": False,
        "created_at": int(time.time()),
        "expires_ttl": expires_ttl,
    })


def get_otp(code: str) -> dict | None:
    resp = _get_table().get_item(Key={"pk": f"OTP:{code}", "sk": "OTP"})
    return resp.get("Item")


def mark_otp_used(code: str) -> None:
    _get_table().update_item(
        Key={"pk": f"OTP:{code}", "sk": "OTP"},
        UpdateExpression="SET used = :t",
        ExpressionAttributeValues={":t": True},
    )


# ── Tokens (email verify / password reset) ───────────────────────────────────

def put_token(token: str, user_id: str, token_type: str, expires_ttl: int) -> None:
    _get_table().put_item(Item={
        "pk": f"TOKEN:{token}",
        "sk": "TOKEN",
        "token": token,
        "user_id": user_id,
        "type": token_type,
        "created_at": int(time.time()),
        "expires_ttl": expires_ttl,
    })


def get_token(token: str) -> dict | None:
    resp = _get_table().get_item(Key={"pk": f"TOKEN:{token}", "sk": "TOKEN"})
    return resp.get("Item")


def delete_token(token: str) -> None:
    _get_table().delete_item(Key={"pk": f"TOKEN:{token}", "sk": "TOKEN"})


# ── InstanceAccess ────────────────────────────────────────────────────────────
# Each record grants one user a role on one instance.
# pk: INSTANCE:{instance_id}, sk: USER:{user_id}

def put_instance_access(instance_id: str, user_id: str, role: str, invited_by: str, accepted: bool = True) -> None:
    now = int(time.time())
    _get_table().put_item(Item={
        "pk": f"INSTANCE:{instance_id}",
        "sk": f"USER:{user_id}",
        "instance_id": instance_id,
        "user_id": user_id,
        "role": role,
        "invited_by": invited_by,
        "invited_at": now,
        "accepted": accepted,
        # GSI2 reused: user → all instances they can access (sk prefix "USER:" distinguishes from INSTANCE root records)
        "gsi2pk": f"USER:{user_id}",
        "gsi2sk": f"INSTANCE:{instance_id}",
    })


def get_instance_access(instance_id: str, user_id: str) -> dict | None:
    resp = _get_table().get_item(Key={"pk": f"INSTANCE:{instance_id}", "sk": f"USER:{user_id}"})
    return resp.get("Item")


def list_instance_members(instance_id: str) -> list[dict]:
    resp = _get_table().query(
        KeyConditionExpression=Key("pk").eq(f"INSTANCE:{instance_id}") & Key("sk").begins_with("USER:"),
    )
    return resp.get("Items", [])


def list_user_instances(user_id: str) -> list[dict]:
    resp = _get_table().query(
        IndexName="gsi2",
        KeyConditionExpression=Key("gsi2pk").eq(f"USER:{user_id}"),
    )
    # Filter to InstanceAccess records only (sk = "USER:{id}"); INSTANCE root records have sk = "INSTANCE"
    return [i for i in resp.get("Items", []) if i.get("sk", "").startswith("USER:")]


def update_instance_access_role(instance_id: str, user_id: str, role: str) -> None:
    _get_table().update_item(
        Key={"pk": f"INSTANCE:{instance_id}", "sk": f"USER:{user_id}"},
        UpdateExpression="SET #r = :role",
        ExpressionAttributeNames={"#r": "role"},
        ExpressionAttributeValues={":role": role},
    )


def delete_instance_access(instance_id: str, user_id: str) -> None:
    _get_table().delete_item(Key={"pk": f"INSTANCE:{instance_id}", "sk": f"USER:{user_id}"})


def transfer_ownership(instance_id: str, from_user_id: str, to_user_id: str) -> None:
    # Atomic swap: demote current owner to technician, promote new owner.
    # Fails if from_user_id is not currently owner or to_user_id has no access record.
    client = boto3.client("dynamodb")
    client.transact_write_items(TransactItems=[
        {
            "Update": {
                "TableName": TABLE_NAME,
                "Key": {
                    "pk": {"S": f"INSTANCE:{instance_id}"},
                    "sk": {"S": f"USER:{from_user_id}"},
                },
                "UpdateExpression": "SET #r = :new_role",
                "ConditionExpression": "#r = :old_role",
                "ExpressionAttributeNames": {"#r": "role"},
                "ExpressionAttributeValues": {
                    ":new_role": {"S": "technician"},
                    ":old_role": {"S": "owner"},
                },
            },
        },
        {
            "Update": {
                "TableName": TABLE_NAME,
                "Key": {
                    "pk": {"S": f"INSTANCE:{instance_id}"},
                    "sk": {"S": f"USER:{to_user_id}"},
                },
                "UpdateExpression": "SET #r = :new_role",
                "ConditionExpression": "attribute_exists(pk)",
                "ExpressionAttributeNames": {"#r": "role"},
                "ExpressionAttributeValues": {":new_role": {"S": "owner"}},
            },
        },
    ])


def count_owned_instances(user_id: str) -> int:
    items = list_user_instances(user_id)
    return sum(1 for item in items if item.get("role") == "owner")
