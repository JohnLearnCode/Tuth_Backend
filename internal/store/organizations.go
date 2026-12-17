package store

import (
	"context"
	"time"
)

type Organization struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	OwnerID   string    `json:"owner_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type OrganizationWithRole struct {
	Organization
	Role   string `json:"role"`
	Status string `json:"status"`
}

type OrganizationMember struct {
	OrganizationID string    `json:"organization_id"`
	UserID         string    `json:"user_id"`
	Role           string    `json:"role"`
	Status         string    `json:"status"`
	Username       string    `json:"username,omitempty"`
	Email          string    `json:"email,omitempty"`
	JoinedAt       time.Time `json:"joined_at"`
}

type OrganizationInvite struct {
	ID             string     `json:"id"`
	OrganizationID string     `json:"organization_id"`
	Email          string     `json:"email"`
	Role           string     `json:"role"`
	TokenHash      string     `json:"-"`
	InvitedBy      string     `json:"invited_by,omitempty"`
	ExpiresAt      time.Time  `json:"expires_at"`
	AcceptedAt     *time.Time `json:"accepted_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

type OrganizationStore interface {
	CreateOrganization(ctx context.Context, org *Organization) error
	OrganizationByID(ctx context.Context, id string) (*Organization, error)
	ListOrganizationsByUser(ctx context.Context, userID string) ([]OrganizationWithRole, error)
	UpdateOrganization(ctx context.Context, org *Organization) error
	DeleteOrganization(ctx context.Context, id string) error

	OrganizationMember(ctx context.Context, orgID, userID string) (*OrganizationMember, error)
	ListOrganizationMembers(ctx context.Context, orgID string) ([]OrganizationMember, error)
	UpdateOrganizationMemberRole(ctx context.Context, orgID, userID, role string) error
	RemoveOrganizationMember(ctx context.Context, orgID, userID string) error

	CreateOrganizationInvite(ctx context.Context, invite *OrganizationInvite) error
	ListPendingOrganizationInvites(ctx context.Context, orgID string) ([]OrganizationInvite, error)
	DeleteOrganizationInvite(ctx context.Context, orgID, inviteID string) error
	InviteByTokenHash(ctx context.Context, tokenHash string) (*OrganizationInvite, error)
	AcceptOrganizationInvite(ctx context.Context, invite *OrganizationInvite, userID string) error
}
