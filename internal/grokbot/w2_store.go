package grokbot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"agent-bridge/internal/wire"
)

// StoreReadInstruction is the public view of aiserver.v1.SandBoxStoreReadInstruction.
type StoreReadInstruction struct {
	RelPath     string `json:"rel_path"`
	URL         string `json:"url,omitempty"`
	ExpiresAtMs int64  `json:"expires_at_ms"`
}

// StoreObjectStat maps to aiserver.v1.StatSandBoxStoreObjectResponse.
type StoreObjectStat struct {
	Exists         bool   `json:"exists"`
	ETag           string `json:"etag,omitempty"`
	SizeBytes      int64  `json:"size_bytes"`
	LastModifiedMs int64  `json:"last_modified_ms"`
}

func marshalPresignSandBoxStoreReadsRequest(relPaths []string) []byte {
	var b []byte
	for _, p := range relPaths {
		b = wire.AppendStringField(b, 1, p)
	}
	return b
}

func marshalStatSandBoxStoreObjectRequest(relPath string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, relPath)
	return b
}

func unmarshalPresignSandBoxStoreReadsResponse(data []byte) ([]StoreReadInstruction, error) {
	var out []StoreReadInstruction
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				inst, err := unmarshalReadInstruction(f.Bytes)
				if err != nil {
					return err
				}
				out = append(out, StoreReadInstruction{
					RelPath:     inst.RelPath,
					URL:         inst.URL,
					ExpiresAtMs: inst.ExpiresAtMs,
				})
			}
		}
		return nil
	})
	return out, err
}

func unmarshalStatSandBoxStoreObjectResponse(data []byte) (StoreObjectStat, error) {
	var out StoreObjectStat
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.Exists = f.Varint != 0
		case 2:
			out.ETag = string(f.Bytes)
		case 3:
			out.SizeBytes = int64(f.Varint)
		case 4:
			out.LastModifiedMs = int64(f.Varint)
		}
		return nil
	})
	return out, err
}

// PresignStoreReads calls GrokBotService/PresignSandBoxStoreReads for one or
// more relative paths. At least one non-empty path is required.
func (c *Client) PresignStoreReads(ctx context.Context, relPaths []string) ([]StoreReadInstruction, error) {
	if len(relPaths) == 0 {
		return nil, errors.New("at least one rel_path is required")
	}
	for _, p := range relPaths {
		if strings.TrimSpace(p) == "" {
			return nil, errors.New("rel_path must not be empty")
		}
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "PresignSandBoxStoreReads", marshalPresignSandBoxStoreReadsRequest(relPaths))
	if err != nil {
		return nil, err
	}
	out, err := unmarshalPresignSandBoxStoreReadsResponse(raw)
	if err != nil {
		return nil, decodeRPCErr("PresignSandBoxStoreReads", err)
	}
	return out, nil
}

// StatStoreObject calls GrokBotService/StatSandBoxStoreObject for a single
// relative path. The path is required.
func (c *Client) StatStoreObject(ctx context.Context, relPath string) (StoreObjectStat, error) {
	path := strings.TrimSpace(relPath)
	if path == "" {
		return StoreObjectStat{}, errors.New("rel_path is required")
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "StatSandBoxStoreObject", marshalStatSandBoxStoreObjectRequest(path))
	if err != nil {
		return StoreObjectStat{}, err
	}
	out, err := unmarshalStatSandBoxStoreObjectResponse(raw)
	if err != nil {
		return StoreObjectStat{}, decodeRPCErr("StatSandBoxStoreObject", err)
	}
	return out, nil
}

// GetStoreObject presigns a read via PresignSandBoxStoreReads and downloads the
// object with the client's HTTP transport, copying its bytes into w. The
// presigned URL is a bearer credential and is stripped from returned errors.
func (c *Client) GetStoreObject(ctx context.Context, relPath string, w io.Writer) (int64, error) {
	if w == nil {
		return 0, errors.New("writer is required")
	}
	path := strings.TrimSpace(relPath)
	if path == "" {
		return 0, errors.New("rel_path is required")
	}

	insts, err := c.PresignStoreReads(ctx, []string{path})
	if err != nil {
		return 0, err
	}
	if len(insts) == 0 {
		return 0, fmt.Errorf("presign read %s: empty instructions", path)
	}
	inst := insts[0]
	for _, candidate := range insts {
		if candidate.RelPath == path {
			inst = candidate
			break
		}
	}
	if strings.TrimSpace(inst.URL) == "" {
		return 0, fmt.Errorf("presign read %s: empty download URL", path)
	}

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, inst.URL, nil)
	if err != nil {
		return 0, fmt.Errorf("presign read %s: invalid download URL", path)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("download %s: %s", path, redactStoreURL(err.Error(), inst.URL))
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return 0, fmt.Errorf("download %s: HTTP %d: %s", path, resp.StatusCode, redactStoreURL(strings.TrimSpace(string(body)), inst.URL))
	}

	n, err := io.Copy(w, resp.Body)
	if err != nil {
		return n, fmt.Errorf("download %s: %s", path, redactStoreURL(err.Error(), inst.URL))
	}
	return n, nil
}

func redactStoreURL(s, rawURL string) string {
	if rawURL == "" {
		return s
	}
	s = strings.ReplaceAll(s, rawURL, "<redacted>")
	u, err := url.Parse(rawURL)
	if err != nil {
		return s
	}
	if u.RequestURI() != "" {
		s = strings.ReplaceAll(s, u.RequestURI(), "<redacted>")
	}
	if u.Host != "" {
		s = strings.ReplaceAll(s, u.Host, "<redacted>")
	}
	if u.RawQuery != "" {
		s = strings.ReplaceAll(s, u.RawQuery, "<redacted>")
	}
	for _, values := range u.Query() {
		for _, v := range values {
			if v != "" {
				s = strings.ReplaceAll(s, v, "<redacted>")
			}
		}
	}
	return s
}
