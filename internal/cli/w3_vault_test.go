package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-bridge/internal/grokbot"
	"agent-bridge/internal/wire"
)

func buildCLIFormVaultEntry(entryID, kind, label, extraKey, value, originHost string, created, lastUsed int64) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, entryID)
	b = wire.AppendStringField(b, 2, kind)
	b = wire.AppendStringField(b, 3, label)
	b = wire.AppendOptionalStringField(b, 4, extraKey)
	b = wire.AppendStringField(b, 5, value)
	b = wire.AppendInt64Field(b, 6, created)
	b = wire.AppendInt64Field(b, 7, lastUsed)
	b = wire.AppendOptionalStringField(b, 8, originHost)
	return b
}

func buildCLIFormVaultKey(extraKey, originHost string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, extraKey)
	b = wire.AppendOptionalStringField(b, 2, originHost)
	return b
}

func TestCLIVaultCommands(t *testing.T) {
	const cardSentinel = "4111-SENTINEL"
	const pinSentinel = "9999-PIN-SENTINEL"
	const upsertSentinel = "UPSERT-SENTINEL"

	var sessionsCalls int
	var failMethod string
	var submitRefusal bool
	var dismissRefusal bool

	var gotSubmit struct {
		agent, entry, session string
		platform              int32
		values                map[string]string
	}
	var gotDismiss struct {
		agent, entry, session string
		mode, platform        int32
	}
	var gotDelete string
	var gotUpsert struct{ entryID, value string }

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if failMethod != "" && r.URL.Path == "/"+grokbot.ServiceGrokBot+"/"+failMethod {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
			return
		}
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgents":
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestAgent("id-1", "agent-1", "alpha")))
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotAgentSessions":
			sessionsCalls++
			_, _ = w.Write(wire.AppendBytesField(nil, 1, encodeTestSession("agent-1", "sess-main", grokbot.SessionKindMain)))
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotUserFormVaultEntries":
			resp := wire.AppendBytesField(nil, 1, buildCLIFormVaultEntry("entry-1", "card", "Visa", "vault.card", cardSentinel, "example.com", 1700000000000, 1700000001000))
			resp = wire.AppendBytesField(resp, 1, buildCLIFormVaultEntry("entry-2", "pin", "ATM", "vault.pin", pinSentinel, "example.org", 1700000002000, 1700000003000))
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotUserFormVaultKeys":
			resp := wire.AppendBytesField(nil, 1, buildCLIFormVaultKey("vault.card", "example.com"))
			resp = wire.AppendBytesField(resp, 1, buildCLIFormVaultKey("vault.pin", "example.org"))
			_, _ = w.Write(resp)
		case "/" + grokbot.ServiceGrokBot + "/UpsertGrokBotUserFormVaultEntry":
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					_ = wire.Decode(f.Bytes, func(e wire.Field) error {
						switch e.Num {
						case 1:
							gotUpsert.entryID = string(e.Bytes)
						case 5:
							gotUpsert.value = string(e.Bytes)
						}
						return nil
					})
				}
				return nil
			})
			_, _ = w.Write(nil)
		case "/" + grokbot.ServiceGrokBot + "/DeleteGrokBotUserFormVaultEntry":
			_ = wire.Decode(body, func(f wire.Field) error {
				if f.Num == 1 {
					gotDelete = string(f.Bytes)
				}
				return nil
			})
			_, _ = w.Write(nil)
		case "/" + grokbot.ServiceGrokBot + "/SubmitGrokBotUserForm":
			gotSubmit.values = make(map[string]string)
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotSubmit.agent = string(f.Bytes)
				case 2:
					gotSubmit.entry = string(f.Bytes)
				case 3:
					var k, v string
					_ = wire.Decode(f.Bytes, func(e wire.Field) error {
						switch e.Num {
						case 1:
							k = string(e.Bytes)
						case 2:
							v = string(e.Bytes)
						}
						return nil
					})
					gotSubmit.values[k] = v
				case 4:
					gotSubmit.session = string(f.Bytes)
				case 5:
					gotSubmit.platform = int32(f.Varint)
				}
				return nil
			})
			if submitRefusal {
				refusal := wire.AppendStringField(nil, 1, "RATE_LIMITED")
				refusal = wire.AppendStringField(refusal, 2, "slow down")
				resp := wire.AppendBoolField(nil, 1, false)
				resp = wire.AppendBytesField(resp, 2, refusal)
				_, _ = w.Write(resp)
				return
			}
			_, _ = w.Write(wire.AppendBoolField(nil, 1, true))
		case "/" + grokbot.ServiceGrokBot + "/DismissGrokBotUserForm":
			_ = wire.Decode(body, func(f wire.Field) error {
				switch f.Num {
				case 1:
					gotDismiss.agent = string(f.Bytes)
				case 2:
					gotDismiss.entry = string(f.Bytes)
				case 3:
					gotDismiss.mode = int32(f.Varint)
				case 4:
					gotDismiss.session = string(f.Bytes)
				case 5:
					gotDismiss.platform = int32(f.Varint)
				}
				return nil
			})
			if dismissRefusal {
				refusal := wire.AppendStringField(nil, 1, "EXPIRED")
				refusal = wire.AppendStringField(refusal, 2, "entry expired")
				resp := wire.AppendBoolField(nil, 1, false)
				resp = wire.AppendBytesField(resp, 2, refusal)
				_, _ = w.Write(resp)
				return
			}
			_, _ = w.Write(wire.AppendBoolField(nil, 1, true))
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()

	// 1. keys: human output lists key names.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"vault", "keys"}, opts); code != 0 {
		t.Fatalf("vault keys exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "vault.card") || !strings.Contains(out.String(), "vault.pin") {
		t.Fatalf("unexpected keys output:\n%s", out.String())
	}

	// 2. keys --json is the decoded map.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"vault", "keys", "--json"}, opts); code != 0 {
		t.Fatalf("vault keys --json exited %d: %s", code, errBuf.String())
	}
	var keysRes map[string]any
	if err := json.Unmarshal(out.Bytes(), &keysRes); err != nil {
		t.Fatalf("keys json: %v\n%s", err, out.String())
	}
	if _, ok := keysRes["keys"].([]any); !ok {
		t.Fatalf("keys json missing keys list: %s", out.String())
	}

	// 3. list: human output redacts values but keeps metadata.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"vault", "list"}, opts); code != 0 {
		t.Fatalf("vault list exited %d: %s", code, errBuf.String())
	}
	human := out.String()
	if !strings.Contains(human, "entry-1") || !strings.Contains(human, "Visa") || !strings.Contains(human, "<redacted>") {
		t.Fatalf("unexpected list output:\n%s", human)
	}
	if strings.Contains(human, cardSentinel) || strings.Contains(human, pinSentinel) {
		t.Fatalf("vault values leaked in human output:\n%s", human)
	}

	// 4. list --json redacts values by default.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"vault", "list", "--json"}, opts); code != 0 {
		t.Fatalf("vault list --json exited %d: %s", code, errBuf.String())
	}
	jsonOut := out.String()
	if strings.Contains(jsonOut, cardSentinel) || strings.Contains(jsonOut, pinSentinel) {
		t.Fatalf("vault values leaked in json output:\n%s", jsonOut)
	}
	var listRes map[string]any
	if err := json.Unmarshal(out.Bytes(), &listRes); err != nil {
		t.Fatalf("list json: %v\n%s", err, jsonOut)
	}
	entries, _ := listRes["entries"].([]any)
	if len(entries) != 2 {
		t.Fatalf("unexpected list json entries: %s", jsonOut)
	}
	first, _ := entries[0].(map[string]any)
	if first["value"] != "<redacted>" || first["entry_id"] != "entry-1" {
		t.Fatalf("unexpected redacted entry: %#v", first)
	}

	// 5. list --show-values reveals values when explicitly requested.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"vault", "list", "--show-values", "--json"}, opts); code != 0 {
		t.Fatalf("vault list --show-values exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), cardSentinel) || !strings.Contains(out.String(), pinSentinel) {
		t.Fatalf("--show-values did not reveal values:\n%s", out.String())
	}

	// 6. upsert via --file: request entry is encoded and the value is not echoed.
	out.Reset()
	errBuf.Reset()
	upsertFile := filepath.Join(t.TempDir(), "entry.json")
	upsertJSON := `{"entry":{"entry_id":"entry-9","kind":"card","label":"Test","value":"` + upsertSentinel + `","created_at_ms":1700000000000}}`
	if err := os.WriteFile(upsertFile, []byte(upsertJSON), 0o600); err != nil {
		t.Fatalf("write upsert file: %v", err)
	}
	if code := Run(ctx, []string{"vault", "upsert", "--file", upsertFile}, opts); code != 0 {
		t.Fatalf("vault upsert exited %d: %s", code, errBuf.String())
	}
	if gotUpsert.entryID != "entry-9" || gotUpsert.value != upsertSentinel {
		t.Fatalf("unexpected upsert request: %+v", gotUpsert)
	}
	if !strings.Contains(out.String(), "upserted form vault entry") {
		t.Fatalf("unexpected upsert output:\n%s", out.String())
	}
	if strings.Contains(out.String(), upsertSentinel) || strings.Contains(errBuf.String(), upsertSentinel) {
		t.Fatalf("upsert secret leaked: out=%q err=%q", out.String(), errBuf.String())
	}

	// 7. upsert via --stdin.
	out.Reset()
	errBuf.Reset()
	gotUpsert = struct{ entryID, value string }{}
	opts.Stdin = strings.NewReader(`{"entry":{"entry_id":"entry-10","kind":"pin","label":"Stdin","value":"stdin-secret"}}`)
	if code := Run(ctx, []string{"vault", "upsert", "--stdin"}, opts); code != 0 {
		t.Fatalf("vault upsert --stdin exited %d: %s", code, errBuf.String())
	}
	if gotUpsert.entryID != "entry-10" || gotUpsert.value != "stdin-secret" {
		t.Fatalf("unexpected stdin upsert request: %+v", gotUpsert)
	}
	opts.Stdin = nil

	// 8. delete requires --yes; usage error exits 2.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"vault", "delete", "entry-1"}, opts); code != 2 {
		t.Fatalf("delete without --yes exited %d, want 2", code)
	}
	if !strings.Contains(errBuf.String(), "--yes") {
		t.Fatalf("delete usage error should mention --yes:\n%s", errBuf.String())
	}

	// 9. delete with --yes sends the entry id.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"vault", "delete", "entry-1", "--yes"}, opts); code != 0 {
		t.Fatalf("vault delete exited %d: %s", code, errBuf.String())
	}
	if gotDelete != "entry-1" {
		t.Fatalf("unexpected delete request: %q", gotDelete)
	}
	if !strings.Contains(out.String(), "deleted form vault entry entry-1") {
		t.Fatalf("unexpected delete output:\n%s", out.String())
	}

	// 10. form submit resolves session, sends values map, and hides secrets.
	out.Reset()
	errBuf.Reset()
	valuesFile := filepath.Join(t.TempDir(), "values.json")
	valuesJSON := `{"pin":"1234","card":"` + cardSentinel + `"}`
	if err := os.WriteFile(valuesFile, []byte(valuesJSON), 0o600); err != nil {
		t.Fatalf("write values file: %v", err)
	}
	if code := Run(ctx, []string{"vault", "form", "submit", "alpha", "entry-1", "--file", valuesFile}, opts); code != 0 {
		t.Fatalf("vault form submit exited %d: %s", code, errBuf.String())
	}
	if sessionsCalls != 1 {
		t.Fatalf("expected session auto-resolution once, got %d", sessionsCalls)
	}
	if gotSubmit.agent != "agent-1" || gotSubmit.entry != "entry-1" || gotSubmit.session != "sess-main" {
		t.Fatalf("unexpected submit request: %+v", gotSubmit)
	}
	if gotSubmit.values["card"] != cardSentinel || gotSubmit.values["pin"] != "1234" {
		t.Fatalf("unexpected submit values: %+v", gotSubmit.values)
	}
	if !strings.Contains(out.String(), "form submitted") {
		t.Fatalf("unexpected submit output:\n%s", out.String())
	}
	if strings.Contains(out.String(), cardSentinel) || strings.Contains(errBuf.String(), cardSentinel) {
		t.Fatalf("submit secret leaked: out=%q err=%q", out.String(), errBuf.String())
	}

	// 11. form submit with explicit session and platform, --json ack.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"vault", "form", "submit", "alpha", "entry-2", "--file", valuesFile, "--session", "sess-explicit", "--platform", "ios", "--json"}, opts); code != 0 {
		t.Fatalf("vault form submit --session exited %d: %s", code, errBuf.String())
	}
	if sessionsCalls != 1 {
		t.Fatalf("explicit --session should not call ListGrokBotAgentSessions again, got %d", sessionsCalls)
	}
	if gotSubmit.session != "sess-explicit" || gotSubmit.platform != 2 || gotSubmit.entry != "entry-2" {
		t.Fatalf("unexpected submit request: %+v", gotSubmit)
	}
	var ack map[string]any
	if err := json.Unmarshal(out.Bytes(), &ack); err != nil {
		t.Fatalf("submit json: %v\n%s", err, out.String())
	}
	if accepted, _ := ack["accepted"].(bool); !accepted {
		t.Fatalf("submit json missing accepted=true: %s", out.String())
	}
	if strings.Contains(out.String(), cardSentinel) {
		t.Fatalf("submit secret leaked in json:\n%s", out.String())
	}

	// 12. form submit refusal exits 1 and reports refused.
	out.Reset()
	errBuf.Reset()
	submitRefusal = true
	if code := Run(ctx, []string{"vault", "form", "submit", "alpha", "entry-3", "--file", valuesFile, "--session", "sess-explicit"}, opts); code != 1 {
		t.Fatalf("refused submit exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), "refused [RATE_LIMITED]: slow down") {
		t.Fatalf("unexpected submit refusal stderr:\n%s", errBuf.String())
	}
	if strings.Contains(out.String(), cardSentinel) || strings.Contains(errBuf.String(), cardSentinel) {
		t.Fatalf("submit secret leaked on refusal: out=%q err=%q", out.String(), errBuf.String())
	}
	submitRefusal = false

	// 13. form dismiss sends mode/platform and confirms.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"vault", "form", "dismiss", "alpha", "entry-4", "--session", "sess-explicit", "--mode", "escalated", "--platform", "android"}, opts); code != 0 {
		t.Fatalf("vault form dismiss exited %d: %s", code, errBuf.String())
	}
	if gotDismiss.agent != "agent-1" || gotDismiss.entry != "entry-4" || gotDismiss.session != "sess-explicit" || gotDismiss.mode != 2 || gotDismiss.platform != 3 {
		t.Fatalf("unexpected dismiss request: %+v", gotDismiss)
	}
	if !strings.Contains(out.String(), "form dismissed") {
		t.Fatalf("unexpected dismiss output:\n%s", out.String())
	}

	// 14. form dismiss refusal exits 1.
	out.Reset()
	errBuf.Reset()
	dismissRefusal = true
	if code := Run(ctx, []string{"vault", "form", "dismiss", "alpha", "entry-5", "--session", "sess-explicit"}, opts); code != 1 {
		t.Fatalf("refused dismiss exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), "refused [EXPIRED]: entry expired") {
		t.Fatalf("unexpected dismiss refusal stderr:\n%s", errBuf.String())
	}
	dismissRefusal = false

	// 15. usage errors exit 2.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"vault"}, opts); code != 2 {
		t.Fatalf("vault with no subcommand exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"vault", "form"}, opts); code != 2 {
		t.Fatalf("vault form with no subcommand exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"vault", "form", "submit", "alpha", "entry-6"}, opts); code != 2 {
		t.Fatalf("submit with no values source exited %d, want 2", code)
	}
	if code := Run(ctx, []string{"vault", "form", "dismiss"}, opts); code != 2 {
		t.Fatalf("dismiss with no args exited %d, want 2", code)
	}

	// 16. RPC error exits 1 with the fully-qualified RPC name on stderr.
	out.Reset()
	errBuf.Reset()
	failMethod = "ListGrokBotUserFormVaultEntries"
	if code := Run(ctx, []string{"vault", "list"}, opts); code != 1 {
		t.Fatalf("rpc failure exited %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), grokbot.ServiceGrokBot+"/ListGrokBotUserFormVaultEntries") {
		t.Fatalf("rpc name missing from stderr:\n%s", errBuf.String())
	}
	failMethod = ""
}
