package grokbot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"agent-bridge/internal/auth"
	"agent-bridge/internal/wire"
)

const (
	defaultAttachmentChunkSize = 256 * 1024
	maxInMemoryAttachmentSize  = 64 * 1024 * 1024
)

// AttachmentChunk maps to aiserver.v1.ReadGrokBotAgentAttachmentChunkResponse.
type AttachmentChunk struct {
	Data      []byte `json:"data,omitempty"`
	TotalSize int64  `json:"total_size"`
}

// UploadChunkRequest carries one chunk for UploadGrokBotAgentAttachmentChunk.
// SHA256Hex and SessionID are optional and are omitted when empty.
type UploadChunkRequest struct {
	AgentID   string
	UploadID  string
	FileName  string
	Offset    int64
	TotalSize int64
	Data      []byte
	SHA256Hex string
	SessionID string
}

// UploadChunkResult maps to aiserver.v1.UploadGrokBotAgentAttachmentChunkResponse.
type UploadChunkResult struct {
	ReceivedBytes int64   `json:"received_bytes"`
	Path          *string `json:"path,omitempty"`
}

func marshalReadGrokBotAgentAttachmentChunkRequest(path string, offset int64, length uint32, sessionID string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, path)
	b = wire.AppendInt64Field(b, 2, offset)
	b = wire.AppendUint32Field(b, 3, length)
	if sessionID != "" {
		b = wire.AppendOptionalStringField(b, 4, sessionID)
	}
	return b
}

func unmarshalReadGrokBotAgentAttachmentChunkResponse(data []byte) (AttachmentChunk, error) {
	var out AttachmentChunk
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				out.Data = append([]byte(nil), f.Bytes...)
			}
		case 2:
			out.TotalSize = wire.Int64(f)
		}
		return nil
	})
	return out, err
}

// ReadAttachmentChunk calls GrokBotService/ReadGrokBotAgentAttachmentChunk.
func (c *Client) ReadAttachmentChunk(ctx context.Context, path string, offset int64, length uint32, sessionID string) (AttachmentChunk, error) {
	if strings.TrimSpace(path) == "" {
		return AttachmentChunk{}, errors.New("path is required")
	}
	req := marshalReadGrokBotAgentAttachmentChunkRequest(path, offset, length, sessionID)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "ReadGrokBotAgentAttachmentChunk", req)
	if err != nil {
		return AttachmentChunk{}, err
	}
	out, err := unmarshalReadGrokBotAgentAttachmentChunkResponse(raw)
	if err != nil {
		return AttachmentChunk{}, decodeRPCErr("ReadGrokBotAgentAttachmentChunk", err)
	}
	return out, nil
}

func marshalUploadGrokBotAgentAttachmentChunkRequest(req UploadChunkRequest) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, req.AgentID)
	b = wire.AppendStringField(b, 2, req.UploadID)
	b = wire.AppendStringField(b, 3, req.FileName)
	b = wire.AppendInt64Field(b, 4, req.Offset)
	b = wire.AppendInt64Field(b, 5, req.TotalSize)
	b = wire.AppendBytesField(b, 6, req.Data)
	if req.SHA256Hex != "" {
		b = wire.AppendOptionalStringField(b, 7, req.SHA256Hex)
	}
	if req.SessionID != "" {
		b = wire.AppendOptionalStringField(b, 8, req.SessionID)
	}
	return b
}

func unmarshalUploadGrokBotAgentAttachmentChunkResponse(data []byte) (UploadChunkResult, error) {
	var out UploadChunkResult
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.ReceivedBytes = wire.Int64(f)
		case 2:
			if f.WireType == wire.TypeBytes {
				s := string(f.Bytes)
				out.Path = &s
			}
		}
		return nil
	})
	return out, err
}

