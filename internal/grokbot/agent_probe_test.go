package grokbot

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"agent-bridge/internal/wire"
)

func TestProbeCreateMatrixAndWirePresence(t *testing.T) {
	type capturedCall struct {
		path   string
		fields map[uint32]wire.Field
	}
	var calls []capturedCall

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		fields := make(map[uint32]wire.Field)
		if err := wire.Decode(body, func(f wire.Field) error {
			if _, dup := fields[f.Num]; dup {
				t.Fatalf("duplicate wire field %d on path %s", f.Num, r.URL.Path)
			}
			fields[f.Num] = f
			return nil
		}); err != nil {
			t.Fatalf("decode wire body: %v", err)
		}
		calls = append(calls, capturedCall{path: r.URL.Path, fields: fields})

		name := string(fields[2].Bytes)
		agentID := string(fields[8].Bytes)

		switch len(calls) {
		case 1: // baseline -> 400 invalid_argument
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"invalid_argument","message":"missing required field"}`))
		case 8: // box-endpoint -> 500 without JSON connect code
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`internal server error`))
		case 10: // full-web -> 200 OK
			agentBytes := wire.AppendStringField(nil, 1, "row-web-10")
			agentBytes = wire.AppendStringField(agentBytes, 2, agentID)
			agentBytes = wire.AppendStringField(agentBytes, 3, name)
			agentBytes = wire.AppendStringField(agentBytes, 12, "created-web-uuid")
			agentBytes = wire.AppendStringField(agentBytes, 13, "temporal")
			resp := wire.AppendBytesField(nil, 1, agentBytes)
			resp = wire.AppendUint64Field(resp, 2, HarnessKindTemporal)
			_, _ = w.Write(resp)
		default:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"invalid_argument","message":"rejected"}`))
		}
	}))
	defer srv.Close()

	client := newTestClient(srv)
	var callbackVariants []string
	results, err := client.ProbeCreate(context.Background(), func(r CreateProbeResult) {
		callbackVariants = append(callbackVariants, r.Variant)
	})
	if err != nil {
		t.Fatalf("ProbeCreate: %v", err)
	}

	wantVariants := []string{
		"baseline",
		"no-harness",
		"origin-cli",
		"language-en",
		"kickstart-false",
		"kickstart-true",
		"intro-suppressed",
		"box-endpoint",
		"no-purpose",
		"full-web",
	}
	if len(results) != len(wantVariants) || len(calls) != len(wantVariants) || len(callbackVariants) != len(wantVariants) {
		t.Fatalf("counts mismatch: results=%d calls=%d callbacks=%d want=%d",
			len(results), len(calls), len(callbackVariants), len(wantVariants))
	}

	seenNames := make(map[string]bool)
	for i, wantName := range wantVariants {
		res := results[i]
		call := calls[i]
		if res.Variant != wantName || callbackVariants[i] != wantName {
			t.Fatalf("variant[%d] = %q / callback=%q, want %q", i, res.Variant, callbackVariants[i], wantName)
		}

		// Unique throwaway name: probe-<variant>-<6 random lowercase letters>.
		nameField, hasName := call.fields[2]
		if !hasName {
			t.Fatalf("%s: missing field 2 (name)", wantName)
		}
		gotName := string(nameField.Bytes)
		pat := regexp.MustCompile(`^probe-` + regexp.QuoteMeta(wantName) + `-[a-z]{6}$`)
		if !pat.MatchString(gotName) {
			t.Fatalf("%s: name %q does not match %s", wantName, gotName, pat)
		}
		if seenNames[gotName] {
			t.Fatalf("%s: duplicate generated name %q", wantName, gotName)
		}
		seenNames[gotName] = true
		if res.RequestName != gotName {
			t.Fatalf("%s: res.RequestName=%q != wire name %q", wantName, res.RequestName, gotName)
		}

		// legacy_agent_id (1) == agent_id (8) and non-empty.
		legacyID := string(call.fields[1].Bytes)
		agentID := string(call.fields[8].Bytes)
		if legacyID == "" || legacyID != agentID {
			t.Fatalf("%s: legacy_agent_id=%q agent_id=%q", wantName, legacyID, agentID)
		}

		// Empty description/title/avatar fields must remain omitted.
		for _, omitted := range []uint32{3, 4, 5, 6, 7} {
			if _, ok := call.fields[omitted]; ok {
				t.Fatalf("%s: unexpected wire field %d present", wantName, omitted)
			}
		}

		// Endpoint + harness assertions.
		wantPath := "/" + ServiceGrokBot + "/" + MethodCreateTemporalAgent
		if wantName == "box-endpoint" {
			wantPath = "/" + ServiceGrokBot + "/" + MethodCreateAgent
		}
		if call.path != wantPath {
			t.Fatalf("%s: RPC path = %q, want %q", wantName, call.path, wantPath)
		}

		harnessField, hasHarness := call.fields[9]
		switch wantName {
		case "no-harness":
			if hasHarness {
				t.Fatalf("no-harness: expected field 9 omitted, got %d", harnessField.Varint)
			}
		case "box-endpoint":
			if !hasHarness || harnessField.WireType != wire.TypeVarint || harnessField.Varint != HarnessKindBox || HarnessKindBox != 1 {
				t.Fatalf("box-endpoint: harness field 9 present=%v val=%d, want %d", hasHarness, harnessField.Varint, HarnessKindBox)
			}
		default:
			if !hasHarness || harnessField.WireType != wire.TypeVarint || harnessField.Varint != HarnessKindTemporal || HarnessKindTemporal != 2 {
				t.Fatalf("%s: harness field 9 present=%v val=%d, want %d", wantName, hasHarness, harnessField.Varint, HarnessKindTemporal)
			}
		}

		// Field 10: optional bool kickstart_requested.
		ksField, hasKS := call.fields[10]
		switch wantName {
		case "kickstart-false":
			if !hasKS || ksField.WireType != wire.TypeVarint || ksField.Varint != 0 {
				t.Fatalf("kickstart-false: field 10 present=%v val=%d, want present=true val=0", hasKS, ksField.Varint)
			}
		case "kickstart-true", "full-web":
			if !hasKS || ksField.WireType != wire.TypeVarint || ksField.Varint != 1 {
				t.Fatalf("%s: field 10 present=%v val=%d, want present=true val=1", wantName, hasKS, ksField.Varint)
			}
		default:
			if hasKS {
				t.Fatalf("%s: expected field 10 omitted, got val=%d", wantName, ksField.Varint)
			}
		}

		// Field 11: optional bool introduction_suppressed.
		introField, hasIntro := call.fields[11]
		switch wantName {
		case "intro-suppressed":
			if !hasIntro || introField.WireType != wire.TypeVarint || introField.Varint != 1 {
				t.Fatalf("intro-suppressed: field 11 present=%v val=%d, want present=true val=1", hasIntro, introField.Varint)
			}
		case "full-web":
			if !hasIntro || introField.WireType != wire.TypeVarint || introField.Varint != 0 {
				t.Fatalf("full-web: field 11 present=%v val=%d, want present=true val=0", hasIntro, introField.Varint)
			}
		default:
			if hasIntro {
				t.Fatalf("%s: expected field 11 omitted, got val=%d", wantName, introField.Varint)
			}
		}

		// Field 12: optional string purpose.
		purposeField, hasPurpose := call.fields[12]
		if wantName == "no-purpose" {
			if hasPurpose {
				t.Fatalf("no-purpose: expected field 12 omitted, got %q", purposeField.Bytes)
			}
		} else {
			if !hasPurpose || purposeField.WireType != wire.TypeBytes || string(purposeField.Bytes) != "probe" {
				t.Fatalf("%s: field 12 present=%v val=%q, want \"probe\"", wantName, hasPurpose, purposeField.Bytes)
			}
		}

		// Field 13: optional string origin.
		originField, hasOrigin := call.fields[13]
		switch wantName {
		case "origin-cli":
			if !hasOrigin || originField.WireType != wire.TypeBytes || string(originField.Bytes) != "cli" {
				t.Fatalf("origin-cli: field 13 present=%v val=%q, want \"cli\"", hasOrigin, originField.Bytes)
			}
		case "full-web":
			if !hasOrigin || originField.WireType != wire.TypeBytes || string(originField.Bytes) != "web" {
				t.Fatalf("full-web: field 13 present=%v val=%q, want \"web\"", hasOrigin, originField.Bytes)
			}
		default:
			if hasOrigin {
				t.Fatalf("%s: expected field 13 omitted, got %q", wantName, originField.Bytes)
			}
		}

		// Field 14: optional string language.
		langField, hasLang := call.fields[14]
		switch wantName {
		case "language-en", "full-web":
			if !hasLang || langField.WireType != wire.TypeBytes || string(langField.Bytes) != "en" {
				t.Fatalf("%s: field 14 present=%v val=%q, want \"en\"", wantName, hasLang, langField.Bytes)
			}
		default:
			if hasLang {
				t.Fatalf("%s: expected field 14 omitted, got %q", wantName, langField.Bytes)
			}
		}
	}

	// Verify captured HTTP status, Connect code, and created agent_id.
	if results[0].StatusCode != http.StatusBadRequest || results[0].ConnectCode != "invalid_argument" || results[0].AgentID != "" {
		t.Fatalf("baseline result = %+v", results[0])
	}
	if results[7].StatusCode != http.StatusInternalServerError || results[7].ConnectCode != "" || results[7].AgentID != "" {
		t.Fatalf("box-endpoint result = %+v", results[7])
	}
	if results[9].StatusCode != http.StatusOK || results[9].ConnectCode != "ok" || results[9].AgentID != "created-web-uuid" {
		t.Fatalf("full-web result = %+v", results[9])
	}
}
