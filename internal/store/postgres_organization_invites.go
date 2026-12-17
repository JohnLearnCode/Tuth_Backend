package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/utils"
)

func (s *PostgresStore) CreateOrganizationInvite(ctx context.Context, invite *OrganizationInvite) error {
	if invite.ID == "" {
		invite.ID = utils.NewID()
	}
	invite.Email = strings.ToLower(strings.TrimSpace(invite.Email))
	if invite.Role == "" {
		invite.Role = "member"
	}
	now := time.Now().UTC()
	if invite.CreatedAt.IsZero() {
		invite.CreatedAt = now
	}

	err := s.pool.QueryRow(ctx, `
		INSERT INTO organization_invites (id, organization_id, email, role, token_hash, invited_by, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8)
		RETURNING created_at`,
		invite.ID, invite.OrganizationID, invite.Email, invite.Role, invite.TokenHash,
		invite.InvitedBy, invite.ExpiresAt, invite.CreatedAt,
	).Scan(&invite.CreatedAt)
	if err != nil {
		if conflict := uniqueViolation(err, map[string]string{
			"organization_invites_token_hash_key": "invite token already exists",
		}); conflict != nil {
			return conflict
		}
		if foreignKeyViolation(err) {
			return apperror.BadRequest("organization does not exist")
		}
		if checkViolation(err) {
			return apperror.BadRequest("invalid organization invite")
		}
		return fmt.Errorf("insert organization invite: %w", err)
	}
	return nil
}

func (s *PostgresStore) ListPendingOrganizationInvites(ctx context.Context, orgID string) ([]OrganizationInvite, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, organization_id, email, role, COALESCE(invited_by, ''), expires_at, accepted_at, created_at
		FROM organization_invites
		WHERE organization_id = $1 AND accepted_at IS NULL
		ORDER BY created_at DESC`, orgID)
	if err != nil {
		return nil, fmt.Errorf("list organization invites: %w", err)
	}
	defer rows.Close()

	invites := make([]OrganizationInvite, 0)
	for rows.Next() {
		var inv OrganizationInvite
		if err := rows.Scan(
			&inv.ID, &inv.OrganizationID, &inv.Email, &inv.Role, &inv.InvitedBy,
			&inv.ExpiresAt, &inv.AcceptedAt, &inv.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan organization invite: %w", err)
		}
		invites = append(invites, inv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate organization invites: %w", err)
	}
	return invites, nil
}

func (s *PostgresStore) DeleteOrganizationInvite(ctx context.Context, orgID, inviteID string) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM organization_invites
		WHERE id = $1 AND organization_id = $2 AND accepted_at IS NULL`, inviteID, orgID)
	if err != nil {
		return fmt.Errorf("delete organization invite: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) InviteByTokenHash(ctx context.Context, tokenHash string) (*OrganizationInvite, error) {
	var inv OrganizationInvite
	err := s.pool.QueryRow(ctx, `
		SELECT id, organization_id, email, role, COALESCE(invited_by, ''), expires_at, accepted_at, created_at
		FROM organization_invites
		WHERE token_hash = $1`, tokenHash,
	).Scan(
		&inv.ID, &inv.OrganizationID, &inv.Email, &inv.Role, &inv.InvitedBy,
		&inv.ExpiresAt, &inv.AcceptedAt, &inv.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("load organization invite: %w", err)
	}
	return &inv, nil
}

func (s *PostgresStore) AcceptOrganizationInvite(ctx context.Context, invite *OrganizationInvite, userID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin accept invite: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE organization_invites SET accepted_at = now()
		WHERE id = $1 AND accepted_at IS NULL`, invite.ID)
	if err != nil {
		return fmt.Errorf("mark organization invite accepted: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO organization_members (organization_id, user_id, role, status, joined_at)
		VALUES ($1, $2, $3, 'active', now())
		ON CONFLICT (organization_id, user_id) DO UPDATE SET
			role = EXCLUDED.role,
			status = 'active'`,
		invite.OrganizationID, userID, invite.Role,
	); err != nil {
		return fmt.Errorf("upsert organization member from invite: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit accept invite: %w", err)
	}
	return nil
}
