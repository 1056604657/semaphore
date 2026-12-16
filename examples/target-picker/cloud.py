#!/usr/bin/env python3
"""Offline fixture. All addresses are documentation addresses."""
import json

hosts = {}
inventory = {"_meta": {"hostvars": hosts}}
for account, count in [("account_ccslocal_stg", 15), ("account_demo_dev", 3)]:
    members = []
    inventory[account] = {"hosts": members}
    for i in range(1, count + 1):
        role = ["api", "web", "db"][i % 3]
        name = f"{account.split('_')[-1]}-{role}-{i:02}"
        members.append(name)
        hosts[name] = {
            "ansible_host": f"192.0.2.{i if count == 15 else i + 100}",
            "ansible_connection": "local",
            "vpc_id": "vpc-east" if i % 2 else "vpc-west",
        }
        inventory.setdefault(f"tag_role_{role}", {"hosts": []})["hosts"].append(name)
print(json.dumps(inventory))
