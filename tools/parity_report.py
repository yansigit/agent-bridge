#!/usr/bin/env python3
"""Generate PARITY-REPORT.md from the RPC lists in the proto sources.

Run from the repository root:

    python3 tools/parity_report.py

Check that the checked-in report is current:

    python3 tools/parity_report.py --check

The script is deterministic and uses only the Python standard library.
"""

import difflib
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
PROTO_DIR = ROOT / "spec" / "proto" / "aiserver" / "v1"
REPORT = ROOT / "PARITY-REPORT.md"

SERVICES = [
    ("GrokBotService", "GrokBotService.proto", "internal/grokbot"),
    ("DashboardService", "DashboardService.proto", "internal/dashboard"),
]

RPC_RE = re.compile(
    r"rpc\s+(\w+)\s*\(\s*(\w+)\s*\)\s*returns\s*\(\s*(stream\s+)?(\w+)\s*\)"
)

APPROVAL_RESOLUTION = {
    "ResolveGrokBotCredentialRequest",
    "ResolveGrokBotAutoReviewApproval",
    "ResolveGrokBotLocalToolPermission",
    "ResolveGrokBotVirtualCardApproval",
    "ApproveOnePasswordCredentialRequest",
    "DenyOnePasswordCredentialRequest",
    "SetOnePasswordAlwaysAllow",
}

HOST_INTERNAL = {
    "ReportSandBoxHostState",
    "AdminGetSandBoxHostStatus",
    "AdminUpdateSandBoxHost",
    "NotifySandAgentTurnFinished",
    "ClearGrokBotHarnessMigrationHoldInternal",
    "GetGrokBotHarnessMigrationStatusInternal",
}

TEAM_ADMIN = {
    "StartBulkTeamMemberSandBoxOperation",
    "GetBulkTeamMemberSandBoxOperationStatus",
    "ListTeamMemberSandBoxes",
    "KillTeamMemberSandBox",
    "RecreateTeamMemberSandBox",
    "GetTeamMemberSandBoxMigrationStatus",
    "SaveTeamSandSetupManifest",
    "DeleteTeamSandSetupManifest",
    "AdminListGrokBotTeamAgents",
    "AdminGetGrokBotTeamAgentSharedState",
}

LOCAL_TOOL_PERMISSION_EXCEPTION = "UpdateSandMachineLocalToolPermission"

REASONS = {
    "approval-resolution": (
        "Human approval control: stays in the app. A bridge/agent must not be "
        "able to resolve its own approvals."
    ),
    "host-internal": (
        "Host/internal plumbing, not a user-facing operation (sandbox host "
        "reporting/status, turn-finished notification, harness migration "
        "internals, marketplace internal admin methods)."
    ),
    "team-admin": (
        "Requires team-admin host identity (bulk team sandbox operations and "
        "other team admin operations)."
    ),
    "admin": (
        "Admin* method (hibernate/restore/recreate/snapshot/session-box/"
        "agent-admin operations) that needs admin/host identity; there is no "
        "user-callable equivalent in the proto. Whether the server would accept "
        "a user token was NOT verified (no live backend calls were made); no UI "
        "was built speculatively."
    ),
}

DEFERRED_REASON = (
    "Not in the Wave 3 brief scope; no code written. Candidate for a later wave."
)

LOCAL_TOOL_PERMISSION_REASON = (
    "Not in the Wave 3 brief; it sets a local-tool permission and is arguably "
    "the same class as local-tool-permission resolution, so it needs an "
    "explicit decision before being built."
)

CATEGORY_ORDER = ["approval-resolution", "host-internal", "team-admin", "admin"]


def parse_proto(path):
    """Return RPCs in proto order: (name, request, response, is_stream)."""
    text = path.read_text(encoding="utf-8")
    text = re.sub(r"//[^\n]*", "", text)
    rpcs = []
    for m in RPC_RE.finditer(text):
        name, request, stream, response = m.groups()
        rpcs.append((name, request, response, bool(stream)))
    return rpcs


def go_source_files(package_dir):
    base = ROOT / package_dir
    if not base.is_dir():
        return []
    return sorted(
        p for p in base.rglob("*.go") if p.is_file() and not p.name.endswith("_test.go")
    )


