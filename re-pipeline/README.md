# Grok Bot RE pipeline — web / desktop reverse-engineering playbook

Purpose: when the reference client (kenzim/grokbot-client) stops tracking
the backend, or an endpoint's behavior cannot be explained from the proto
descriptors, recover the truth from the shipping clients themselves.
Built 2026-11-26 so the work is a procedure, not an improvisation.

## Trigger conditions

- drift_watch reports drift that the new reference descriptors do NOT
  explain (the server changed but the reference client did not), or
- the reference repos go stale (no commits while the app visibly changed),
  or
- a needed capability exists in the product but not in the descriptor
  surface we can call (auth refuses, method unimplemented for our client
  type).

## Route A — proto descriptors first (cheapest, already proven)

1. Fresh-clone the reference client into a scratch dir (never run it).
2. If it ships .proto sources (proto/aiserver/v1/), diff them against
   spec-snapshot.json with tools/spec_digest.py.
3. If only pb2 modules ship, extract the method inventory from the
   serialized descriptor with tools/desc_scan.py (decodes the descriptor
   bytes literal as data; does not import the package).
4. Recover field numbers for the messages you need from the .proto text
   or the .pyi stubs, then patch the Go codecs (the repair loop in
   tools/drift_watch.py + the daily cron automates this path).

## Route B — web client capture

1. Open the Grok Bot web app in the managed browser, signed in as the
   user (the browser's login agent handles credentials; never script
   around a sign-in).
2. Exercise exactly one feature at a time (open a bot, send a message,
   open the computers view) while capturing network traffic (HAR export
   from devtools, or the browser's network log).
3. Run tools/har_endpoints.py on the HAR to inventory what the web
   client actually called: hosts, paths, content types.
4. For Connect/protobuf calls, the request/response bodies are protobuf;
   decode them against the descriptor digest (field numbers from
   Route A) with the tolerant wire decoder in internal/wire — unknown
   fields are information, not errors: a field the web client sends
   that we do not is a schema delta.
5. Record findings as a digest update + a short note in this directory
   (dated), then feed the codec patch through the normal repair loop.

## Route C — desktop app bundle

The desktop app is an Electron build; the reference client reads its
session from ~/.config/Grok Bot (Linux) / the OS keyring.

1. Download the official Linux build (AppImage) to a scratch dir. Do
   NOT install or run it on this VM.
2. Extract, don't execute: `./<app>.AppImage --appimage-extract` (or
   `7z x`), then locate resources/app.asar and unpack with
   `npx asar extract` equivalent tooling available locally, or plain
   string extraction when asar tooling is absent.
3. Grep the bundle (text only) for: `api2.cursor.sh`, service paths
   (`aiserver.v1.`), `CLIENT_VERSION` / version strings, and
   `loginDeepControl`. The bundle's version string tells us the schema
   the CURRENT desktop speaks — compare with SCHEMA_VERSION.
4. Any bundled .proto or generated stubs supersede Route A sources.
5. Never extract or reuse the session/credential material from a real
   user profile; bundle analysis is about code, not accounts.

## Rules

- Reading and decoding are fine; executing recovered client code is
  not (it stays in scratch, uninstalled, unrun).
- Captures may contain tokens: HAR files and bundle extracts stay in
  scratch dirs, are never committed, and any token-shaped string is
  treated as a secret (not printed, not logged).
- Every RE finding that changes behavior lands as: updated
  spec-snapshot.json + a Go codec patch + tests + a live smoke, the
  same verification gate as the automated repair loop.
