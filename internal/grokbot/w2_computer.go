package grokbot

import (
	"context"
	"errors"
	"strings"

	"agent-bridge/internal/auth"
	"agent-bridge/internal/wire"
)

// Computer request-frame kinds.
const (
	ComputerKindExec           = "exec"
	ComputerKindUpload         = "upload"
	ComputerKindDownload       = "download"
	ComputerKindRetireApproval = "retire_approval"
	ComputerKindCancel         = "cancel"
	ComputerKindMessagesOp     = "messages_op"
)

// Computer response-frame kinds.
const (
	ComputerKindClient                = "client"
	ComputerKindControl               = "control"
	ComputerKindFile                  = "file"
	ComputerKindFileError             = "file_error"
	ComputerKindMessagesResult        = "messages_result"
	ComputerKindMessagesError         = "messages_error"
	ComputerKindMessagesConsentResult = "messages_consent_result"
	ComputerKindMessagesAccepted      = "messages_accepted"
)

// Computer consent verdict enum values from types.proto.
const (
	ComputerConsentUnspecified uint32 = 0
	ComputerConsentStanding    uint32 = 1
	ComputerConsentAsk         uint32 = 2
	ComputerConsentRefused     uint32 = 3
)

// ComputerCredential maps to aiserver.v1.IssueGrokBotUserComputerCredentialResponse.
// Credential is secret; callers must never log or echo it.
type ComputerCredential struct {
	Credential          string `json:"credential"`
	ExpiresAtMs         int64  `json:"expires_at_ms"`
	ServerAuthoritative bool   `json:"server_authoritative"`
}

// ComputerExec maps to aiserver.v1.GrokBotUserComputerExec.
type ComputerExec struct {
	ServerMessageJSON    string  `json:"server_message_json,omitempty"`
	ApprovalID           *string `json:"approval_id,omitempty"`
	AuthorizedByStanding bool    `json:"authorized_by_standing,omitempty"`
	AuthorizedByApproval bool    `json:"authorized_by_approval,omitempty"`
}

// ComputerUpload maps to aiserver.v1.GrokBotUserComputerUpload.
type ComputerUpload struct {
	Path                 string  `json:"path,omitempty"`
	ApprovalID           *string `json:"approval_id,omitempty"`
	Data                 []byte  `json:"data,omitempty"`
	AuthorizedByStanding bool    `json:"authorized_by_standing,omitempty"`
	AuthorizedByApproval bool    `json:"authorized_by_approval,omitempty"`
}

// ComputerDownload maps to aiserver.v1.GrokBotUserComputerDownload.
type ComputerDownload struct {
	Path                 string  `json:"path,omitempty"`
	ApprovalID           *string `json:"approval_id,omitempty"`
	AuthorizedByStanding bool    `json:"authorized_by_standing,omitempty"`
	AuthorizedByApproval bool    `json:"authorized_by_approval,omitempty"`
}

// ComputerRetireApproval maps to aiserver.v1.GrokBotUserComputerRetireApproval.
type ComputerRetireApproval struct {
	ApprovalID string `json:"approval_id,omitempty"`
}

// ComputerCancel maps to aiserver.v1.GrokBotUserComputerCancel.
type ComputerCancel struct{}

// ComputerMessagesOp maps to aiserver.v1.GrokBotUserComputerMessagesOp.
type ComputerMessagesOp struct {
	OpJSON     string  `json:"op_json,omitempty"`
	ApprovalID *string `json:"approval_id,omitempty"`
	SendKey    *string `json:"send_key,omitempty"`
}

// ComputerRequestFrame maps to aiserver.v1.GrokBotUserComputerRequestFrame.
type ComputerRequestFrame struct {
	RequestID      string                  `json:"request_id,omitempty"`
	Kind           string                  `json:"kind,omitempty"`
	Exec           *ComputerExec           `json:"exec,omitempty"`
	Upload         *ComputerUpload         `json:"upload,omitempty"`
	Download       *ComputerDownload       `json:"download,omitempty"`
	RetireApproval *ComputerRetireApproval `json:"retire_approval,omitempty"`
	Cancel         *ComputerCancel         `json:"cancel,omitempty"`
	MessagesOp     *ComputerMessagesOp     `json:"messages_op,omitempty"`
}

