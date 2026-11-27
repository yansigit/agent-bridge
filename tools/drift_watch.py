#!/usr/bin/env python3
"""drift_watch.py — detect Grok Bot API drift before it breaks gbot-go.

Steps:
1. Fresh-clone the reference client (kenzim/grokbot-client) into a temp dir.
2. Build its spec digest (tools/spec_digest.py) and diff it against the
   committed baseline spec-snapshot.json: schema version, service methods
   added/removed, message fields added/removed/renumbered.
3. Live smoke (read-only): `gbot-go bots` and `gbot-go status` on a known
   message id, using the saved login.

Verdict JSON on stdout. Exit codes: 0 = no drift, smoke OK;
2 = spec drift detected; 3 = smoke failure (backend/auth/transport);
4 = watch itself failed (clone/digest error).

State (drift-state.json next to this repo, gitignored): records the last
check time, the last drift signature, and which signatures already had a
repair attempt, so the repair loop never thrashes on the same drift twice.
"""
import hashlib
import json
import subprocess
import sys
import tempfile
import time
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
SNAPSHOT = REPO / "spec-snapshot.json"
STATE = REPO / "drift-state.json"
GBOT = REPO / "gbot-go"
CLIENT_REPO = "https://github.com/Kenzim/grokbot-client.git"
SMOKE_MESSAGE_ID = "dfa50ac7-074c-4d86-b909-2c3c3b2838ae"
SMOKE_BOT = "Orchestrator"


def load_state():
    if STATE.exists():
        return json.loads(STATE.read_text())
    return {"repair_attempts": {}}


def digest_of(checkout: Path):
    out = subprocess.run([sys.executable, str(REPO / "tools" / "spec_digest.py"), str(checkout)],
                         capture_output=True, text=True, timeout=120)
    if out.returncode != 0:
        raise RuntimeError(f"spec_digest failed: {out.stderr[:300]}")
    return json.loads(out.stdout)


def diff(old, new):
    changes = []
    if old.get("schema_version") != new.get("schema_version"):
        changes.append(f"schema_version: {old.get('schema_version')} -> {new.get('schema_version')}")
    osvc, nsvc = old.get("services", {}), new.get("services", {})
    for svc in sorted(set(osvc) | set(nsvc)):
        o, n = set(osvc.get(svc, [])), set(nsvc.get(svc, []))
        for m in sorted(n - o):
            changes.append(f"method added: {svc}/{m}")
        for m in sorted(o - n):
            changes.append(f"method removed: {svc}/{m}")
    omsg, nmsg = old.get("messages", {}), new.get("messages", {})
    for msg in sorted(set(omsg) | set(nmsg)):
        o, n = set(omsg.get(msg, [])), set(nmsg.get(msg, []))
        for f in sorted(n - o):
            changes.append(f"field added: {msg}: {f}")
        for f in sorted(o - n):
            changes.append(f"field removed: {msg}: {f}")
    return changes


def smoke():
    problems = []
    try:
        r = subprocess.run([str(GBOT), "bots"], capture_output=True, text=True, timeout=90)
        if r.returncode != 0 or "Orchestrator" not in r.stdout:
            problems.append(f"bots smoke failed: {(r.stdout + r.stderr)[:200]}")
    except Exception as e:
        problems.append(f"bots smoke error: {e}")
    try:
        r = subprocess.run([str(GBOT), "status", "--bot", SMOKE_BOT, SMOKE_MESSAGE_ID],
                           capture_output=True, text=True, timeout=90)
        if r.returncode != 0 or "ACCEPTED" not in r.stdout:
            problems.append(f"status smoke failed: {(r.stdout + r.stderr)[:200]}")
    except Exception as e:
        problems.append(f"status smoke error: {e}")
    return problems


def main():
    verdict = {"checked_at": int(time.time()), "drift": False, "changes": [],
               "smoke_problems": [], "signature": None, "repair_attempted": False}
    try:
        with tempfile.TemporaryDirectory(prefix="gbot-drift-") as td:
            clone = Path(td) / "grokbot-client"
            r = subprocess.run(["git", "clone", "--depth", "1", "-q", CLIENT_REPO, str(clone)],
                               capture_output=True, text=True, timeout=300)
            if r.returncode != 0:
                print(json.dumps({**verdict, "error": f"clone failed: {r.stderr[:300]}"}))
                return 4
            new = digest_of(clone)
        old = json.loads(SNAPSHOT.read_text())
        changes = diff(old, new)
        verdict["changes"] = changes
        verdict["drift"] = bool(changes)
        verdict["new_schema_version"] = new.get("schema_version")
    except Exception as e:
        print(json.dumps({**verdict, "error": str(e)[:300]}))
        return 4
    verdict["smoke_problems"] = smoke()
    if verdict["drift"]:
        verdict["signature"] = hashlib.sha256(
            "\n".join(verdict["changes"]).encode()).hexdigest()[:16]
        st = load_state()
        verdict["repair_attempted"] = verdict["signature"] in st.get("repair_attempts", {})
    st = load_state()
    st["last_check"] = verdict["checked_at"]
    st["last_signature"] = verdict["signature"]
    STATE.write_text(json.dumps(st, indent=1))
    print(json.dumps(verdict, indent=1))
    if verdict["smoke_problems"]:
        return 3
    return 2 if verdict["drift"] else 0


if __name__ == "__main__":
    sys.exit(main())
