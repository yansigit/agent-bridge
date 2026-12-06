package grokbot

import (
	"context"
	"errors"
	"strings"

	"agent-bridge/internal/wire"
)

// --- PutGrokBotSecret ---

func marshalPutGrokBotSecretRequest(id, name, description, value string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, id)
	b = wire.AppendStringField(b, 2, name)
	b = wire.AppendStringField(b, 3, description)
	b = wire.AppendStringField(b, 4, value)
	return b
}

func unmarshalPutGrokBotSecretResponse(data []byte) (SecretMetadata, error) {
	var out SecretMetadata
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				s, err := unmarshalSecretMetadata(f.Bytes)
				if err != nil {
					return err
				}
				out = s
			}
		}
		return nil
	})
	return out, err
}

// PutSecret calls GrokBotService/PutGrokBotSecret. The id is optional (the
// agent/scope id used by ListSecrets); name and value are required. The
// returned metadata never contains the secret value.
func (c *Client) PutSecret(ctx context.Context, id, name, description, value string) (SecretMetadata, error) {
	if strings.TrimSpace(name) == "" {
		return SecretMetadata{}, errors.New("secret name is required")
	}
	if strings.TrimSpace(value) == "" {
		return SecretMetadata{}, errors.New("secret value is required")
	}
	req := marshalPutGrokBotSecretRequest(id, name, description, value)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "PutGrokBotSecret", req)
	if err != nil {
		return SecretMetadata{}, err
	}
	out, err := unmarshalPutGrokBotSecretResponse(raw)
	if err != nil {
		return SecretMetadata{}, decodeRPCErr("PutGrokBotSecret", err)
	}
	return out, nil
}

// --- DeleteGrokBotSecret ---

func marshalDeleteGrokBotSecretRequest(id, name string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, id)
	b = wire.AppendStringField(b, 2, name)
	return b
}

func unmarshalDeleteGrokBotSecretResponse(data []byte) (struct{}, error) {
	var out struct{}
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		}
		return nil
	})
	return out, err
}

// DeleteSecret calls GrokBotService/DeleteGrokBotSecret. The id is optional
// (the agent/scope id used by ListSecrets); name is required.
func (c *Client) DeleteSecret(ctx context.Context, id, name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("secret name is required")
	}
	req := marshalDeleteGrokBotSecretRequest(id, name)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "DeleteGrokBotSecret", req)
	if err != nil {
		return err
	}
	if _, err := unmarshalDeleteGrokBotSecretResponse(raw); err != nil {
		return decodeRPCErr("DeleteGrokBotSecret", err)
	}
	return nil
}