// QueuedComputerRequest maps to aiserver.v1.GrokBotUserComputerQueuedRequest.
type QueuedComputerRequest struct {
	ID           string               `json:"id"`
	Frame        ComputerRequestFrame `json:"frame"`
	EnqueuedAtMs int64                `json:"enqueued_at_ms"`
}

// ComputerClientMessage maps to aiserver.v1.GrokBotUserComputerClientMessage.
type ComputerClientMessage struct {
	MessageJSON string `json:"message_json,omitempty"`
}

// ComputerControlMessage maps to aiserver.v1.GrokBotUserComputerControlMessage.
type ComputerControlMessage struct {
	MessageJSON string  `json:"message_json,omitempty"`
	CwdState    *string `json:"cwd_state,omitempty"`
}

// ComputerFile maps to aiserver.v1.GrokBotUserComputerFile.
type ComputerFile struct {
	Data []byte `json:"data,omitempty"`
	Seq  uint32 `json:"seq,omitempty"`
	Last bool   `json:"last,omitempty"`
}

// ComputerFileError maps to aiserver.v1.GrokBotUserComputerFileError.
type ComputerFileError struct {
	Error string `json:"error,omitempty"`
}

// ComputerMessagesResult maps to aiserver.v1.GrokBotUserComputerMessagesResult.
type ComputerMessagesResult struct {
	ResultJSON string `json:"result_json,omitempty"`
}

// ComputerMessagesError maps to aiserver.v1.GrokBotUserComputerMessagesError.
type ComputerMessagesError struct {
	Error string `json:"error,omitempty"`
}

// ComputerMessagesConsentResult maps to aiserver.v1.GrokBotUserComputerMessagesConsentResult.
type ComputerMessagesConsentResult struct {
	Verdict uint32  `json:"verdict,omitempty"`
	Reason  *string `json:"reason,omitempty"`
}

// ComputerMessagesAccepted maps to aiserver.v1.GrokBotUserComputerMessagesAccepted.
type ComputerMessagesAccepted struct{}

// ComputerResponseFrame maps to aiserver.v1.GrokBotUserComputerResponseFrame.
type ComputerResponseFrame struct {
	RequestID             string                         `json:"request_id,omitempty"`
	Kind                  string                         `json:"kind,omitempty"`
	Client                *ComputerClientMessage         `json:"client,omitempty"`
	Control               *ComputerControlMessage        `json:"control,omitempty"`
	File                  *ComputerFile                  `json:"file,omitempty"`
	FileError             *ComputerFileError             `json:"file_error,omitempty"`
	MessagesResult        *ComputerMessagesResult        `json:"messages_result,omitempty"`
	MessagesError         *ComputerMessagesError         `json:"messages_error,omitempty"`
	MessagesConsentResult *ComputerMessagesConsentResult `json:"messages_consent_result,omitempty"`
	MessagesAccepted      *ComputerMessagesAccepted      `json:"messages_accepted,omitempty"`
}

// --- IssueGrokBotUserComputerCredential ---

func marshalIssueGrokBotUserComputerCredentialRequest(machineID string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, machineID)
	return b
}

func unmarshalIssueGrokBotUserComputerCredentialResponse(data []byte) (ComputerCredential, error) {
	var out ComputerCredential
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.Credential = string(f.Bytes)
		case 2:
			out.ExpiresAtMs = int64(f.Varint)
		case 3:
			out.ServerAuthoritative = f.Varint != 0
		}
		return nil
	})
	return out, err
}

