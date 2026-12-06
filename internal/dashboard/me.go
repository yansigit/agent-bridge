package dashboard

import (
	"context"

	"agent-bridge/internal/wire"
)

// MeRequest maps to aiserver.v1.GetMeRequest. Optional fields are emitted
// only when their pointers are non-nil, and even then unconditionally.
type MeRequest struct {
	TeamID                 *int32
	SourceSiteHostname     *string
	IncludeMobileAppStatus *bool
}

// MarshalProto serializes MeRequest in proto3 wire format.
func (r MeRequest) MarshalProto() []byte {
	var b []byte
	if r.TeamID != nil {
		b = wire.AppendOptionalInt64Field(b, 1, int64(*r.TeamID))
	}
	if r.SourceSiteHostname != nil {
		b = wire.AppendOptionalStringField(b, 2, *r.SourceSiteHostname)
	}
	if r.IncludeMobileAppStatus != nil {
		b = wire.AppendOptionalBoolField(b, 3, *r.IncludeMobileAppStatus)
	}
	return b
}

// Me maps to aiserver.v1.GetMeResponse. AuthID and UserID are non-optional
// scalars; every other field keeps its optional presence via pointers.
type Me struct {
	AuthID                                   string  `json:"auth_id"`
	UserID                                   int32   `json:"user_id"`
	Email                                    *string `json:"email,omitempty"`
	FirstName                                *string `json:"first_name,omitempty"`
	LastName                                 *string `json:"last_name,omitempty"`
	WorkosID                                 *string `json:"workos_id,omitempty"`
	TeamID                                   *int32  `json:"team_id,omitempty"`
	CreatedAt                                *string `json:"created_at,omitempty"`
	IsEnterpriseUser                         *bool   `json:"is_enterprise_user,omitempty"`
	TeamName                                 *string `json:"team_name,omitempty"`
	EmailDomainType                          *string `json:"email_domain_type,omitempty"`
	Country                                  *string `json:"country,omitempty"`
	ProfilePictureURL                        *string `json:"profile_picture_url,omitempty"`
	CursorReviewOnboardingUseCursorGithubApp *bool   `json:"cursor_review_onboarding_use_cursor_github_app,omitempty"`
	OrganizationID                           *int64  `json:"organization_id,omitempty"`
	OrganizationPublicID                     *string `json:"organization_public_id,omitempty"`
	IsTeamAdmin                              *bool   `json:"is_team_admin,omitempty"`
	HasActiveMobileSession                   *bool   `json:"has_active_mobile_session,omitempty"`
	PublicUserID                             *string `json:"public_user_id,omitempty"`
}

func unmarshalMe(data []byte) (Me, error) {
	var out Me
	err := wire.Decode(data, func(f wire.Field) error {
		switch f.Num {
		case 1:
			if f.WireType == wire.TypeBytes {
				out.AuthID = string(f.Bytes)
			}
		case 2:
			if f.WireType == wire.TypeVarint {
				out.UserID = wire.Int32(f)
			}
		case 3:
			if f.WireType == wire.TypeBytes {
				v := string(f.Bytes)
				out.Email = &v
			}
		case 4:
			if f.WireType == wire.TypeBytes {
				v := string(f.Bytes)
				out.FirstName = &v
			}
		case 5:
			if f.WireType == wire.TypeBytes {
				v := string(f.Bytes)
				out.LastName = &v
			}
		case 6:
			if f.WireType == wire.TypeBytes {
				v := string(f.Bytes)
				out.WorkosID = &v
			}
		case 7:
			if f.WireType == wire.TypeVarint {
				v := wire.Int32(f)
				out.TeamID = &v
			}
		case 8:
			if f.WireType == wire.TypeBytes {
				v := string(f.Bytes)
				out.CreatedAt = &v
			}
		case 9:
			if f.WireType == wire.TypeVarint {
				v := f.Varint != 0
				out.IsEnterpriseUser = &v
			}
		case 10:
			if f.WireType == wire.TypeBytes {
				v := string(f.Bytes)
				out.TeamName = &v
			}
		case 11:
			if f.WireType == wire.TypeBytes {
				v := string(f.Bytes)
				out.EmailDomainType = &v
			}
		case 12:
			if f.WireType == wire.TypeBytes {
				v := string(f.Bytes)
				out.Country = &v
			}
		case 13:
			if f.WireType == wire.TypeBytes {
				v := string(f.Bytes)
				out.ProfilePictureURL = &v
			}
		case 14:
			if f.WireType == wire.TypeVarint {
				v := f.Varint != 0
				out.CursorReviewOnboardingUseCursorGithubApp = &v
			}
		case 15:
			if f.WireType == wire.TypeVarint {
				v := wire.Int64(f)
				out.OrganizationID = &v
			}
		case 16:
			if f.WireType == wire.TypeBytes {
				v := string(f.Bytes)
				out.OrganizationPublicID = &v
			}
		case 17:
			if f.WireType == wire.TypeVarint {
				v := f.Varint != 0
				out.IsTeamAdmin = &v
			}
		case 18:
			if f.WireType == wire.TypeVarint {
				v := f.Varint != 0
				out.HasActiveMobileSession = &v
			}
		case 19:
			if f.WireType == wire.TypeBytes {
				v := string(f.Bytes)
				out.PublicUserID = &v
			}
		}
		return nil
	})
	return out, err
}

// GetMe calls DashboardService/GetMe.
func (c *Client) GetMe(ctx context.Context, req MeRequest) (Me, error) {
	raw, err := c.call(ctx, "GetMe", req.MarshalProto())
	if err != nil {
		return Me{}, err
	}
	me, err := unmarshalMe(raw)
	if err != nil {
		return Me{}, decodeErr("GetMe", err)
	}
	return me, nil
}
