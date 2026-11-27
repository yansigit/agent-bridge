#!/usr/bin/env python3
"""har_endpoints.py — inventory API endpoints from a HAR capture.

Reads a HAR file (browser devtools / proxy export) and prints the unique
method + host + path list, grouped by host, with the content types seen —
the first pass when reverse-engineering what a web client actually calls.

Usage: har_endpoints.py <capture.har>
"""
import json
import sys
from collections import defaultdict
from urllib.parse import urlparse


def main():
    har = json.load(open(sys.argv[1]))
    seen = defaultdict(set)
    for entry in har.get("log", {}).get("entries", []):
        req = entry.get("request", {})
        url = urlparse(req.get("url", ""))
        if not url.hostname:
            continue
        key = (req.get("method", "?"), url.hostname, url.path)
        ctype = ""
        for h in req.get("headers", []):
            if h.get("name", "").lower() == "content-type":
                ctype = h.get("value", "").split(";")[0]
        seen[key].add(ctype)
    for (method, host, path) in sorted(seen, key=lambda k: (k[1], k[2], k[0])):
        ctypes = ", ".join(sorted(c for c in seen[(method, host, path)] if c))
        print(f"{method:6} https://{host}{path}" + (f"  [{ctypes}]" if ctypes else ""))


if __name__ == "__main__":
    main()