// IssueComputerCredential calls GrokBotService/IssueGrokBotUserComputerCredential.
func (c *Client) IssueComputerCredential(ctx context.Context, machineID string) (ComputerCredential, error) {
	if strings.TrimSpace(machineID) == "" {
		return ComputerCredential{}, errors.New("machine_id is required")
	}
	req := marshalIssueGrokBotUserComputerCredentialRequest(machineID)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "IssueGrokBotUserComputerCredential", req)
	if err != nil {
		return ComputerCredential{}, err
	}
	out, err := unmarshalIssueGrokBotUserComputerCredentialResponse(raw)
	if err != nil {
		return ComputerCredential{}, decodeRPCErr("IssueGrokBotUserComputerCredential", err)
	}
	return out, nil
}

// --- PollGrokBotUserComputerRequests ---

func marshalPollGrokBotUserComputerRequestsRequest(machineID, credential string, ackIDs []string, limit uint32) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, machineID)
	b = wire.AppendStringField(b, 2, credential)
	for _, id := range ackIDs {
		b = wire.AppendStringField(b, 3, id)
	}
	b = wire.AppendUint32Field(b, 4, limit)
	return b
}

func unmarshalPollGrokBotUserComputerRequestsResponse(data []byte) ([]QueuedComputerRequest, error) {
	var out []QueuedComputerRequest
	err := wire.Decode(data, func(f wire.Field) error {
		if f.Num == 1 && f.WireType == wire.TypeBytes {
			q, err := unmarshalGrokBotUserComputerQueuedRequest(f.Bytes)
			if err != nil {
				return err
			}
			out = append(out, q)
		}
		return nil
	})
	return out, err
}

// PollComputerRequests calls GrokBotService/PollGrokBotUserComputerRequests.
func (c *Client) PollComputerRequests(ctx context.Context, machineID, credential string, ackIDs []string, limit uint32) ([]QueuedComputerRequest, error) {
	if strings.TrimSpace(machineID) == "" {
		return nil, errors.New("machine_id is required")
	}
	if strings.TrimSpace(credential) == "" {
		return nil, errors.New("credential is required")
	}
	req := marshalPollGrokBotUserComputerRequestsRequest(machineID, credential, ackIDs, limit)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "PollGrokBotUserComputerRequests", req)
	if err != nil {
		return nil, err
	}
	out, err := unmarshalPollGrokBotUserComputerRequestsResponse(raw)
	if err != nil {
		return nil, decodeRPCErr("PollGrokBotUserComputerRequests", err)
	}
	return out, nil
}

// --- SubmitGrokBotUserComputerResponses ---

func marshalSubmitGrokBotUserComputerResponsesRequest(machineID, credential string, frames []ComputerResponseFrame) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, machineID)
	b = wire.AppendStringField(b, 2, credential)
	for _, frame := range frames {
		b = wire.AppendBytesField(b, 3, marshalGrokBotUserComputerResponseFrame(frame))
	}
	return b
}

func unmarshalSubmitGrokBotUserComputerResponsesResponse(data []byte) (uint32, error) {
	var out uint32
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out = uint32(f.Varint)
		}
		return nil
	})
	return out, err
}

// SubmitComputerResponses calls GrokBotService/SubmitGrokBotUserComputerResponses.
func (c *Client) SubmitComputerResponses(ctx context.Context, machineID, credential string, frames []ComputerResponseFrame) (uint32, error) {
	if strings.TrimSpace(machineID) == "" {
		return 0, errors.New("machine_id is required")
	}
	if strings.TrimSpace(credential) == "" {
		return 0, errors.New("credential is required")
	}
	req := marshalSubmitGrokBotUserComputerResponsesRequest(machineID, credential, frames)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "SubmitGrokBotUserComputerResponses", req)
	if err != nil {
		return 0, err
	}
	out, err := unmarshalSubmitGrokBotUserComputerResponsesResponse(raw)
	if err != nil {
		return 0, decodeRPCErr("SubmitGrokBotUserComputerResponses", err)
	}
	return out, nil
}

// --- CancelGrokBotUserComputerRequest ---

func marshalCancelGrokBotUserComputerRequestRequest(machineID, requestID string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, machineID)
	b = wire.AppendStringField(b, 2, requestID)
	return b
}

