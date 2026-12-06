package grokbot

import "agent-bridge/internal/connect"

// AckResult is the shared response shape for accepted/refused mutation RPCs.
type AckResult struct {
	Accepted bool            `json:"accepted"`
	Refusal  *HarnessRefusal `json:"refusal,omitempty"`
}

// decodeRPCErr wraps a protobuf decode failure into a Connect RPC error carrying
// the fully-qualified RPC name. A nil error stays nil.
func decodeRPCErr(method string, err error) error {
	if err == nil {
		return nil
	}
	return &connect.RPCError{
		RPC:     ServiceGrokBot + "/" + method,
		Message: "decode response: " + err.Error(),
	}
}
