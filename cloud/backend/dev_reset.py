"""
dev_reset.py - Reset test state for local development.

Deletes from DynamoDB:
  - Instance record for the given instance_id
  - All InstanceAccess records for that instance
  - The reported local-account roster and sign-in audit events
  - All OTP records

Also deletes the local license.jwt so the runtime returns to provisioning mode,
and clears the local_users table so the activation wizard can create its
break-glass account again. Without that clear, re-activation silently skips the
account (the runtime refuses a second break-glass owner) and the next dev cycle
starts with a stale password.

Usage:
    python dev_reset.py [instance_id]
    python dev_reset.py --keep-local-users     # leave local accounts alone

    If instance_id is omitted, reads from the default local config path.
"""

import os
import json
import sqlite3
import argparse
import boto3
from boto3.dynamodb.conditions import Key

TABLE_NAME = "stratum"
REGION     = "us-east-2"
CONFIG_DIR = r"C:\ProgramData\ecoLogik\Stratum\config"
LICENSE_PATH = os.path.join(CONFIG_DIR, "license.jwt")
INSTANCE_CONFIG_PATH = os.path.join(CONFIG_DIR, "instance.json")
# The runtime's default data dir — where config.db (and local_users) lives.
DATA_DIR = os.path.join(os.environ.get("APPDATA", ""), "bas-supervisor")


def get_instance_id(args) -> str:
    if args.instance_id:
        return args.instance_id
    with open(INSTANCE_CONFIG_PATH) as f:
        return json.load(f)["instance_id"]


def main():
    parser = argparse.ArgumentParser(description="Reset dev instance state")
    parser.add_argument("instance_id", nargs="?", help="Instance ID (default: read from instance.json)")
    parser.add_argument("--profile", help="AWS profile name")
    parser.add_argument(
        "--keep-local-users", action="store_true",
        help="Do not clear the runtime's local accounts",
    )
    parser.add_argument(
        "--data-dir", default=DATA_DIR,
        help=f"Runtime data dir holding config.db (default: {DATA_DIR})",
    )
    args = parser.parse_args()

    instance_id = get_instance_id(args)
    print(f"Resetting instance: {instance_id}")

    session = boto3.Session(profile_name=args.profile, region_name=REGION)
    table = session.resource("dynamodb").Table(TABLE_NAME)

    # Delete Instance root record
    resp = table.delete_item(
        Key={"pk": f"INSTANCE:{instance_id}", "sk": "INSTANCE"},
        ReturnValues="ALL_OLD",
    )
    if resp.get("Attributes"):
        print("  Deleted instance record")
    else:
        print("  No instance record found")

    # Delete all InstanceAccess records (pk=INSTANCE:{id}, sk=USER:*)
    access_resp = table.query(
        KeyConditionExpression=Key("pk").eq(f"INSTANCE:{instance_id}") & Key("sk").begins_with("USER:"),
    )
    access_items = access_resp.get("Items", [])
    for item in access_items:
        table.delete_item(Key={"pk": item["pk"], "sk": item["sk"]})
    print(f"  Deleted {len(access_items)} InstanceAccess record(s)")

    # Delete the reported local-account roster and audit events for this instance
    for prefix, label in (("LOCAL_ACCOUNTS", "local account roster"), ("AUTHEVENT:", "auth event")):
        if prefix.endswith(":"):
            resp = table.query(
                KeyConditionExpression=Key("pk").eq(f"INSTANCE:{instance_id}")
                & Key("sk").begins_with(prefix),
            )
            items = resp.get("Items", [])
        else:
            got = table.get_item(Key={"pk": f"INSTANCE:{instance_id}", "sk": prefix})
            items = [got["Item"]] if got.get("Item") else []
        for item in items:
            table.delete_item(Key={"pk": item["pk"], "sk": item["sk"]})
        print(f"  Deleted {len(items)} {label} record(s)")

    # Delete all OTP records (scan — table is small in dev)
    otp_resp = table.scan(
        FilterExpression=Key("sk").eq("OTP"),
    )
    otp_items = otp_resp.get("Items", [])
    for item in otp_items:
        table.delete_item(Key={"pk": item["pk"], "sk": item["sk"]})
    print(f"  Deleted {len(otp_items)} OTP record(s)")

    # Delete local license.jwt
    if os.path.exists(LICENSE_PATH):
        os.remove(LICENSE_PATH)
        print(f"  Deleted {LICENSE_PATH}")
    else:
        print(f"  No license.jwt found at {LICENSE_PATH}")

    # Clear local accounts so the wizard's break-glass step runs again.
    if args.keep_local_users:
        print("  Keeping local accounts (--keep-local-users)")
    else:
        clear_local_users(args.data_dir)

    print("Done. Restart the runtime to re-enter provisioning mode.")


def clear_local_users(data_dir: str) -> None:
    db_path = os.path.join(data_dir, "config.db")
    if not os.path.exists(db_path):
        print(f"  No config.db at {db_path} — skipping local accounts")
        return
    try:
        conn = sqlite3.connect(db_path)
        try:
            cur = conn.cursor()
            deleted = 0
            for table_name in ("local_users", "auth_events"):
                try:
                    cur.execute(f"DELETE FROM {table_name}")
                    deleted += cur.rowcount if cur.rowcount > 0 else 0
                except sqlite3.OperationalError:
                    # Table does not exist yet on a store older than local accounts.
                    pass
            conn.commit()
            print(f"  Cleared local accounts and audit events ({deleted} row(s))")
        finally:
            conn.close()
    except sqlite3.OperationalError as e:
        # Most often "database is locked" because the runtime is still running.
        print(f"  Could not clear local accounts: {e}")
        print("  Stop the runtime and re-run, or pass --keep-local-users.")


if __name__ == "__main__":
    main()
