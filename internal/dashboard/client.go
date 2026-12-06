// Package dashboard implements typed client methods for the
// aiserver.v1.DashboardService Connect-RPC service.
package dashboard

import (
	"context"

	"agent-bridge/internal/connect"
)

const ServiceDashboard = "aiserver.v1.DashboardService"

// Client wraps a Connect-RPC transport with typed DashboardService methods.
type Client struct {
	RPC *connect.Client
}

// NewClient creates a DashboardService client using the given Connect transport.
func NewClient(rpc *connect.Client) *Client {
	return &Client{RPC: rpc}
}

func (c *Client) call(ctx context.Context, method string, req []byte) ([]byte, error) {
	return c.RPC.Unary(ctx, ServiceDashboard, method, req)
}

func decodeErr(method string, err error) error {
	if err == nil {
		return nil
	}
	return &connect.RPCError{
		RPC:     ServiceDashboard + "/" + method,
		Message: "decode response: " + err.Error(),
	}
}
