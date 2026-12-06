package grokbot

import (
	"context"
	"errors"
	"strings"

	"agent-bridge/internal/wire"
)

// CommitEntry maps to aiserver.v1.GrokBotTranscriptEntry for the write path.
// A nil Body means the optional body field is absent; a non-nil empty Body is
// emitted as a present-but-empty optional bytes field.
type CommitEntry struct {
	Seq         uint64
	EntryKind   string
	Body        []byte
	BlobHash    string
	UpdatedSeq  uint64
	EntryID     string
	BodyOmitted bool
}

// CommitDelete maps to aiserver.v1.GrokBotTranscriptEntryDelete.
type CommitDelete struct {
	Seq        uint64
	UpdatedSeq uint64
	EntryID    string
}

// CommitRejection maps to aiserver.v1.GrokBotTranscriptEntryRejection.
type CommitRejection struct {
	Seq               uint64 `json:"seq"`
	CurrentUpdatedSeq uint64 `json:"current_updated_seq"`
}

// CommitResult maps to aiserver.v1.CommitGrokBotTranscriptEntriesResponse.
type CommitResult struct {
	CommittedCount uint32            `json:"committed_count"`
	DeletedCount   uint32            `json:"deleted_count"`
	Rejections     []CommitRejection `json:"rejections,omitempty"`
}

func marshalGrokBotTranscriptEntry(e CommitEntry) []byte {
	var b []byte
	b = wire.AppendUint64Field(b, 1, e.Seq)
	b = wire.AppendStringField(b, 2, e.EntryKind)
	if e.Body != nil {
		b = wire.AppendOptionalBytesField(b, 3, e.Body)
	}
	if e.BlobHash != "" {
		b = wire.AppendOptionalStringField(b, 4, e.BlobHash)
	}
	b = wire.AppendUint64Field(b, 5, e.UpdatedSeq)
	if e.EntryID != "" {
		b = wire.AppendOptionalStringField(b, 6, e.EntryID)
	}
	b = wire.AppendBoolField(b, 7, e.BodyOmitted)
	return b
}

func marshalGrokBotTranscriptEntryDelete(d CommitDelete) []byte {
	var b []byte
	b = wire.AppendUint64Field(b, 1, d.Seq)
	b = wire.AppendUint64Field(b, 2, d.UpdatedSeq)
	if d.EntryID != "" {
		b = wire.AppendOptionalStringField(b, 3, d.EntryID)
	}
	return b
}

func marshalCommitGrokBotTranscriptEntriesRequest(agentID, sessionID string, generation uint32, entries []CommitEntry, deletes []CommitDelete) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, agentID)
	b = wire.AppendUint32Field(b, 2, generation)
	for _, e := range entries {
		b = wire.AppendBytesField(b, 3, marshalGrokBotTranscriptEntry(e))
	}
	for _, d := range deletes {
		b = wire.AppendBytesField(b, 4, marshalGrokBotTranscriptEntryDelete(d))
	}
	b = wire.AppendStringField(b, 5, sessionID)
	return b
}

func unmarshalGrokBotTranscriptEntryRejection(data []byte) (CommitRejection, error) {
	var out CommitRejection
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.Seq = f.Varint
		case 2:
			out.CurrentUpdatedSeq = f.Varint
		}
		return nil
	})
	return out, err
}

func unmarshalCommitGrokBotTranscriptEntriesResponse(data []byte) (CommitResult, error) {
	var out CommitResult
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.CommittedCount = uint32(f.Varint)
		case 2:
			out.DeletedCount = uint32(f.Varint)
		case 3:
			if f.WireType == wire.TypeBytes {
				r, err := unmarshalGrokBotTranscriptEntryRejection(f.Bytes)
				if err != nil {
					return err
				}
				out.Rejections = append(out.Rejections, r)
			}
		}
		return nil
	})
	return out, err
}

// CommitTranscriptEntries calls GrokBotService/CommitGrokBotTranscriptEntries.
// agentID is required and at least one entry or delete must be supplied.
func (c *Client) CommitTranscriptEntries(ctx context.Context, agentID, sessionID string, generation uint32, entries []CommitEntry, deletes []CommitDelete) (CommitResult, error) {
	if strings.TrimSpace(agentID) == "" {
		return CommitResult{}, errors.New("agent_id is required")
	}
	if len(entries) == 0 && len(deletes) == 0 {
		return CommitResult{}, errors.New("at least one transcript entry or delete is required")
	}
	req := marshalCommitGrokBotTranscriptEntriesRequest(agentID, sessionID, generation, entries, deletes)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "CommitGrokBotTranscriptEntries", req)
	if err != nil {
		return CommitResult{}, err
	}
	out, err := unmarshalCommitGrokBotTranscriptEntriesResponse(raw)
	if err != nil {
		return CommitResult{}, decodeRPCErr("CommitGrokBotTranscriptEntries", err)
	}
	return out, nil
}
