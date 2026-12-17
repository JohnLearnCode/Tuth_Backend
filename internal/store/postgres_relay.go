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

const relayRegionColumns = `code, name, COALESCE(continent, ''), enabled, created_at`

const relayNodeColumns = `id, region_code, hostname, COALESCE(public_ip::text, ''), port, status,
	capacity, active_sessions, last_heartbeat_at, created_at, updated_at`

func scanRelayRegion(row scanner) (*RelayRegion, error) {
	var r RelayRegion
	err := row.Scan(&r.Code, &r.Name, &r.Continent, &r.Enabled, &r.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("scan relay region: %w", err)
	}
	return &r, nil
}

func scanRelayNode(row scanner) (*RelayNode, error) {
	var n RelayNode
	err := row.Scan(
		&n.ID, &n.RegionCode, &n.Hostname, &n.PublicIP, &n.Port, &n.Status,
		&n.Capacity, &n.ActiveSessions, &n.LastHeartbeatAt, &n.CreatedAt, &n.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("scan relay node: %w", err)
	}
	return &n, nil
}

func (s *PostgresStore) CreateRelayRegion(ctx context.Context, region *RelayRegion) error {
	region.Code = strings.ToLower(strings.TrimSpace(region.Code))
	region.Name = strings.TrimSpace(region.Name)
	if region.CreatedAt.IsZero() {
		region.CreatedAt = time.Now().UTC()
	}

	err := s.pool.QueryRow(ctx, `
		INSERT INTO relay_regions (code, name, continent, enabled, created_at)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5)
		RETURNING created_at`,
		region.Code, region.Name, region.Continent, region.Enabled, region.CreatedAt,
	).Scan(&region.CreatedAt)
	if err != nil {
		if conflict := uniqueViolation(err, map[string]string{
			"relay_regions_pkey": "relay region code already exists",
		}); conflict != nil {
			return conflict
		}
		return fmt.Errorf("insert relay region: %w", err)
	}
	return nil
}

func (s *PostgresStore) ListRelayRegions(ctx context.Context, onlyEnabled bool) ([]RelayRegion, error) {
	query := `SELECT ` + relayRegionColumns + ` FROM relay_regions`
	if onlyEnabled {
		query += ` WHERE enabled = true`
	}
	query += ` ORDER BY code ASC`

	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list relay regions: %w", err)
	}
	defer rows.Close()

	regions := make([]RelayRegion, 0)
	for rows.Next() {
		r, err := scanRelayRegion(rows)
		if err != nil {
			return nil, err
		}
		regions = append(regions, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate relay regions: %w", err)
	}
	return regions, nil
}

func (s *PostgresStore) RelayRegionByCode(ctx context.Context, code string) (*RelayRegion, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+relayRegionColumns+` FROM relay_regions WHERE code = $1`,
		strings.ToLower(strings.TrimSpace(code)))
	return scanRelayRegion(row)
}

func (s *PostgresStore) CreateRelayNode(ctx context.Context, node *RelayNode) error {
	if node.ID == "" {
		node.ID = utils.NewID()
	}
	if node.Port == 0 {
		node.Port = 3478
	}
	if node.Status == "" {
		node.Status = "offline"
	}
	if node.Capacity == 0 {
		node.Capacity = 1000
	}
	now := time.Now().UTC()
	if node.CreatedAt.IsZero() {
		node.CreatedAt = now
	}
	if node.UpdatedAt.IsZero() {
		node.UpdatedAt = now
	}

	err := s.pool.QueryRow(ctx, `
		INSERT INTO relay_nodes (
			id, region_code, hostname, public_ip, port, status, capacity,
			active_sessions, last_heartbeat_at, created_at, updated_at
		) VALUES (
			$1, $2, $3, NULLIF($4, '')::inet, $5, $6, $7, $8, $9, $10, $11
		)
		RETURNING created_at, updated_at`,
		node.ID, node.RegionCode, node.Hostname, node.PublicIP, node.Port, node.Status,
		node.Capacity, node.ActiveSessions, node.LastHeartbeatAt, node.CreatedAt, node.UpdatedAt,
	).Scan(&node.CreatedAt, &node.UpdatedAt)
	if err != nil {
		if conflict := uniqueViolation(err, map[string]string{
			"relay_nodes_hostname_key": "relay node hostname already exists",
			"relay_nodes_pkey":         "relay node already exists",
		}); conflict != nil {
			return conflict
		}
		if foreignKeyViolation(err) {
			return apperror.BadRequest("relay region does not exist")
		}
		if checkViolation(err) {
			return apperror.BadRequest("invalid relay node")
		}
		return fmt.Errorf("insert relay node: %w", err)
	}
	return nil
}

func (s *PostgresStore) ListRelayNodes(ctx context.Context, regionCode string) ([]RelayNode, error) {
	query := `SELECT ` + relayNodeColumns + ` FROM relay_nodes`
	args := make([]any, 0, 1)
	if regionCode != "" {
		query += ` WHERE region_code = $1`
		args = append(args, strings.ToLower(strings.TrimSpace(regionCode)))
	}
	query += ` ORDER BY region_code ASC, hostname ASC`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list relay nodes: %w", err)
	}
	defer rows.Close()

	nodes := make([]RelayNode, 0)
	for rows.Next() {
		n, err := scanRelayNode(rows)
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, *n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate relay nodes: %w", err)
	}
	return nodes, nil
}

func (s *PostgresStore) RelayNodeByID(ctx context.Context, id string) (*RelayNode, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+relayNodeColumns+` FROM relay_nodes WHERE id = $1`, id)
	return scanRelayNode(row)
}

func (s *PostgresStore) UpdateRelayNode(ctx context.Context, node *RelayNode) error {
	err := s.pool.QueryRow(ctx, `
		UPDATE relay_nodes SET
			status = $2,
			capacity = $3,
			active_sessions = $4,
			last_heartbeat_at = $5
		WHERE id = $1
		RETURNING updated_at`,
		node.ID, node.Status, node.Capacity, node.ActiveSessions, node.LastHeartbeatAt,
	).Scan(&node.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if checkViolation(err) {
			return apperror.BadRequest("invalid relay node state")
		}
		return fmt.Errorf("update relay node: %w", err)
	}
	return nil
}
