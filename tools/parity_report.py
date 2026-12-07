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

# Wave 4 owner decision (ref t27u): these RPCs stay deferred. They are not
# excluded (they are still plausible later work), but they must not be built
# without a new explicit owner decision.
OWNER_DECISION = {
    "GrokBotService": {
        "GetSandBoxUpgradeSchedule",
        "ScheduleSandBoxUpgrade",
        "CancelSandBoxUpgrade",
        "RescheduleSandBoxUpgrade",
        "WatchSandBoxMigration",
        "CompleteSandBoxStoreMultipartWrites",
        "AbortSandBoxStoreMultipartWrites",
        "ListSandSetupManifests",
        "ListTeamSandSetupManifests",
        "MintSandVoiceCallSecret",
        "EnsureGrokBotBoxHarnessMigrationPass",
        "EndGrokBotBoxHandoff",
        "SetGrokBotAgentClientState",
        "GetGrokBotAgentPluginFile",
        "UpdateGrokBotAgentMarketplace",
        "WatchGrokBotUserComputerRequests",
    },
    "DashboardService": {
        "RegisterSandMachine",
        "CancelSandTrial",
        "ClientAction",
        "UpdateSandMachineLocalToolPermission",
    },
}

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

DEFERRED_OWNER_REASON = (
    "Owner decision (Wave 4): stays deferred; do not build without a new "
    "decision."
)

DEFERRED_OTHER_REASON = (
    "Not in any wave brief (not listed in the Wave 4 owner decision); no code "
    "written; needs an owner decision."
)

LOCAL_TOOL_PERMISSION_EXTRA = (
    "It sets a local-tool permission and is arguably the same class as "
    "local-tool-permission resolution."
)

CATEGORY_ORDER = ["approval-resolution", "host-internal", "team-admin", "admin"]

SCHEMA_NAME_RE = re.compile(r'Name\s*:\s*"[^"]*"')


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
        # A schema table's Name field is a quoted proto message name, not an
        # RPC string literal. Ignore those so e.g. Name: "ClientAction" does
        # not mark the DashboardService/ClientAction RPC as implemented.
        text = SCHEMA_NAME_RE.sub("", text)
        if needle in text:
            files.append(path.relative_to(ROOT).as_posix())
    return sorted(files)


def classify(service, rpc_name, implemented_files):
    """Return (status, category, detail).

    Explicit exclusion lists win over everything. Then the Wave 4 owner
    decision. Then implementation detection, the generic Admin rule, and
    finally deferral.
    """
    if rpc_name in APPROVAL_RESOLUTION:
        return "excluded", "approval-resolution", REASONS["approval-resolution"]
    if rpc_name in HOST_INTERNAL or rpc_name.endswith("Internal"):
        return "excluded", "host-internal", REASONS["host-internal"]
    if rpc_name in TEAM_ADMIN:
        return "excluded", "team-admin", REASONS["team-admin"]
    if rpc_name in OWNER_DECISION.get(service, set()):
        detail = DEFERRED_OWNER_REASON
        if rpc_name == LOCAL_TOOL_PERMISSION_EXCEPTION:
            detail = detail + " " + LOCAL_TOOL_PERMISSION_EXTRA
        return "deferred: owner decision", None, detail
    if implemented_files:
        return "implemented", None, ", ".join(implemented_files)
    if rpc_name.startswith("Admin"):
        return "excluded", "admin", REASONS["admin"]
    return "deferred: other", None, DEFERRED_OTHER_REASON


