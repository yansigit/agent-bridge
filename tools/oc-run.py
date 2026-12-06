#!/usr/bin/env python3
"""Run opencode with the OpenCode Go key fetched from the local vault.
The key is captured through a pipe in-process; it is never printed, logged,
or placed on a command line."""
import os
import subprocess
import sys

out = subprocess.run(
    [sys.executable, "/home/hatch/workspace/encryption/vault.py", "get", "--label", "opencode-key"],
    capture_output=True, text=True)
key = out.stdout.strip()
if out.returncode != 0 or not key:
    print("could not fetch opencode-key from vault", file=sys.stderr)
    sys.exit(1)

env = dict(os.environ)
env["OPENCODE_API_KEY"] = key
rc = subprocess.call(["/home/hatch/apps/tmp/aw/opencode"] + sys.argv[1:], env=env)
sys.exit(rc)