def find_implemented_files(rpc_name, sources):
    needle = '"' + rpc_name + '"'
    files = []
    for path in sources:
        try:
            text = path.read_text(encoding="utf-8")
        except OSError:
            continue
        if needle in text:
            files.append(path.relative_to(ROOT).as_posix())
    return sorted(files)


def classify(service, rpc_name, implemented_files):
    """Return (status, category, detail).

    Explicit exclusion lists win over everything. Then the dashboard
    local-tool-permission exception. Then implementation detection, the generic
    Admin rule, and finally deferral.
    """
    if rpc_name in APPROVAL_RESOLUTION:
        return "excluded", "approval-resolution", REASONS["approval-resolution"]
    if rpc_name in HOST_INTERNAL or rpc_name.endswith("Internal"):
        return "excluded", "host-internal", REASONS["host-internal"]
    if rpc_name in TEAM_ADMIN:
        return "excluded", "team-admin", REASONS["team-admin"]
    if service == "DashboardService" and rpc_name == LOCAL_TOOL_PERMISSION_EXCEPTION:
        return "deferred", None, LOCAL_TOOL_PERMISSION_REASON
    if implemented_files:
        return "implemented", None, ", ".join(implemented_files)
    if rpc_name.startswith("Admin"):
        return "excluded", "admin", REASONS["admin"]
    return "deferred", None, DEFERRED_REASON


def build_rows():
    rows = {}
    for service, proto_name, package_dir in SERVICES:
        rpcs = parse_proto(PROTO_DIR / proto_name)
        sources = go_source_files(package_dir)
        service_rows = []
        for idx, (name, request, response, is_stream) in enumerate(rpcs, start=1):
            files = find_implemented_files(name, sources)
            status, category, detail = classify(service, name, files)
            service_rows.append({
                "num": idx,
                "name": name,
                "request": request,
                "response": response,
                "stream": is_stream,
                "status": status,
                "category": category,
                "detail": detail,
            })
        rows[service] = service_rows
    return rows


def count_status(rows):
    counts = {"implemented": 0, "deferred": 0}
    for category in CATEGORY_ORDER:
        counts["excluded:" + category] = 0
    for row in rows:
        if row["status"] == "excluded":
            counts["excluded:" + row["category"]] += 1
        else:
            counts[row["status"]] += 1
    counts["excluded"] = sum(counts["excluded:" + c] for c in CATEGORY_ORDER)
    counts["total"] = len(rows)
    return counts