func unmarshalCancelGrokBotUserComputerRequestResponse(data []byte) (struct{}, error) {
	var out struct{}
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		}
		return nil
	})
	return out, err
}

// CancelComputerRequest calls GrokBotService/CancelGrokBotUserComputerRequest.
func (c *Client) CancelComputerRequest(ctx context.Context, machineID, requestID string) error {
	if strings.TrimSpace(machineID) == "" {
		return errors.New("machine_id is required")
	}
	if strings.TrimSpace(requestID) == "" {
		return errors.New("request_id is required")
	}
	req := marshalCancelGrokBotUserComputerRequestRequest(machineID, requestID)
	raw, err := c.RPC.Unary(ctx, ServiceGrokBot, "CancelGrokBotUserComputerRequest", req)
	if err != nil {
		return err
	}
	if _, err := unmarshalCancelGrokBotUserComputerRequestResponse(raw); err != nil {
		return decodeRPCErr("CancelGrokBotUserComputerRequest", err)
	}
	return nil
}

// --- OpenGrokBotUserComputerRequest ---

// NewExecFrame builds an exec request frame. Authorization flags
// (authorized_by_standing / authorized_by_approval) are deliberately left false:
// the CLI exposes no flag to set them so a caller cannot self-authorize.
func NewExecFrame(requestID, serverMessageJSON string) ComputerRequestFrame {
	return ComputerRequestFrame{
		RequestID: requestID,
		Kind:      ComputerKindExec,
		Exec:      &ComputerExec{ServerMessageJSON: serverMessageJSON},
	}
}

// NewDownloadFrame builds a download request frame. Authorization flags are
// deliberately left false (see NewExecFrame).
func NewDownloadFrame(requestID, path string) ComputerRequestFrame {
	return ComputerRequestFrame{
		RequestID: requestID,
		Kind:      ComputerKindDownload,
		Download:  &ComputerDownload{Path: path},
	}
}

// NewCancelFrame builds a request-cancel frame. Authorization flags are
// deliberately left false (see NewExecFrame).
func NewCancelFrame(requestID string) ComputerRequestFrame {
	return ComputerRequestFrame{
		RequestID: requestID,
		Kind:      ComputerKindCancel,
		Cancel:    &ComputerCancel{},
	}
}

func marshalOpenGrokBotUserComputerRequestRequest(machineID string, frame ComputerRequestFrame, idempotencyKey string) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, machineID)
	b = wire.AppendBytesField(b, 2, marshalGrokBotUserComputerRequestFrame(frame))
	b = wire.AppendStringField(b, 3, idempotencyKey)
	return b
}

// OpenComputerRequest calls GrokBotService/OpenGrokBotUserComputerRequest as a
// server stream, decoding each response frame and passing it to onFrame.
func (c *Client) OpenComputerRequest(ctx context.Context, machineID string, frame ComputerRequestFrame, idempotencyKey string, onFrame func(ComputerResponseFrame) error) error {
	if strings.TrimSpace(machineID) == "" {
		return errors.New("machine_id is required")
	}
	if strings.TrimSpace(frame.RequestID) == "" {
		return errors.New("request_id is required")
	}
	if strings.TrimSpace(idempotencyKey) == "" {
		key, err := auth.NewUUIDv4()
		if err != nil {
			return err
		}
		idempotencyKey = key
	}
	req := marshalOpenGrokBotUserComputerRequestRequest(machineID, frame, idempotencyKey)
	return c.RPC.ServerStream(ctx, ServiceGrokBot, "OpenGrokBotUserComputerRequest", req, func(payload []byte) error {
		out, err := unmarshalGrokBotUserComputerResponseFrame(payload)
		if err != nil {
			return decodeRPCErr("OpenGrokBotUserComputerRequest", err)
		}
		if onFrame != nil {
			return onFrame(out)
		}
		return nil
	})
}

// --- GrokBotUserComputerQueuedRequest ---

func marshalGrokBotUserComputerQueuedRequest(q QueuedComputerRequest) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, q.ID)
	b = wire.AppendBytesField(b, 2, marshalGrokBotUserComputerRequestFrame(q.Frame))
	b = wire.AppendInt64Field(b, 3, q.EnqueuedAtMs)
	return b
}

