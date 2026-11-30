package grokbot

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"

	"agent-bridge/internal/auth"
	"agent-bridge/internal/connect"
)

// CreateProbeVariant defines a single request configuration in the create-probe matrix.
type CreateProbeVariant struct {
	Name                   string
	Method                 string
	Harness                uint64
	Purpose                *string
	Origin                 *string
	Language               *string
	KickstartRequested     *bool
	IntroductionSuppressed *bool
}

// CreateProbeResult captures the outcome of probing a single CreateGrokBot* variant.
type CreateProbeResult struct {
	Variant     string `json:"variant"`
	Method      string `json:"method"`
	RequestName string `json:"request_name"`
	StatusCode  int    `json:"status_code,omitempty"`
	ConnectCode string `json:"connect_code,omitempty"`
	AgentID     string `json:"agent_id,omitempty"`
	Error       string `json:"error,omitempty"`
}

func probeStrPtr(s string) *string { return &s }
func probeBoolPtr(b bool) *bool    { return &b }

// CreateProbeVariants returns the ordered matrix of CreateGrokBot* request variants.
// All variants use description "" and purpose "probe" unless stated otherwise.
func CreateProbeVariants() []CreateProbeVariant {
	return []CreateProbeVariant{
		{
			Name:    "baseline",
			Method:  MethodCreateTemporalAgent,
			Harness: HarnessKindTemporal,
			Purpose: probeStrPtr("probe"),
		},
		{
			Name:    "no-harness",
			Method:  MethodCreateTemporalAgent,
			Harness: HarnessKindUnspecified,
			Purpose: probeStrPtr("probe"),
		},
		{
			Name:    "origin-cli",
			Method:  MethodCreateTemporalAgent,
			Harness: HarnessKindTemporal,
			Purpose: probeStrPtr("probe"),
			Origin:  probeStrPtr("cli"),
		},
		{
			Name:     "language-en",
			Method:   MethodCreateTemporalAgent,
			Harness:  HarnessKindTemporal,
			Purpose:  probeStrPtr("probe"),
			Language: probeStrPtr("en"),
		},
		{
			Name:               "kickstart-false",
			Method:             MethodCreateTemporalAgent,
			Harness:            HarnessKindTemporal,
			Purpose:            probeStrPtr("probe"),
			KickstartRequested: probeBoolPtr(false),
		},
		{
			Name:               "kickstart-true",
			Method:             MethodCreateTemporalAgent,
			Harness:            HarnessKindTemporal,
			Purpose:            probeStrPtr("probe"),
			KickstartRequested: probeBoolPtr(true),
		},
		{
			Name:                   "intro-suppressed",
			Method:                 MethodCreateTemporalAgent,
			Harness:                HarnessKindTemporal,
			Purpose:                probeStrPtr("probe"),
			IntroductionSuppressed: probeBoolPtr(true),
		},
		{
			Name:    "box-endpoint",
			Method:  MethodCreateAgent,
			Harness: HarnessKindBox,
			Purpose: probeStrPtr("probe"),
		},
		{
			Name:    "no-purpose",
			Method:  MethodCreateTemporalAgent,
			Harness: HarnessKindTemporal,
		},
		{
			Name:                   "full-web",
			Method:                 MethodCreateTemporalAgent,
			Harness:                HarnessKindTemporal,
			Purpose:                probeStrPtr("probe"),
			Origin:                 probeStrPtr("web"),
			Language:               probeStrPtr("en"),
			KickstartRequested:     probeBoolPtr(true),
			IntroductionSuppressed: probeBoolPtr(false),
		},
	}
}

// ProbeAgentName generates a unique throwaway name in the form
// probe-<variant>-<6 random lowercase letters>.
func ProbeAgentName(variant string) (string, error) {
	suffix, err := randomLowerLetters(6)
	if err != nil {
		return "", err
	}
	return "probe-" + variant + "-" + suffix, nil
}

func randomLowerLetters(n int) (string, error) {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	out := make([]byte, 0, n)
	var buf [16]byte
	for len(out) < n {
		if _, err := rand.Read(buf[:]); err != nil {
			return "", fmt.Errorf("generate random suffix: %w", err)
		}
		for _, b := range buf {
			if b >= 26*9 {
				continue
			}
			out = append(out, letters[b%26])
			if len(out) == n {
				break
			}
		}
	}
	return string(out), nil
}

// BuildProbeRequest constructs a CreateAgentRequest for the given probe variant
// and agent name, using a fresh matching UUID for agent_id and legacy_agent_id.
func BuildProbeRequest(v CreateProbeVariant, agentName string) (CreateAgentRequest, error) {
	id, err := auth.NewUUIDv4()
	if err != nil {
		return CreateAgentRequest{}, err
	}
	return CreateAgentRequest{
		LegacyAgentID:          id,
		Name:                   agentName,
		Description:            "",
		AgentID:                id,
		Harness:                v.Harness,
		KickstartRequested:     v.KickstartRequested,
		IntroductionSuppressed: v.IntroductionSuppressed,
		Purpose:                v.Purpose,
		Origin:                 v.Origin,
		Language:               v.Language,
	}, nil
}

// ProbeCreate executes each variant in CreateProbeVariants against the backend
// and returns one CreateProbeResult per variant. If onResult is non-nil, it is
// called after each variant finishes.
func (c *Client) ProbeCreate(ctx context.Context, onResult func(CreateProbeResult)) ([]CreateProbeResult, error) {
	variants := CreateProbeVariants()
	results := make([]CreateProbeResult, 0, len(variants))
	for _, v := range variants {
		name, err := ProbeAgentName(v.Name)
		if err != nil {
			return results, err
		}
		req, err := BuildProbeRequest(v, name)
		if err != nil {
			return results, err
		}

		res := CreateProbeResult{
			Variant:     v.Name,
			Method:      v.Method,
			RequestName: name,
		}
		agent, callErr := c.CreateAgentWithRequest(ctx, v.Method, req)
		if callErr == nil {
			res.StatusCode = http.StatusOK
			res.ConnectCode = "ok"
			res.AgentID = agent.AgentID
		} else {
			var rpcErr *connect.RPCError
			if errors.As(callErr, &rpcErr) {
				res.StatusCode = rpcErr.StatusCode
				res.ConnectCode = rpcErr.Code
				res.Error = rpcErr.Message
			} else {
				res.Error = callErr.Error()
			}
		}
		results = append(results, res)
		if onResult != nil {
			onResult(res)
		}
	}
	return results, nil
}
