#!/usr/bin/env python3
"""One-shot Grok Bot reply listener v2 (no schedule).

Fix history: v1 missed real replies for two reasons:
  1. A fresh watch namespace initializes its cursor at the tail, so any
     reply posted before the listener was first armed is invisible.
  2. In stream mode, events that arrive while the listener is down are
     treated as replay on reconnect and the cursor advances WITHOUT
     emitting them.

v2 keeps its own delivered watermark (per account: the ts + entry_id of
the newest assistant event already handed over) and, on every arm:
  a. BACKLOG SCAN: polls a throwaway watch namespace with --from-start,
     and delivers the oldest assistant event newer than the watermark.
  b. If no backlog, STREAMS live events (persistent notify-<acct>
     namespace), skipping anything at or below the watermark, and
     delivers the first newer assistant event.
Delivery = print the event JSON on stdout and exit 0; the caller's
completion handoff is the wake-up. Handle it, then re-arm.

    notify_listen.py [--account <name>] [--bot <name>]
    notify_listen.py --init-watermark [--account <name>] [--bot <name>]

--init-watermark sets the watermark to the newest assistant event
currently in the transcript (for bootstrapping after results were
already read through another channel) and exits 3 without delivering.
"""
import argparse
import json
import subprocess
import sys
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
BIN = ROOT / "gbot-go"
STATE = Path.home() / ".config" / "grokbot-go" / "notify-delivered.json"
WATCH_STATE = Path.home() / ".config" / "grokbot-go" / "watch-state.json"


def load_wm():
    try:
        return json.loads(STATE.read_text())
    except Exception:
        return {}


def save_wm(wm):
    STATE.parent.mkdir(parents=True, exist_ok=True)
    tmp = STATE.with_suffix(".tmp")
    tmp.write_text(json.dumps(wm, indent=1))
    tmp.replace(STATE)


def run_watch(args, timeout=180):
    out = subprocess.run([str(BIN), "watch", *args],
                         capture_output=True, text=True, timeout=timeout)
    events = []
    for line in out.stdout.splitlines():
        line = line.strip()
        if line.startswith("{"):
            try:
                events.append(json.loads(line))
            except Exception:
                pass
    return events


def drop_scratch_namespace(key):
    try:
        d = json.loads(WATCH_STATE.read_text())
        if key in d.get("accounts", {}):
            del d["accounts"][key]
            WATCH_STATE.write_text(json.dumps(d))
    except Exception:
        pass


def is_newer(ev, mark):
    if not mark:
        return True
    ts = ev.get("ts_ms") or 0
    if ts != mark.get("ts", 0):
        return ts > mark.get("ts", 0)
    return ev.get("entry_id") != mark.get("entry_id")


def assistant_events(events):
    return [e for e in events
            if e.get("sender") == "assistant" and (e.get("text") or "").strip()]


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--account", default="")
    ap.add_argument("--bot", default="Orchestrator")
    ap.add_argument("--init-watermark", action="store_true")
    a = ap.parse_args()
    acct = a.account or "main"
    acct_args = ["--account", a.account] if a.account else []

    scratch = f"scratch-{acct}-{int(time.time())}"
    try:
        history = run_watch(["--once", "--json", "--from-start",
                             "--bot", a.bot, "--watch-key", scratch,
                             *acct_args])
    finally:
        drop_scratch_namespace(scratch)
    replies = assistant_events(history)

    if a.init_watermark:
        if replies:
            newest = max(replies, key=lambda e: e.get("ts_ms") or 0)
            wm = load_wm()
            wm[acct] = {"ts": newest.get("ts_ms") or 0,
                        "entry_id": newest.get("entry_id")}
            save_wm(wm)
            print(f"watermark[{acct}] = ts {wm[acct]['ts']} "
                  f"entry {wm[acct]['entry_id']}")
        else:
            print(f"watermark[{acct}]: no assistant events found")
        return 3

    wm = load_wm()
    mark = wm.get(acct)
    if mark is None:
        # First arm ever: replies newer than the newest user message are
        # treated as undelivered; anything older counts as seen.
        user_ts = max((e.get("ts_ms") or 0 for e in history
                       if e.get("sender") != "assistant"), default=0)
        mark = {"ts": user_ts, "entry_id": None}
    pending = [e for e in replies if is_newer(e, mark)]
    if pending:
        ev = min(pending, key=lambda e: e.get("ts_ms") or 0)
        wm[acct] = {"ts": ev.get("ts_ms") or 0,
                    "entry_id": ev.get("entry_id")}
        save_wm(wm)
        print(json.dumps(ev))
        return 0

    # No backlog: stream live events on the persistent notify namespace.
    cmd = [str(BIN), "watch", "--stream", "--json", "--bot", a.bot,
           "--watch-key", f"notify-{acct}", *acct_args]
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
            if ev.get("sender") != "assistant" or not (ev.get("text") or "").strip():
                continue
            if not is_newer(ev, mark):
                continue
            wm[acct] = {"ts": ev.get("ts_ms") or 0,
                        "entry_id": ev.get("entry_id")}
            save_wm(wm)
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
    print(f"notify_listen: stream exited rc={proc.returncode} without an "
          f"event. stderr tail: {err[-300:]}", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