def render(rows):
    lines = []
    lines.append("# Bridge parity report")
    lines.append("")
    lines.append(
        "This report is generated from the RPC lists in "
        "`spec/proto/aiserver/v1/GrokBotService.proto` and "
        "`spec/proto/aiserver/v1/DashboardService.proto`. Run "
        "`python3 tools/parity_report.py` from the repository root to regenerate "
        "it, or `python3 tools/parity_report.py --check` to verify that the "
        "checked-in copy is current. An RPC is marked implemented when its name "
        "appears as a quoted Go string literal in a non-test `.go` file under the "
        "corresponding `internal/grokbot` or `internal/dashboard` package."
    )
    lines.append("")

    counts_by_service = {service: count_status(rows[service]) for service in rows}
    overall = {"implemented": 0, "deferred": 0, "excluded": 0, "total": 0}
    for category in CATEGORY_ORDER:
        overall["excluded:" + category] = 0
    for service in SERVICES:
        counts = counts_by_service[service[0]]
        for key in overall:
            overall[key] += counts[key]

    expected_totals = {}
    for service, proto_name, _package_dir in SERVICES:
        expected_totals[service] = len(parse_proto(PROTO_DIR / proto_name))

    for service, proto_name, _package_dir in SERVICES:
        if counts_by_service[service]["total"] != expected_totals[service]:
            sys.stderr.write(
                "error: %s has %d RPC rows but %d rpc lines were parsed\n"
                % (service, counts_by_service[service]["total"], expected_totals[service])
            )
            return None
    if overall["total"] != sum(expected_totals.values()):
        sys.stderr.write(
            "error: overall total %d does not match parsed rpc lines %d\n"
            % (overall["total"], sum(expected_totals.values()))
        )
        return None

    header = (
        "| Service | Implemented | Excluded: approval-resolution | "
        "Excluded: host-internal | Excluded: team-admin | Excluded: admin | "
        "Excluded total | Deferred | Total |"
    )
    separator = "|" + "---|" * 9
    lines.append("## Summary")
    lines.append("")
    lines.append(header)
    lines.append(separator)
    for service, _proto_name, _package_dir in SERVICES:
        c = counts_by_service[service]
        lines.append(
            "| %s | %d | %d | %d | %d | %d | %d | %d | %d |"
            % (
                service,
                c["implemented"],
                c["excluded:approval-resolution"],
                c["excluded:host-internal"],
                c["excluded:team-admin"],
                c["excluded:admin"],
                c["excluded"],
                c["deferred"],
                c["total"],
            )
        )
    lines.append(
        "| **Overall** | %d | %d | %d | %d | %d | %d | %d | %d |"
        % (
            overall["implemented"],
            overall["excluded:approval-resolution"],
            overall["excluded:host-internal"],
            overall["excluded:team-admin"],
            overall["excluded:admin"],
            overall["excluded"],
            overall["deferred"],
            overall["total"],
        )
    )
    lines.append("")

    lines.append("## Excluded RPCs")
    lines.append("")
    for category in CATEGORY_ORDER:
        names = []
        for service, _proto_name, _package_dir in SERVICES:
            for row in rows[service]:
                if row["status"] == "excluded" and row["category"] == category:
                    names.append(row["name"])
        if not names:
            continue
        lines.append("### %s" % category)
        lines.append("")
        lines.append(REASONS[category])
        lines.append("")
        for name in names:
            lines.append("- %s" % name)
        lines.append("")

    for service, _proto_name, _package_dir in SERVICES:
        lines.append("## %s" % service)
        lines.append("")
        lines.append("| # | RPC | Request -> Response | Status | Category/Reason or Go files |")
        lines.append("|---|---|---|---|---|")
        for row in rows[service]:
            if row["stream"]:
                signature = "%s -> stream %s" % (row["request"], row["response"])
            else:
                signature = "%s -> %s" % (row["request"], row["response"])
            if row["status"] == "excluded":
                detail = "**%s** - %s" % (row["category"], row["detail"])
            else:
                detail = row["detail"]
            lines.append(
                "| %d | %s | %s | %s | %s |"
                % (row["num"], row["name"], signature, row["status"], detail)
            )
        lines.append("")

    lines.append("## Notes")
    lines.append("")
    lines.append(
        "- EnsureSandBox and PresignSandBoxStoreWrites were implemented before "
        "Wave 3."
    )
    lines.append("- Wave 3 commands reference the README.")
    lines.append(
        "- Hibernate/restore have no user-callable RPC in the proto (only Admin* "
        "ones)."
    )
    lines.append("")

    return "\n".join(lines)


def main(argv):
    check = "--check" in argv[1:]
    unknown = [a for a in argv[1:] if a != "--check"]
    if unknown:
        sys.stderr.write("error: unknown argument(s): %s\n" % " ".join(unknown))
        return 2

    rows = build_rows()
    report = render(rows)
    if report is None:
        return 1

    if check:
        if not REPORT.exists():
            sys.stderr.write("error: %s does not exist\n" % REPORT.name)
            return 1
        current = REPORT.read_text(encoding="utf-8")
        if current == report:
            print("%s is up to date." % REPORT.name)
            return 0
        diff = difflib.unified_diff(
            current.splitlines(),
            report.splitlines(),
            fromfile=REPORT.name + " (checked in)",
            tofile=REPORT.name + " (generated)",
            lineterm="",
        )
        sys.stderr.write("%s is out of date; regenerate it with "
                         "`python3 tools/parity_report.py`.\n\n" % REPORT.name)
        sys.stderr.write("\n".join(diff) + "\n")
        return 1

    REPORT.write_text(report, encoding="utf-8")
    print("wrote %s" % REPORT.name)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