// UploadAttachmentChunk calls GrokBotService/UploadGrokBotAgentAttachmentChunk.
func (c *Client) UploadAttachmentChunk(ctx context.Context, req UploadChunkRequest) (UploadChunkResult, error) {
	if strings.TrimSpace(req.AgentID) == "" {
		return UploadChunkResult{}, errors.New("agent_id is required")
	}
	if strings.TrimSpace(req.UploadID) == "" {
		return UploadChunkResult{}, errors.New("upload_id is required")
	}
	if strings.TrimSpace(req.FileName) == "" {
		return UploadChunkResult{}, errors.New("file_name is required")
	}
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "UploadGrokBotAgentAttachmentChunk", marshalUploadGrokBotAgentAttachmentChunkRequest(req))
	if err != nil {
		return UploadChunkResult{}, err
	}
	out, err := unmarshalUploadGrokBotAgentAttachmentChunkResponse(raw)
	if err != nil {
		return UploadChunkResult{}, decodeRPCErr("UploadGrokBotAgentAttachmentChunk", err)
	}
	return out, nil
}

// DownloadAttachment reads an attachment in chunks and writes it to w. It stops
// once the running offset reaches the server-reported total size, returning the
// number of bytes written. A zero-byte chunk before the total is reached is an
// error to avoid an infinite loop.
func (c *Client) DownloadAttachment(ctx context.Context, path, sessionID string, chunkSize uint32, w io.Writer) (int64, error) {
	if strings.TrimSpace(path) == "" {
		return 0, errors.New("path is required")
	}
	if chunkSize == 0 {
		chunkSize = defaultAttachmentChunkSize
	}
	var offset int64
	for {
		chunk, err := c.ReadAttachmentChunk(ctx, path, offset, chunkSize, sessionID)
		if err != nil {
			return offset, err
		}
		if len(chunk.Data) == 0 {
			if offset >= chunk.TotalSize {
				return offset, nil
			}
			return offset, fmt.Errorf("attachment read returned zero bytes at offset %d before total size %d", offset, chunk.TotalSize)
		}
		if _, err := w.Write(chunk.Data); err != nil {
			return offset, err
		}
		offset += int64(len(chunk.Data))
		if offset >= chunk.TotalSize {
			return offset, nil
		}
	}
}

// UploadAttachment uploads data in sequential chunks. It buffers the stream in
// memory so the SHA-256 of the whole file can be sent with the final chunk.
func (c *Client) UploadAttachment(ctx context.Context, agentID, sessionID, fileName string, data io.Reader, totalSize int64, chunkSize int) (UploadChunkResult, error) {
	if strings.TrimSpace(agentID) == "" {
		return UploadChunkResult{}, errors.New("agent_id is required")
	}
	if strings.TrimSpace(fileName) == "" {
		return UploadChunkResult{}, errors.New("file_name is required")
	}
	if totalSize > maxInMemoryAttachmentSize {
		return UploadChunkResult{}, errors.New("attachment too large for in-memory upload")
	}
	if chunkSize <= 0 {
		chunkSize = defaultAttachmentChunkSize
	}
	buf, err := io.ReadAll(data)
	if err != nil {
		return UploadChunkResult{}, err
	}
	uploadID, err := auth.NewUUIDv4()
	if err != nil {
		return UploadChunkResult{}, err
	}
	sum := sha256.Sum256(buf)
	shaHex := hex.EncodeToString(sum[:])

	base := UploadChunkRequest{
		AgentID:   agentID,
		UploadID:  uploadID,
		FileName:  fileName,
		TotalSize: totalSize,
		SessionID: sessionID,
	}

	if len(buf) == 0 {
		req := base
		req.SHA256Hex = shaHex
		return c.UploadAttachmentChunk(ctx, req)
	}

	var final UploadChunkResult
	offset := int64(0)
	total := int64(len(buf))
	for offset < total {
		end := offset + int64(chunkSize)
		if end > total {
			end = total
		}
		req := base
		req.Offset = offset
		req.Data = buf[offset:end]
		if end == total {
			req.SHA256Hex = shaHex
		}
		final, err = c.UploadAttachmentChunk(ctx, req)
		if err != nil {
			return UploadChunkResult{}, err
		}
		offset = end
	}
	return final, nil
}