func unmarshalGrokBotUserComputerQueuedRequest(data []byte) (QueuedComputerRequest, error) {
	var out QueuedComputerRequest
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.ID = string(f.Bytes)
		case 2:
			if f.WireType == wire.TypeBytes {
				frame, err := unmarshalGrokBotUserComputerRequestFrame(f.Bytes)
				if err != nil {
					return err
				}
				out.Frame = frame
			}
		case 3:
			out.EnqueuedAtMs = int64(f.Varint)
		}
		return nil
	})
	return out, err
}

// --- GrokBotUserComputerRequestFrame ---

func marshalGrokBotUserComputerRequestFrame(frame ComputerRequestFrame) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, frame.RequestID)
	switch frame.Kind {
	case ComputerKindExec:
		if frame.Exec != nil {
			b = wire.AppendOptionalBytesField(b, 2, marshalGrokBotUserComputerExec(*frame.Exec))
		}
	case ComputerKindUpload:
		if frame.Upload != nil {
			b = wire.AppendOptionalBytesField(b, 3, marshalGrokBotUserComputerUpload(*frame.Upload))
		}
	case ComputerKindDownload:
		if frame.Download != nil {
			b = wire.AppendOptionalBytesField(b, 4, marshalGrokBotUserComputerDownload(*frame.Download))
		}
	case ComputerKindRetireApproval:
		if frame.RetireApproval != nil {
			b = wire.AppendOptionalBytesField(b, 5, marshalGrokBotUserComputerRetireApproval(*frame.RetireApproval))
		}
	case ComputerKindCancel:
		if frame.Cancel != nil {
			b = wire.AppendOptionalBytesField(b, 6, marshalGrokBotUserComputerCancel(*frame.Cancel))
		}
	case ComputerKindMessagesOp:
		if frame.MessagesOp != nil {
			b = wire.AppendOptionalBytesField(b, 7, marshalGrokBotUserComputerMessagesOp(*frame.MessagesOp))
		}
	}
	return b
}

func unmarshalGrokBotUserComputerRequestFrame(data []byte) (ComputerRequestFrame, error) {
	var out ComputerRequestFrame
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.RequestID = string(f.Bytes)
		case 2:
			if f.WireType == wire.TypeBytes {
				v, err := unmarshalGrokBotUserComputerExec(f.Bytes)
				if err != nil {
					return err
				}
				out.Kind = ComputerKindExec
				out.Exec = &v
			}
		case 3:
			if f.WireType == wire.TypeBytes {
				v, err := unmarshalGrokBotUserComputerUpload(f.Bytes)
				if err != nil {
					return err
				}
				out.Kind = ComputerKindUpload
				out.Upload = &v
			}
		case 4:
			if f.WireType == wire.TypeBytes {
				v, err := unmarshalGrokBotUserComputerDownload(f.Bytes)
				if err != nil {
					return err
				}
				out.Kind = ComputerKindDownload
				out.Download = &v
			}
		case 5:
			if f.WireType == wire.TypeBytes {
				v, err := unmarshalGrokBotUserComputerRetireApproval(f.Bytes)
				if err != nil {
					return err
				}
				out.Kind = ComputerKindRetireApproval
				out.RetireApproval = &v
			}
		case 6:
			if f.WireType == wire.TypeBytes {
				v, err := unmarshalGrokBotUserComputerCancel(f.Bytes)
				if err != nil {
					return err
				}
				out.Kind = ComputerKindCancel
				out.Cancel = &v
			}
		case 7:
			if f.WireType == wire.TypeBytes {
				v, err := unmarshalGrokBotUserComputerMessagesOp(f.Bytes)
				if err != nil {
					return err
				}
				out.Kind = ComputerKindMessagesOp
				out.MessagesOp = &v
			}
		}
		return nil
	})
	return out, err
}

// --- Request-frame payloads ---

