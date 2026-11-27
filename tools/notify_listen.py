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
import contextlib
import fcntl
import json
import os
import subprocess
import sys
import tempfile
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
BIN = ROOT / "gbot-go"
STATE = Path.home() / ".config" / "grokbot-go" / "notify-delivered.json"
WATCH_STATE = Path.home() / ".config" / "grokbot-go" / "watch-state.json"


@contextlib.contextmanager
def _wm_lock():
    STATE.parent.mkdir(parents=True, exist_ok=True)
    lock_path = STATE.with_suffix(".lock")
    with open(lock_path, "a+", encoding="utf-8") as lf:
        fcntl.flock(lf.fileno(), fcntl.LOCK_EX)
        try:
            yield
        finally:
            fcntl.flock(lf.fileno(), fcntl.LOCK_UN)


def load_wm():
    try:
        text = STATE.read_text(encoding="utf-8")
    except FileNotFoundError:
        return {}
    except Exception:
        return {}
    if not text.strip():
        return {}
    try:
        data = json.loads(text)
    except Exception:
        return {}
    return data if isinstance(data, dict) else {}


def save_wm(wm):
    STATE.parent.mkdir(parents=True, exist_ok=True)
    payload = json.dumps(wm, indent=1)
    fd, tmp_name = tempfile.mkstemp(
        dir=str(STATE.parent),
        prefix=f".{STATE.name}.",
        suffix=".tmp",
    )
    tmp_path = Path(tmp_name)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as f:
            f.write(payload)
            f.flush()
            os.fsync(f.fileno())
        os.replace(tmp_path, STATE)
    except BaseException:
        try:
            tmp_path.unlink(missing_ok=True)
        except OSError:
            pass
        raise


def record_delivery(acct, ev):
    """Durably persist the delivered watermark before emitting the event.

    Returns False if a concurrent run already recorded a watermark at or above
    this event, True once the updated watermark is atomically written to disk.
    """
    new_mark = {
        "ts": ev.get("ts_ms") or 0,
        "entry_id": ev.get("entry_id"),
    }
    with _wm_lock():
        wm = load_wm()
        current = wm.get(acct)
        if current is not None and not is_newer(ev, current):
            return False
        wm[acct] = new_mark
        save_wm(wm)
    return True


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

    scratch = f"scratch-{acct}-{os.getpid()}-{int(time.time())}"
    try:
        history = run_watch(["--once", "--json", "--from-start",
                             "--bot", a.bot, "--watch-key", scratch,
                             *acct_args])
    finally:
        drop_scratch_namespace(scratch)
    replies = assistant_events(history)

    if a.init_watermark:
        if replies:
            newest = max(replies, key=lambda e: (e.get("ts_ms") or 0, e.get("seq") or 0))
            with _wm_lock():
                wm = load_wm()
                wm[acct] = {"ts": newest.get("ts_ms") or 0,
                            "entry_id": newest.get("entry_id")}
                save_wm(wm)
                saved = wm[acct]
            print(f"watermark[{acct}] = ts {saved['ts']} "
                  f"entry {saved['entry_id']}")
        else:
            print(f"watermark[{acct}]: no assistant events found")
        return 3

    with _wm_lock():
        wm = load_wm()
    mark = wm.get(acct)
    if mark is None:
        # First arm ever: replies newer than the newest user message are
        # treated as undelivered; anything older counts as seen.
        user_ts = max((e.get("ts_ms") or 0 for e in history
                       if e.get("sender") != "assistant"), default=0)
        mark = {"ts": user_ts, "entry_id": None}
    pending = sorted(
        (e for e in replies if is_newer(e, mark)),
        key=lambda e: (e.get("ts_ms") or 0, e.get("seq") or 0),
    )
    for ev in pending:
        if record_delivery(acct, ev):
            print(json.dumps(ev), flush=True)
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
            if not record_delivery(acct, ev):
                continue
            proc.terminate()
            try:
                proc.wait(timeout=10)
            except subprocess.TimeoutExpired:
                proc.kill()
            print(line, flush=True)
            return 0
    finally:
        if proc.poll() is None:
            proc.terminate()
    if proc.returncode is None:
        proc.wait()
    err = proc.stderr.read() if proc.stderr else ""
    print(f"notify_listen: stream exited rc={proc.returncode} without an "
          f"event. stderr tail: {err[-300:]}", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
