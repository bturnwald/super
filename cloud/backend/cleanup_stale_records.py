"""
Dev cleanup: remove InstanceAccess records written with the old gsi3pk/gsi3sk keys.

These were created before the GSI3 → GSI2 consolidation and are now invisible to
list_user_instances (which queries GSI2). They cause runtime logins to fail
because the access record can't be found.

Prerequisites
-------------
  pip install boto3

AWS credentials must be available via one of:
  - Environment variables: AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, AWS_DEFAULT_REGION
  - AWS CLI profile:       aws configure  (or --profile <name>)
  - IAM role on the host

Usage
-----
  # Preview what would be deleted (no changes made):
  TABLE_NAME=stratum AWS_DEFAULT_REGION=us-east-1 python cleanup_stale_records.py --dry-run

  # Delete stale records (prompts for confirmation):
  TABLE_NAME=stratum AWS_DEFAULT_REGION=us-east-1 python cleanup_stale_records.py

  # Using a named AWS profile:
  AWS_PROFILE=stratum-dev TABLE_NAME=stratum AWS_DEFAULT_REGION=us-east-1 python cleanup_stale_records.py
"""
import argparse
import os

import boto3

TABLE_NAME = os.environ.get("TABLE_NAME", "stratum")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--dry-run", action="store_true",
                        help="Print what would be deleted without making changes")
    args = parser.parse_args()

    table = boto3.resource("dynamodb").Table(TABLE_NAME)

    # Scan for any item that still has a gsi3pk attribute (stale format)
    paginator = table.meta.client.get_paginator("scan")
    pages = paginator.paginate(
        TableName=TABLE_NAME,
        FilterExpression="attribute_exists(gsi3pk)",
    )

    to_delete = []
    for page in pages:
        for raw in page.get("Items", []):
            pk = raw.get("pk", {}).get("S", "")
            sk = raw.get("sk", {}).get("S", "")
            to_delete.append({"pk": pk, "sk": sk})

    if not to_delete:
        print("No stale records found.")
        return

    print(f"Found {len(to_delete)} stale record(s) with gsi3pk keys:\n")
    for item in to_delete:
        print(f"  pk={item['pk']}  sk={item['sk']}")

    if args.dry_run:
        print(f"\nDry run — {len(to_delete)} record(s) would be deleted.")
        return

    print()
    confirm = input(f"Delete {len(to_delete)} record(s)? [y/N] ").strip().lower()
    if confirm != "y":
        print("Aborted.")
        return

    for item in to_delete:
        table.delete_item(Key={"pk": item["pk"], "sk": item["sk"]})
        print(f"  DELETED  pk={item['pk']}  sk={item['sk']}")

    print(f"\nDone. {len(to_delete)} record(s) deleted.")


if __name__ == "__main__":
    main()
