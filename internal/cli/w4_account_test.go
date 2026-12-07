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

	"agent-bridge/internal/dashboard"
	"agent-bridge/internal/wire"
)

const cliSetHardLimitJSON = `{
  "team_id": 7,
  "hard_limit": 100,
  "no_usage_based_allowed": true,
  "hard_limit_per_user": 25,
  "preserve_hard_limit_per_user": true,
  "per_user_monthly_limit_dollars": 50,
  "clear_per_user_monthly_limit_dollars": true,
  "is_dynamic_team_limit": true,
  "clear_conflicting_policy": true,
  "auto_alerts_enabled": false,
  "per_user_first_party_models_additional_budget_dollars": 5,
  "clear_per_user_first_party_models_additional_budget_dollars": true,
  "per_user_first_party_models_additional_budget_unlimited": true,
  "clear_per_user_first_party_models_additional_budget_unlimited": true
}`

const cliSetHardLimitHex = "08071064180120192801303238014001480150005805600168017001"

func buildCLIUserPrivacyModeResponse() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 3)
	b = wire.AppendInt64Field(b, 2, 48)
	b = wire.AppendBoolField(b, 3, true)
	b = wire.AppendOptionalBoolField(b, 4, false)
	b = wire.AppendBoolField(b, 5, true)
	b = wire.AppendBoolField(b, 6, true)
	return b
}

func writeCLISetLimitFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "limit.json")
	if err := os.WriteFile(path, []byte(cliSetHardLimitJSON), 0o600); err != nil {
		t.Fatalf("write request file: %v", err)
	}
	return path
}

func TestCLIUsageSetLimit(t *testing.T) {
	var gotBody []byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/"+dashboard.ServiceDashboard+"/SetHardLimit" {
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(nil)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()
	path := writeCLISetLimitFile(t)

	// Without --yes: usage error and no RPC call.
	if code := Run(ctx, []string{"usage", "set-limit", "--file", path}, opts); code != 2 {
		t.Fatalf("set-limit without --yes exited %d, want 2 (stderr: %s)", code, errBuf.String())
	}
	if calls != 0 {
		t.Fatalf("set-limit without --yes made %d RPC calls, want 0", calls)
	}
	if !strings.Contains(errBuf.String(), "--yes") {
		t.Fatalf("set-limit without --yes stderr missing --yes: %q", errBuf.String())
	}

	// Human output from --file.
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"usage", "set-limit", "--file", path, "--yes"}, opts); code != 0 {
		t.Fatalf("set-limit exited %d: %s", code, errBuf.String())
	}
	if calls != 1 {
		t.Fatalf("set-limit calls = %d, want 1", calls)
	}
	if got := hexBytes(gotBody); got != cliSetHardLimitHex {
		t.Fatalf("set-limit body = %s, want %s", got, cliSetHardLimitHex)
	}
	if !strings.Contains(out.String(), "updated hard limit settings") {
		t.Fatalf("set-limit output = %q", out.String())
	}

	// JSON output from --stdin.
	out.Reset()
	errBuf.Reset()
	opts.Stdin = strings.NewReader(cliSetHardLimitJSON)
	if code := Run(ctx, []string{"usage", "set-limit", "--stdin", "--yes", "--json"}, opts); code != 0 {
		t.Fatalf("set-limit --stdin exited %d: %s", code, errBuf.String())
	}
	if calls != 2 {
		t.Fatalf("set-limit calls = %d, want 2", calls)
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode set-limit json: %v\n%s", err, out.String())
	}
	if len(res) != 0 {
		t.Fatalf("set-limit json = %#v, want empty object", res)
	}
	if strings.Contains(out.String(), "SECRET_TOKEN_SENTINEL") || strings.Contains(errBuf.String(), "SECRET_TOKEN_SENTINEL") {
		t.Fatalf("set-limit leaked token: out=%q err=%q", out.String(), errBuf.String())
	}

	// Choosing neither or both sources is a usage error.
	for _, args := range [][]string{
		{"usage", "set-limit", "--yes"},
		{"usage", "set-limit", "--file", path, "--stdin", "--yes"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}
}

