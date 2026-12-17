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

func (s *PostgresStore) CreateOrganization(ctx context.Context, org *Organization) error {
	if org.ID == "" {
		org.ID = utils.NewID()
	}
	org.Slug = strings.ToLower(strings.TrimSpace(org.Slug))
	org.Name = strings.TrimSpace(org.Name)
	now := time.Now().UTC()
	if org.CreatedAt.IsZero() {
		org.CreatedAt = now
	}
	if org.UpdatedAt.IsZero() {
		org.UpdatedAt = now
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin create organization: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO organizations (id, name, slug, owner_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		org.ID, org.Name, org.Slug, org.OwnerID, org.CreatedAt, org.UpdatedAt,
	)
	if err != nil {
		if conflict := uniqueViolation(err, map[string]string{
			"organizations_slug_lower_unique": "organization slug is already taken",
		}); conflict != nil {
			return conflict
		}
		if foreignKeyViolation(err) {
			return apperror.BadRequest("owner does not exist")
		}
		return fmt.Errorf("insert organization: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO organization_members (organization_id, user_id, role, status, joined_at)
		VALUES ($1, $2, 'owner', 'active', now())`, org.ID, org.OwnerID,
	); err != nil {
		return fmt.Errorf("insert organization owner membership: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit create organization: %w", err)
	}
	return nil
}

func (s *PostgresStore) OrganizationByID(ctx context.Context, id string) (*Organization, error) {
	var org Organization
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, slug, owner_id, created_at, updated_at
		FROM organizations WHERE id = $1`, id,
	).Scan(&org.ID, &org.Name, &org.Slug, &org.OwnerID, &org.CreatedAt, &org.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("load organization: %w", err)
	}
	return &org, nil
}

func (s *PostgresStore) ListOrganizationsByUser(ctx context.Context, userID string) ([]OrganizationWithRole, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT o.id, o.name, o.slug, o.owner_id, o.created_at, o.updated_at, m.role, m.status
		FROM organizations o
		JOIN organization_members m ON m.organization_id = o.id
		WHERE m.user_id = $1 AND m.status = 'active'
		ORDER BY o.created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list organizations: %w", err)
	}
	defer rows.Close()

	orgs := make([]OrganizationWithRole, 0)
	for rows.Next() {
		var o OrganizationWithRole
		if err := rows.Scan(
			&o.ID, &o.Name, &o.Slug, &o.OwnerID, &o.CreatedAt, &o.UpdatedAt, &o.Role, &o.Status,
		); err != nil {
			return nil, fmt.Errorf("scan organization: %w", err)
		}
		orgs = append(orgs, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate organizations: %w", err)
	}
	return orgs, nil
}

func (s *PostgresStore) UpdateOrganization(ctx context.Context, org *Organization) error {
	org.Name = strings.TrimSpace(org.Name)
	org.Slug = strings.ToLower(strings.TrimSpace(org.Slug))

	err := s.pool.QueryRow(ctx, `
		UPDATE organizations SET name = $2, slug = $3
		WHERE id = $1
		RETURNING updated_at`, org.ID, org.Name, org.Slug,
	).Scan(&org.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if conflict := uniqueViolation(err, map[string]string{
			"organizations_slug_lower_unique": "organization slug is already taken",
		}); conflict != nil {
			return conflict
		}
		return fmt.Errorf("update organization: %w", err)
	}
	return nil
}

func (s *PostgresStore) DeleteOrganization(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete organization: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) OrganizationMember(ctx context.Context, orgID, userID string) (*OrganizationMember, error) {
	var m OrganizationMember
	err := s.pool.QueryRow(ctx, `
		SELECT m.organization_id, m.user_id, m.role, m.status, u.username, u.email, m.joined_at
		FROM organization_members m
		JOIN users u ON u.id = m.user_id
		WHERE m.organization_id = $1 AND m.user_id = $2`, orgID, userID,
	).Scan(&m.OrganizationID, &m.UserID, &m.Role, &m.Status, &m.Username, &m.Email, &m.JoinedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("load organization member: %w", err)
	}
	return &m, nil
}

func (s *PostgresStore) ListOrganizationMembers(ctx context.Context, orgID string) ([]OrganizationMember, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT m.organization_id, m.user_id, m.role, m.status, u.username, u.email, m.joined_at
		FROM organization_members m
		JOIN users u ON u.id = m.user_id
		WHERE m.organization_id = $1
		ORDER BY m.joined_at ASC`, orgID)
	if err != nil {
		return nil, fmt.Errorf("list organization members: %w", err)
	}
	defer rows.Close()

	members := make([]OrganizationMember, 0)
	for rows.Next() {
		var m OrganizationMember
		if err := rows.Scan(
			&m.OrganizationID, &m.UserID, &m.Role, &m.Status, &m.Username, &m.Email, &m.JoinedAt,
		); err != nil {
			return nil, fmt.Errorf("scan organization member: %w", err)
		}
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate organization members: %w", err)
	}
	return members, nil
}

func (s *PostgresStore) UpdateOrganizationMemberRole(ctx context.Context, orgID, userID, role string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE organization_members SET role = $3
		WHERE organization_id = $1 AND user_id = $2`, orgID, userID, role)
	if err != nil {
		if checkViolation(err) {
			return apperror.BadRequest("invalid organization role")
		}
		return fmt.Errorf("update organization member role: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) RemoveOrganizationMember(ctx context.Context, orgID, userID string) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM organization_members WHERE organization_id = $1 AND user_id = $2`, orgID, userID)
	if err != nil {
		return fmt.Errorf("remove organization member: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
