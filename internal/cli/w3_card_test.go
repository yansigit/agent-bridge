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
	"reflect"
	"strings"
	"testing"

	"agent-bridge/internal/grokbot"
	"agent-bridge/internal/wire"
)

const (
	cardMerchantURLSentinel = "CARD_MERCHANT_URL_SENTINEL"
	cardContextSentinel     = "CARD_CONTEXT_SENTINEL"
)

func buildCLIRaiseCardFixture() []byte {
	var b []byte
	b = wire.AppendInt64Field(b, 1, 1)
	b = wire.AppendStringField(b, 2, "req-1")
	b = wire.AppendOptionalStringField(b, 3, "Acme")
	b = wire.AppendOptionalStringField(b, 4, "req-0")
	return b
}

func buildCLIPaymentMethodsFixture() []byte {
	var pm []byte
	pm = wire.AppendStringField(pm, 1, "pm_123")
	pm = wire.AppendStringField(pm, 2, "Visa ending 4242")
	pm = wire.AppendBoolField(pm, 3, true)
	pm = wire.AppendInt64Field(pm, 4, 1)
	pm = wire.AppendOptionalStringField(pm, 5, "visa")
	pm = wire.AppendOptionalStringField(pm, 6, "4242")
	pm = wire.AppendOptionalUint32Field(pm, 7, 12)
	pm = wire.AppendOptionalUint32Field(pm, 8, 2030)

	var b []byte
	b = wire.AppendInt64Field(b, 1, 1)
	b = wire.AppendBytesField(b, 2, pm)
	b = wire.AppendUint32Field(b, 3, 2)
	return b
}

func TestCLICardCommands(t *testing.T) {
	var raiseBody, listBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/" + grokbot.ServiceGrokBot + "/RaiseGrokBotVirtualCard":
			raiseBody = body
			_, _ = w.Write(buildCLIRaiseCardFixture())
		case "/" + grokbot.ServiceGrokBot + "/ListGrokBotStripeLinkPaymentMethods":
			listBody = body
			_, _ = w.Write(buildCLIPaymentMethodsFixture())
		default:
			t.Errorf("unexpected RPC path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	requestFile := filepath.Join(t.TempDir(), "raise.json")
	rawReq := `{"agent_id":"agent-1","amount_cents":12345,"currency":"usd","merchant_name":"Acme","merchant_url":"` + cardMerchantURLSentinel + `","context":"` + cardContextSentinel + `"}`
	if err := os.WriteFile(requestFile, []byte(rawReq), 0o600); err != nil {
		t.Fatalf("write request file: %v", err)
	}

	var wantRaiseReq []byte
	wantRaiseReq = wire.AppendStringField(wantRaiseReq, 1, "agent-1")
	wantRaiseReq = wire.AppendInt64Field(wantRaiseReq, 2, 12345)
	wantRaiseReq = wire.AppendStringField(wantRaiseReq, 3, "usd")
	wantRaiseReq = wire.AppendStringField(wantRaiseReq, 4, "Acme")
	wantRaiseReq = wire.AppendStringField(wantRaiseReq, 5, cardMerchantURLSentinel)
	wantRaiseReq = wire.AppendStringField(wantRaiseReq, 6, cardContextSentinel)

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	ctx := context.Background()

	// raise human
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"card", "raise", "--file", requestFile}, opts); code != 0 {
		t.Fatalf("card raise exited %d: %s", code, errBuf.String())
	}
	if !bytes.Equal(raiseBody, wantRaiseReq) {
		t.Fatalf("card raise request = %x, want %x", raiseBody, wantRaiseReq)
	}
	for _, want := range []string{"raised virtual card request", "request_id: req-1", "merchant_name: Acme", "outcome: 1"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("card raise output missing %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), cardMerchantURLSentinel) || strings.Contains(out.String(), cardContextSentinel) {
		t.Fatalf("card raise leaked request secret: %s", out.String())
	}

	// raise --json
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"card", "raise", "--file", requestFile, "--json"}, opts); code != 0 {
		t.Fatalf("card raise --json exited %d: %s", code, errBuf.String())
	}
	var raise map[string]any
	if err := json.Unmarshal(out.Bytes(), &raise); err != nil {
		t.Fatalf("decode raise json: %v\n%s", err, out.String())
	}
	if raise["request_id"] != "req-1" || raise["merchant_name"] != "Acme" {
		t.Fatalf("unexpected raise json: %#v", raise)
	}
	if strings.Contains(out.String(), cardMerchantURLSentinel) || strings.Contains(out.String(), cardContextSentinel) {
		t.Fatalf("card raise json leaked request secret: %s", out.String())
	}

	// payment-methods human
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"card", "payment-methods"}, opts); code != 0 {
		t.Fatalf("card payment-methods exited %d: %s", code, errBuf.String())
	}
	if !bytes.Equal(listBody, nil) {
		t.Fatalf("card payment-methods request = %x, want empty", listBody)
	}
	for _, want := range []string{"outcome: 1", "unavailable_count: 2", "payment_methods[0].id: pm_123", "payment_methods[0].brand: visa", "payment_methods[0].last4: 4242"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("payment-methods output missing %q:\n%s", want, out.String())
		}
	}

	// payment-methods --json
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"card", "payment-methods", "--json"}, opts); code != 0 {
		t.Fatalf("card payment-methods --json exited %d: %s", code, errBuf.String())
	}
	var list map[string]any
	if err := json.Unmarshal(out.Bytes(), &list); err != nil {
		t.Fatalf("decode payment-methods json: %v\n%s", err, out.String())
	}
	methods, _ := list["payment_methods"].([]any)
	if len(methods) != 1 {
		t.Fatalf("unexpected payment methods: %#v", list)
	}
	pm, _ := methods[0].(map[string]any)
	if pm["last4"] != "4242" || pm["brand"] != "visa" || pm["is_default"] != true {
		t.Fatalf("unexpected payment method: %#v", pm)
	}
}

