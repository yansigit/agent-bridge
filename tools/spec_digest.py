#!/usr/bin/env python3
"""spec_digest.py — build a diffable digest of a grokbot-client checkout.

Reads the checkout's proto/aiserver/v1/*.proto sources and its
SCHEMA_VERSION, and emits JSON:
  {"schema_version": "...",
   "services": {"<Service>": ["<Method>", ...]},
   "messages": {"<Message>": ["<type> <name> = <n>;", ...]}}

Usage: spec_digest.py <path-to-grokbot-client-checkout>
"""
import json
import re
import sys
from pathlib import Path


def main():
    root = Path(sys.argv[1])
    version = None
    init = root / "grokbot" / "__init__.py"
    if init.exists():
        m = re.search(r'SCHEMA_VERSION\s*=\s*"([^"]+)"', init.read_text(errors="ignore"))
        if m:
            version = m.group(1)
    services = {}
    messages = {}
    proto_dir = root / "proto" / "aiserver" / "v1"
    for proto in sorted(proto_dir.glob("*.proto")):
        text = proto.read_text(errors="ignore")
        text = re.sub(r"//[^\n]*", "", text)
        for sm in re.finditer(r"service\s+(\w+)\s*\{", text):
            svc = sm.group(1)
            body = text[sm.end():]
            depth, i = 1, 0
            while i < len(body) and depth:
                if body[i] == "{":
                    depth += 1
                elif body[i] == "}":
                    depth -= 1
                i += 1
            block = body[:i]
            methods = re.findall(r"rpc\s+(\w+)\s*\(", block)
            services.setdefault(svc, []).extend(methods)
        for mm in re.finditer(r"message\s+(\w+)\s*\{", text):
            msg = mm.group(1)
            body = text[mm.end():]
            depth, i = 1, 0
            while i < len(body) and depth:
                if body[i] == "{":
                    depth += 1
                elif body[i] == "}":
                    depth -= 1
                i += 1
            block = body[:i]
            fields = []
            for line in block.splitlines():
                line = line.strip()
                fm = re.match(r"((?:repeated|optional)\s+)?([\w.]+)\s+(\w+)\s*=\s*(\d+)", line)
                if fm and not line.startswith(("rpc ", "reserved")):
                    fields.append(line.rstrip(";") + ";")
            if fields:
                messages[msg] = sorted(set(fields))
    for svc in services:
        services[svc] = sorted(set(services[svc]))
    print(json.dumps({"schema_version": version, "services": services,
                      "messages": messages}, indent=1, sort_keys=True))


if __name__ == "__main__":
    main()
