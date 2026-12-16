#!/usr/bin/env python3
"""BCC dynamic inventory. Read one account's Key Store secret from stdin."""
import argparse
import ipaddress
import json
import re
import sys

from baidubce.auth.bce_credentials import BceCredentials
from baidubce.bce_client_configuration import BceClientConfiguration
from baidubce.protocol import HTTPS
from baidubce.services.bcc.bcc_client import BccClient


def instances(client):
    marker = None
    seen = set()
    while True:
        page = client.list_instances(marker=marker, max_keys=1000)
        yield from page.instances
        if page.is_truncated is False:
            return
        marker = page.next_marker
        if not marker or marker in seen:
            raise ValueError("Invalid BCC pagination")
        seen.add(marker)


def group_part(value):
    return re.sub(r"[^A-Za-z0-9_]", "_", value or "")


def inventory(account, secret):
    if not re.fullmatch(r"[a-z][a-z0-9_]*", account) or "__" in account or account.endswith("_"):
        raise ValueError("Invalid account")
    regions = secret.get("regions") or secret.get("region")
    if isinstance(regions, str):
        regions = [regions]
    if not isinstance(regions, list) or not regions or not secret["ak"] or not secret["sk"]:
        raise ValueError("Incomplete configuration")
    hosts = {}
    result = {"_meta": {"hostvars": hosts}, "account_" + account: {"hosts": []}}
    for region in regions:
        if not re.fullmatch(r"[a-z][a-z0-9-]{0,30}", region):
            raise ValueError("Invalid region")
        client = BccClient(BceClientConfiguration(
            credentials=BceCredentials(secret["ak"], secret["sk"]),
            endpoint=f"bcc.{region}.baidubce.com", protocol=HTTPS,
            connection_timeout_in_mills=10000,
        ))
        for vm in instances(client):
            if not re.fullmatch(r"i-[A-Za-z0-9-]+", vm.id):
                raise ValueError("Invalid instance ID")
            alias = f"{account}__{region}__{vm.id}"
            if alias in hosts:
                raise ValueError("Duplicate instance")
            tags = {tag.tag_key: tag.tag_value or "" for tag in vm.tags or []}
            names = dict.fromkeys(name for name in (vm.name, vm.hostname) if name)
            hosts[alias] = {
                "ansible_host": str(ipaddress.IPv4Address(vm.internal_ip)),
                "hostname": " / ".join(names) or vm.id,
                "vpc_id": vm.vpc_id or "",
                "tags": tags,
            }
            result["account_" + account]["hosts"].append(alias)
            groups = ["tag_" + group_part(k) + "_" + group_part(v) for k, v in tags.items()]
            if vm.vpc_id:
                groups.append("vpc_" + group_part(vm.vpc_id))
            for group in set(groups):
                result.setdefault(group, {"hosts": []})["hosts"].append(alias)
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--account", required=True)
    parser.add_argument("--list", action="store_true", required=True)
    args = parser.parse_args()
    try:
        print(json.dumps(inventory(args.account, json.load(sys.stdin))))
    except Exception:
        # SDK exceptions can contain signed request details.
        sys.exit("BCC inventory unavailable. Check the secret, regions and list permissions.")
