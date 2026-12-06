#!/usr/bin/env python3
"""Run opencode with the OpenCode Go key fetched in-process from the local vault.
The key is never printed, logged, or placed on a command line."""
import importlib.util
import os
import subprocess
import sys

spec = importlib.util.spec_from_file_location("vault", "/home/hatch/workspace/encryption/vault.py")
vault = importlib.util.module_from_spec(spec)
spec.loader.exec_module(vault)

data = vault._decrypt_vault()
key = None
for e in data.get("entries", []):
    if e.get("label") == "opencode-key":
        key = e.get("value")
        break
if not key:
    print("opencode-key not found in vault", file=sys.stderr)
    sys.exit(1)

env = dict(os.environ)
env["OPENCODE_API_KEY"] = key
rc = subprocess.call(["/home/hatch/apps/tmp/aw/opencode"] + sys.argv[1:], env=env)
sys.exit(rc)