func TestCLICardRedaction(t *testing.T) {
	m := Message{
		"card_number":   "4111111111111111",
		"number":        "4111111111111111",
		"cvc":           "123",
		"cvv":           "456",
		"token":         "TOKEN_SENTINEL",
		"secret":        "SECRET_SENTINEL",
		"client_secret": "CLIENT_SECRET_SENTINEL",
		"url":           "https://pay.example/?token=URL_SENTINEL",
		"pan":           "PAN_SENTINEL",
		"last4":         "4242",
		"brand":         "visa",
		"exp_month":     uint32(12),
		"exp_year":      uint32(2030),
		"id":            "pm_123",
		"status":        "ok",
		"nested": map[string]any{
			"token": "NESTED_TOKEN_SENTINEL",
			"last4": "9999",
		},
		"list": []any{
			map[string]any{"cvc": "LIST_CVC_SENTINEL"},
		},
	}

	redacted := redactCardMessage(m, false)
	for _, key := range []string{"card_number", "number", "cvc", "cvv", "token", "secret", "client_secret", "url", "pan"} {
		if redacted[key] != cardRedactedSecret {
			t.Fatalf("%s not redacted: %#v", key, redacted[key])
		}
	}
	nested, _ := redacted["nested"].(map[string]any)
	if nested["token"] != cardRedactedSecret || nested["last4"] != "9999" {
		t.Fatalf("nested redaction mismatch: %#v", nested)
	}
	list, _ := redacted["list"].([]any)
	item, _ := list[0].(map[string]any)
	if item["cvc"] != cardRedactedSecret {
		t.Fatalf("list redaction mismatch: %#v", item)
	}
	for _, key := range []string{"last4", "brand", "exp_month", "exp_year", "id", "status"} {
		if !reflect.DeepEqual(redacted[key], m[key]) {
			t.Fatalf("%s should stay visible: got %#v want %#v", key, redacted[key], m[key])
		}
	}

	shown := redactCardMessage(m, true)
	if !reflect.DeepEqual(shown, m) {
		t.Fatalf("--show-secrets should reveal everything\n got: %#v\nwant: %#v", shown, m)
	}
}

func TestCLICardUsageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected RPC call on usage error: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	cases := [][]string{
		{"card"},
		{"card", "bogus"},
		{"card", "raise"},
		{"card", "payment-methods", "extra"},
	}
	for _, args := range cases {
		out.Reset()
		errBuf.Reset()
		if code := Run(context.Background(), args, opts); code != 2 {
			t.Fatalf("%v exited %d, want 2 (stderr: %s)", args, code, errBuf.String())
		}
		if errBuf.Len() == 0 {
			t.Fatalf("%v produced no stderr", args)
		}
	}
}

func TestCLICardRPCError(t *testing.T) {
	requestFile := filepath.Join(t.TempDir(), "raise.json")
	if err := os.WriteFile(requestFile, []byte(`{"agent_id":"agent-1"}`), 0o600); err != nil {
		t.Fatalf("write request file: %v", err)
	}

	var failMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failMethod != "" && r.URL.Path == "/"+grokbot.ServiceGrokBot+"/"+failMethod {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
			return
		}
		t.Errorf("unexpected RPC path: %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	var out, errBuf bytes.Buffer
	opts := Options{Client: newTestCLIClient(srv), Stdout: &out, Stderr: &errBuf}
	cases := []struct {
		args   []string
		method string
	}{
		{[]string{"card", "raise", "--file", requestFile}, "RaiseGrokBotVirtualCard"},
		{[]string{"card", "payment-methods"}, "ListGrokBotStripeLinkPaymentMethods"},
	}
	for _, tc := range cases {
		out.Reset()
		errBuf.Reset()
		failMethod = tc.method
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
		if !strings.Contains(errStr, grokbot.ServiceGrokBot+"/"+tc.method) {
			t.Fatalf("%v stderr missing RPC name %q: %q", tc.args, tc.method, errStr)
		}
	}
	failMethod = ""
}