func TestCLIUserSetName(t *testing.T) {
	var gotBody []byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/"+dashboard.ServiceDashboard+"/UpdateUserName" {
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(nil)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"user", "set-name", "--first", "Ada", "--last", "Lovelace"}, opts); code != 0 {
		t.Fatalf("user set-name exited %d: %s", code, errBuf.String())
	}
	want := []byte{0x0a, 0x03, 'A', 'd', 'a', 0x12, 0x08, 'L', 'o', 'v', 'e', 'l', 'a', 'c', 'e'}
	if string(gotBody) != string(want) {
		t.Fatalf("user set-name body = %x, want %x", gotBody, want)
	}
	if !strings.Contains(out.String(), "updated user name to Ada Lovelace") {
		t.Fatalf("user set-name output = %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"user", "set-name", "--first", "Grace", "--last", "Hopper", "--json"}, opts); code != 0 {
		t.Fatalf("user set-name --json exited %d: %s", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode set-name json: %v\n%s", err, out.String())
	}
	if res["updated"] != true || res["first_name"] != "Grace" || res["last_name"] != "Hopper" {
		t.Fatalf("unexpected set-name json: %#v", res)
	}
	if strings.Contains(out.String(), "SECRET_TOKEN_SENTINEL") || strings.Contains(errBuf.String(), "SECRET_TOKEN_SENTINEL") {
		t.Fatalf("user set-name leaked token: out=%q err=%q", out.String(), errBuf.String())
	}

	before := calls
	for _, args := range [][]string{
		{"user", "set-name"},
		{"user", "set-name", "--first", "Ada"},
		{"user", "set-name", "--last", "Lovelace"},
		{"user", "set-name", "--first", "", "--last", "Lovelace"},
		{"user", "set-name", "--first", "Ada", "--last", ""},
		{"user", "set-name", "--first", "Ada", "--last", "Lovelace", "extra"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}
	if calls != before {
		t.Fatalf("usage errors made %d extra RPC calls", calls-before)
	}
}

func TestCLIUserPrivacy(t *testing.T) {
	var gotBody []byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/"+dashboard.ServiceDashboard+"/GetUserPrivacyMode" {
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write(buildCLIUserPrivacyModeResponse())
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "SECRET_TOKEN_SENTINEL", &out, &errBuf)
	ctx := context.Background()

	if code := Run(ctx, []string{"user", "privacy", "--inferred", "no_storage", "--team-id", "7"}, opts); code != 0 {
		t.Fatalf("user privacy exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x08, 0x01, 0x10, 0x07}; string(gotBody) != string(want) {
		t.Fatalf("user privacy body = %x, want %x", gotBody, want)
	}
	for _, want := range []string{
		"privacy_mode: PRIVACY_MODE_USAGE_DATA_TRAINING_ALLOWED",
		"hours_remaining_in_grace_period: 48",
		"is_enforced_by_team: true",
		"is_not_migrated_to_server_source_of_truth: false",
		"partner_data_share: true",
		"has_acknowledged_grace_period_disclaimer: true",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("user privacy output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"user", "privacy", "--inferred", "usage_codebase_training_allowed"}, opts); code != 0 {
		t.Fatalf("user privacy enum name exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x08, 0x04}; string(gotBody) != string(want) {
		t.Fatalf("user privacy body = %x, want %x", gotBody, want)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"user", "privacy", "--inferred", "2", "--team-id", "9", "--json"}, opts); code != 0 {
		t.Fatalf("user privacy --json exited %d: %s", code, errBuf.String())
	}
	if want := []byte{0x08, 0x02, 0x10, 0x09}; string(gotBody) != string(want) {
		t.Fatalf("user privacy body = %x, want %x", gotBody, want)
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode user privacy json: %v\n%s", err, out.String())
	}
	if res["privacy_mode"].(float64) != 3 || res["hours_remaining_in_grace_period"].(float64) != 48 {
		t.Fatalf("unexpected user privacy json: %#v", res)
	}
	if strings.Contains(out.String(), "SECRET_TOKEN_SENTINEL") || strings.Contains(errBuf.String(), "SECRET_TOKEN_SENTINEL") {
		t.Fatalf("user privacy leaked token: out=%q err=%q", out.String(), errBuf.String())
	}

	before := calls
	for _, args := range [][]string{
		{"user", "privacy", "--inferred", "bogus"},
		{"user", "privacy", "--inferred", "5"},
		{"user", "privacy", "--inferred", "-1"},
		{"user", "privacy", "extra"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(ctx, args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
	}
	if calls != before {
		t.Fatalf("usage errors made %d extra RPC calls", calls-before)
	}
}

func TestCLIUserGroupUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected RPC call: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	for _, args := range [][]string{
		{"user"},
		{"user", "bogus"},
	} {
		errBuf.Reset()
		if code := Run(context.Background(), args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2", args, code)
		}
		if errBuf.Len() == 0 {
			t.Fatalf("%v produced no stderr", args)
		}
	}
}

func TestCLIUserAccountRPCErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := newTeamTestOptions(t, srv, "tok", &out, &errBuf)
	path := writeCLISetLimitFile(t)

	cases := []struct {
		args   []string
		method string
	}{
		{[]string{"usage", "set-limit", "--file", path, "--yes"}, "SetHardLimit"},
		{[]string{"user", "set-name", "--first", "Ada", "--last", "Lovelace"}, "UpdateUserName"},
		{[]string{"user", "privacy"}, "GetUserPrivacyMode"},
	}
	for _, tc := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), tc.args, opts); code != 1 {
			t.Fatalf("%v exited %d, want 1 (stderr: %s)", tc.args, code, errBuf.String())
		}
		if out.Len() != 0 {
			t.Fatalf("%v wrote stdout on RPC error: %q", tc.args, out.String())
		}
		errStr := errBuf.String()
		if !strings.HasPrefix(errStr, "error: ") {
			t.Fatalf("%v stderr should start with \"error: \": %q", tc.args, errStr)
		}
		if !strings.Contains(errStr, "aiserver.v1.DashboardService/"+tc.method) {
			t.Fatalf("%v stderr missing RPC name %q: %q", tc.args, tc.method, errStr)
		}
	}
}

func hexBytes(b []byte) string {
	const digits = "0123456789abcdef"
	var sb strings.Builder
	for _, c := range b {
		sb.WriteByte(digits[c>>4])
		sb.WriteByte(digits[c&0x0f])
	}
	return sb.String()
}
