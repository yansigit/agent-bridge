#!/usr/bin/env bash
# Persistent Grok Bot -> Muse inbound listener loop.
#
# Runs tools/notify_listen.py (one-shot: backlog scan, then live stream;
# delivers ONE assistant event on stdout and exits) in a re-arm loop,
# appending every delivered event as one JSON line to the inbox file.
# A Hatch hook polls the inbox and wakes an agent per new event; a
# watchdog cron restarts this loop if it dies (e.g. VM replacement).
#
# Singleton: an flock on the lock file guarantees one loop instance.
# The durable delivered-watermark lives in notify_listen.py's state
# (~/.config/grokbot-go/notify-delivered.json) and is recorded BEFORE
# the event is printed, so a crash can lose at most the in-flight event;
# the watchdog backfills from the thread in that case.
set -u

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
STATE_DIR="$HOME/.config/grokbot-go"
INBOX="$STATE_DIR/inbox.jsonl"
LOG="$STATE_DIR/notify-loop.log"
LOCK="$STATE_DIR/notify-loop.lock"
BOT="${GBOT_NOTIFY_BOT:-Orchestrator}"

mkdir -p "$STATE_DIR"
exec 9>"$LOCK"
if ! flock -n 9; then
  echo "$(date -Is) another notify loop holds the lock; exiting" >>"$LOG"
  exit 0
fi
echo $$ >"$STATE_DIR/notify-loop.pid"

echo "$(date -Is) notify loop started (bot=$BOT, inbox=$INBOX)" >>"$LOG"
while true; do
  start=$(date +%s)
  python3 "$ROOT/tools/notify_listen.py" --bot "$BOT" >>"$INBOX" 2>>"$LOG"
  rc=$?
  dur=$(( $(date +%s) - start ))
  echo "$(date -Is) listener exited rc=$rc after ${dur}s; re-arming" >>"$LOG"
  if [ "$rc" -ne 0 ] && [ "$dur" -lt 10 ]; then
    sleep 30   # fast failure (auth/stream error): back off, avoid hot spin
  else
    sleep 3
  fi
done
