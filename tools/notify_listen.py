#!/usr/bin/env python3
"""One-shot Grok Bot reply listener (no schedule, no polling loop).

Runs `gbot-go watch --stream --json` with a dedicated --watch-key cursor
namespace (so it never consumes the cursors bot_queue collect relies on)
and exits as soon as the first assistant (bot) reply event arrives,
printing that event as one JSON line on stdout. The caller's completion
handoff is the wake-up: handle the event, then re-arm the listener.

Usage:
    notify_listen.py [--account <name>] [--bot <name>]

Exit codes: 0 = an assistant event was captured (printed on stdout);
1 = the watch process ended without an assistant event (re-arm and
check stderr); 2 = usage error.
"""
import argparse
import json
import subprocess
import sys
from pathlib import Path

BIN = Path(__file__).resolve().parent.parent / "gbot-go"


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--account", default="")
    ap.add_argument("--bot", default="Orchestrator")
    a = ap.parse_args()

    key = f"notify-{a.account or 'main'}"
    cmd = [str(BIN), "watch", "--stream", "--json", "--bot", a.bot,
           "--watch-key", key]
    if a.account:
        cmd += ["--account", a.account]
    proc = subprocess.Popen(cmd, stdout=subprocess.PIPE,
                            stderr=subprocess.PIPE, text=True)
    try:
        for line in proc.stdout:
            line = line.strip()
            if not line.startswith("{"):
                continue
            try:
                ev = json.loads(line)
            except Exception:
                continue
            if ev.get("sender") == "assistant" and (ev.get("text") or "").strip():
                print(line, flush=True)
                proc.terminate()
                try:
                    proc.wait(timeout=10)
                except subprocess.TimeoutExpired:
                    proc.kill()
                return 0
    finally:
        if proc.poll() is None:
            proc.terminate()
    err = proc.stderr.read() if proc.stderr else ""
    print(f"notify_listen: watch exited rc={proc.returncode} without an "
          f"assistant event. stderr tail: {err[-300:]}", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