def validate_owner_decision():
    """Assert every owner-decision RPC exists in the proto and is unimplemented."""
    service_info = {
        service: (proto_name, package_dir)
        for service, proto_name, package_dir in SERVICES
    }
    ok = True
    for service, names in OWNER_DECISION.items():
        proto_name, package_dir = service_info[service]
        proto_names = {
            name for name, _request, _response, _stream in parse_proto(PROTO_DIR / proto_name)
        }
        sources = go_source_files(package_dir)
        for name in sorted(names):
            if name not in proto_names:
                sys.stderr.write(
                    "error: owner-decision RPC %s not found in %s\n"
                    % (name, proto_name)
                )
                ok = False
            files = find_implemented_files(name, sources)
            if files:
                sys.stderr.write(
                    "error: owner-decision RPC %s is implemented in %s\n"
                    % (name, ", ".join(files))
                )
                ok = False
    return ok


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
    counts = {
        "implemented": 0,
        "deferred: owner decision": 0,
        "deferred: other": 0,
    }
    for category in CATEGORY_ORDER:
        counts["excluded:" + category] = 0
    for row in rows:
        if row["status"] == "excluded":
            counts["excluded:" + row["category"]] += 1
        else:
            counts[row["status"]] += 1
    counts["excluded"] = sum(counts["excluded:" + c] for c in CATEGORY_ORDER)
    counts["deferred"] = (
        counts["deferred: owner decision"] + counts["deferred: other"]
    )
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
        "corresponding `internal/grokbot` or `internal/dashboard` package; "
        "`wire.Schema` `Name:` message-name literals are ignored."
    )
    lines.append("")

    counts_by_service = {service: count_status(rows[service]) for service in rows}
    overall = {
        "implemented": 0,
        "deferred: owner decision": 0,
        "deferred: other": 0,
        "deferred": 0,
        "excluded": 0,
        "total": 0,
    }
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
        c = counts_by_service[service]
        if c["total"] != expected_totals[service]:
            sys.stderr.write(
                "error: %s has %d RPC rows but %d rpc lines were parsed\n"
                % (service, c["total"], expected_totals[service])
            )
            return None
        if c["implemented"] + c["excluded"] + c["deferred"] != expected_totals[service]:
            sys.stderr.write(
                "error: %s implemented + excluded + deferred (%d) does not "
                "match %d rpc lines\n"
                % (
                    service,
                    c["implemented"] + c["excluded"] + c["deferred"],
                    expected_totals[service],
                )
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
        "Excluded total | Deferred: owner decision | Deferred: other | Total |"
    )
    separator = "|" + "---|" * 10
    lines.append("## Summary")
    lines.append("")
    lines.append(header)
    lines.append(separator)
    for service, _proto_name, _package_dir in SERVICES:
        c = counts_by_service[service]
        lines.append(
            "| %s | %d | %d | %d | %d | %d | %d | %d | %d | %d |"
            % (
                service,
                c["implemented"],
                c["excluded:approval-resolution"],
                c["excluded:host-internal"],
                c["excluded:team-admin"],
                c["excluded:admin"],
                c["excluded"],
                c["deferred: owner decision"],
                c["deferred: other"],
                c["total"],
            )
        )
    lines.append(
        "| **Overall** | %d | %d | %d | %d | %d | %d | %d | %d | %d |"
        % (
            overall["implemented"],
            overall["excluded:approval-resolution"],
            overall["excluded:host-internal"],
            overall["excluded:team-admin"],
            overall["excluded:admin"],
            overall["excluded"],
            overall["deferred: owner decision"],
            overall["deferred: other"],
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

    lines.append("## Deferred RPCs")
    lines.append("")
    lines.append("### deferred: owner decision")
    lines.append("")
    lines.append(DEFERRED_OWNER_REASON)
    lines.append("")
    for service, _proto_name, _package_dir in SERVICES:
        for row in rows[service]:
            if row["status"] == "deferred: owner decision":
                lines.append("- %s" % row["name"])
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
    lines.append("- Wave 4 decoded GetSandUsageStatus fields 9/12/13.")
    lines.append(
        "- Proto gaps carried as raw bytes (agent.v1.McpResult, "
        "agent.v1.McpToolDefinition, agent.v1.CustomModeDescriptor — not in "
        "spec/proto) and SandBoxDescriptor has only field 2 in spec/proto."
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
    if not validate_owner_decision():
        return 1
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