func marshalGrokBotUserComputerExec(e ComputerExec) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, e.ServerMessageJSON)
	if e.ApprovalID != nil {
		b = wire.AppendOptionalStringField(b, 2, *e.ApprovalID)
	}
	b = wire.AppendBoolField(b, 3, e.AuthorizedByStanding)
	b = wire.AppendBoolField(b, 4, e.AuthorizedByApproval)
	return b
}

func unmarshalGrokBotUserComputerExec(data []byte) (ComputerExec, error) {
	var out ComputerExec
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.ServerMessageJSON = string(f.Bytes)
		case 2:
			v := string(f.Bytes)
			out.ApprovalID = &v
		case 3:
			out.AuthorizedByStanding = f.Varint != 0
		case 4:
			out.AuthorizedByApproval = f.Varint != 0
		}
		return nil
	})
	return out, err
}

func marshalGrokBotUserComputerUpload(u ComputerUpload) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, u.Path)
	if u.ApprovalID != nil {
		b = wire.AppendOptionalStringField(b, 2, *u.ApprovalID)
	}
	b = wire.AppendBytesField(b, 3, u.Data)
	b = wire.AppendBoolField(b, 4, u.AuthorizedByStanding)
	b = wire.AppendBoolField(b, 5, u.AuthorizedByApproval)
	return b
}

func unmarshalGrokBotUserComputerUpload(data []byte) (ComputerUpload, error) {
	var out ComputerUpload
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.Path = string(f.Bytes)
		case 2:
			v := string(f.Bytes)
			out.ApprovalID = &v
		case 3:
			out.Data = append([]byte(nil), f.Bytes...)
		case 4:
			out.AuthorizedByStanding = f.Varint != 0
		case 5:
			out.AuthorizedByApproval = f.Varint != 0
		}
		return nil
	})
	return out, err
}

func marshalGrokBotUserComputerDownload(d ComputerDownload) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, d.Path)
	if d.ApprovalID != nil {
		b = wire.AppendOptionalStringField(b, 2, *d.ApprovalID)
	}
	b = wire.AppendBoolField(b, 3, d.AuthorizedByStanding)
	b = wire.AppendBoolField(b, 4, d.AuthorizedByApproval)
	return b
}

func unmarshalGrokBotUserComputerDownload(data []byte) (ComputerDownload, error) {
	var out ComputerDownload
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.Path = string(f.Bytes)
		case 2:
			v := string(f.Bytes)
			out.ApprovalID = &v
		case 3:
			out.AuthorizedByStanding = f.Varint != 0
		case 4:
			out.AuthorizedByApproval = f.Varint != 0
		}
		return nil
	})
	return out, err
}

func marshalGrokBotUserComputerRetireApproval(r ComputerRetireApproval) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, r.ApprovalID)
	return b
}

func unmarshalGrokBotUserComputerRetireApproval(data []byte) (ComputerRetireApproval, error) {
	var out ComputerRetireApproval
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.ApprovalID = string(f.Bytes)
		}
		return nil
	})
	return out, err
}

func marshalGrokBotUserComputerCancel(c ComputerCancel) []byte {
	var b []byte
	return b
}

func unmarshalGrokBotUserComputerCancel(data []byte) (ComputerCancel, error) {
	var out ComputerCancel
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		}
		return nil
	})
	return out, err
}

func marshalGrokBotUserComputerMessagesOp(m ComputerMessagesOp) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, m.OpJSON)
	if m.ApprovalID != nil {
		b = wire.AppendOptionalStringField(b, 2, *m.ApprovalID)
	}
	if m.SendKey != nil {
		b = wire.AppendOptionalStringField(b, 3, *m.SendKey)
	}
	return b
}

func unmarshalGrokBotUserComputerMessagesOp(data []byte) (ComputerMessagesOp, error) {
	var out ComputerMessagesOp
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.OpJSON = string(f.Bytes)
		case 2:
			v := string(f.Bytes)
			out.ApprovalID = &v
		case 3:
			v := string(f.Bytes)
			out.SendKey = &v
		}
		return nil
	})
	return out, err
}

// --- GrokBotUserComputerResponseFrame ---

func marshalGrokBotUserComputerResponseFrame(frame ComputerResponseFrame) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, frame.RequestID)
	switch frame.Kind {
	case ComputerKindClient:
		if frame.Client != nil {
			b = wire.AppendOptionalBytesField(b, 2, marshalGrokBotUserComputerClientMessage(*frame.Client))
		}
	case ComputerKindControl:
		if frame.Control != nil {
			b = wire.AppendOptionalBytesField(b, 3, marshalGrokBotUserComputerControlMessage(*frame.Control))
		}
	case ComputerKindFile:
		if frame.File != nil {
			b = wire.AppendOptionalBytesField(b, 4, marshalGrokBotUserComputerFile(*frame.File))
		}
	case ComputerKindFileError:
		if frame.FileError != nil {
			b = wire.AppendOptionalBytesField(b, 5, marshalGrokBotUserComputerFileError(*frame.FileError))
		}
	case ComputerKindMessagesResult:
		if frame.MessagesResult != nil {
			b = wire.AppendOptionalBytesField(b, 6, marshalGrokBotUserComputerMessagesResult(*frame.MessagesResult))
		}
	case ComputerKindMessagesError:
		if frame.MessagesError != nil {
			b = wire.AppendOptionalBytesField(b, 7, marshalGrokBotUserComputerMessagesError(*frame.MessagesError))
		}
	case ComputerKindMessagesConsentResult:
		if frame.MessagesConsentResult != nil {
			b = wire.AppendOptionalBytesField(b, 8, marshalGrokBotUserComputerMessagesConsentResult(*frame.MessagesConsentResult))
		}
	case ComputerKindMessagesAccepted:
		if frame.MessagesAccepted != nil {
			b = wire.AppendOptionalBytesField(b, 9, marshalGrokBotUserComputerMessagesAccepted(*frame.MessagesAccepted))
		}
	}
	return b
}

func unmarshalGrokBotUserComputerResponseFrame(data []byte) (ComputerResponseFrame, error) {
	var out ComputerResponseFrame
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.RequestID = string(f.Bytes)
		case 2:
			if f.WireType == wire.TypeBytes {
				v, err := unmarshalGrokBotUserComputerClientMessage(f.Bytes)
				if err != nil {
					return err
				}
				out.Kind = ComputerKindClient
				out.Client = &v
			}
		case 3:
			if f.WireType == wire.TypeBytes {
				v, err := unmarshalGrokBotUserComputerControlMessage(f.Bytes)
				if err != nil {
					return err
				}
				out.Kind = ComputerKindControl
				out.Control = &v
			}
		case 4:
			if f.WireType == wire.TypeBytes {
				v, err := unmarshalGrokBotUserComputerFile(f.Bytes)
				if err != nil {
					return err
				}
				out.Kind = ComputerKindFile
				out.File = &v
			}
		case 5:
			if f.WireType == wire.TypeBytes {
				v, err := unmarshalGrokBotUserComputerFileError(f.Bytes)
				if err != nil {
					return err
				}
				out.Kind = ComputerKindFileError
				out.FileError = &v
			}
		case 6:
			if f.WireType == wire.TypeBytes {
				v, err := unmarshalGrokBotUserComputerMessagesResult(f.Bytes)
				if err != nil {
					return err
				}
				out.Kind = ComputerKindMessagesResult
				out.MessagesResult = &v
			}
		case 7:
			if f.WireType == wire.TypeBytes {
				v, err := unmarshalGrokBotUserComputerMessagesError(f.Bytes)
				if err != nil {
					return err
				}
				out.Kind = ComputerKindMessagesError
				out.MessagesError = &v
			}
		case 8:
			if f.WireType == wire.TypeBytes {
				v, err := unmarshalGrokBotUserComputerMessagesConsentResult(f.Bytes)
				if err != nil {
					return err
				}
				out.Kind = ComputerKindMessagesConsentResult
				out.MessagesConsentResult = &v
			}
		case 9:
			if f.WireType == wire.TypeBytes {
				v, err := unmarshalGrokBotUserComputerMessagesAccepted(f.Bytes)
				if err != nil {
					return err
				}
				out.Kind = ComputerKindMessagesAccepted
				out.MessagesAccepted = &v
			}
		}
		return nil
	})
	return out, err
}

// --- Response-frame payloads ---

func marshalGrokBotUserComputerClientMessage(m ComputerClientMessage) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, m.MessageJSON)
	return b
}

func unmarshalGrokBotUserComputerClientMessage(data []byte) (ComputerClientMessage, error) {
	var out ComputerClientMessage
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.MessageJSON = string(f.Bytes)
		}
		return nil
	})
	return out, err
}

func marshalGrokBotUserComputerControlMessage(m ComputerControlMessage) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, m.MessageJSON)
	if m.CwdState != nil {
		b = wire.AppendOptionalStringField(b, 2, *m.CwdState)
	}
	return b
}

func unmarshalGrokBotUserComputerControlMessage(data []byte) (ComputerControlMessage, error) {
	var out ComputerControlMessage
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.MessageJSON = string(f.Bytes)
		case 2:
			v := string(f.Bytes)
			out.CwdState = &v
		}
		return nil
	})
	return out, err
}

func marshalGrokBotUserComputerFile(f ComputerFile) []byte {
	var b []byte
	b = wire.AppendBytesField(b, 1, f.Data)
	b = wire.AppendUint32Field(b, 2, f.Seq)
	b = wire.AppendBoolField(b, 3, f.Last)
	return b
}

func unmarshalGrokBotUserComputerFile(data []byte) (ComputerFile, error) {
	var out ComputerFile
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.Data = append([]byte(nil), f.Bytes...)
		case 2:
			out.Seq = uint32(f.Varint)
		case 3:
			out.Last = f.Varint != 0
		}
		return nil
	})
	return out, err
}

func marshalGrokBotUserComputerFileError(e ComputerFileError) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, e.Error)
	return b
}

func unmarshalGrokBotUserComputerFileError(data []byte) (ComputerFileError, error) {
	var out ComputerFileError
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.Error = string(f.Bytes)
		}
		return nil
	})
	return out, err
}

func marshalGrokBotUserComputerMessagesResult(r ComputerMessagesResult) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, r.ResultJSON)
	return b
}

func unmarshalGrokBotUserComputerMessagesResult(data []byte) (ComputerMessagesResult, error) {
	var out ComputerMessagesResult
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.ResultJSON = string(f.Bytes)
		}
		return nil
	})
	return out, err
}

func marshalGrokBotUserComputerMessagesError(e ComputerMessagesError) []byte {
	var b []byte
	b = wire.AppendStringField(b, 1, e.Error)
	return b
}

func unmarshalGrokBotUserComputerMessagesError(data []byte) (ComputerMessagesError, error) {
	var out ComputerMessagesError
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.Error = string(f.Bytes)
		}
		return nil
	})
	return out, err
}

func marshalGrokBotUserComputerMessagesConsentResult(r ComputerMessagesConsentResult) []byte {
	var b []byte
	b = wire.AppendUint32Field(b, 1, r.Verdict)
	if r.Reason != nil {
		b = wire.AppendOptionalStringField(b, 2, *r.Reason)
	}
	return b
}

func unmarshalGrokBotUserComputerMessagesConsentResult(data []byte) (ComputerMessagesConsentResult, error) {
	var out ComputerMessagesConsentResult
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			out.Verdict = uint32(f.Varint)
		case 2:
			v := string(f.Bytes)
			out.Reason = &v
		}
		return nil
	})
	return out, err
}

func marshalGrokBotUserComputerMessagesAccepted(m ComputerMessagesAccepted) []byte {
	var b []byte
	return b
}

func unmarshalGrokBotUserComputerMessagesAccepted(data []byte) (ComputerMessagesAccepted, error) {
	var out ComputerMessagesAccepted
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		}
		return nil
	})
	return out, err
}
