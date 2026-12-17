package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tuth/backend/internal/apperror"
)

func scanFriendshipJoined(row scanner) (*Friendship, error) {
	var (
		f                 Friendship
		otherID, username string
		email             string
	)
	err := row.Scan(
		&f.UserID, &f.FriendID, &f.Status, &f.CreatedAt, &f.UpdatedAt,
		&otherID, &username, &email,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("scan friendship: %w", err)
	}
	f.OtherUserID = otherID
	f.OtherUsername = username
	f.OtherEmail = email
	return &f, nil
}

func (s *PostgresStore) CreateFriendshipRequest(ctx context.Context, userID, friendID string) (*Friendship, error) {
	f := &Friendship{UserID: userID, FriendID: friendID, Status: "pending"}
	now := time.Now().UTC()
	f.CreatedAt = now
	f.UpdatedAt = now

	err := s.pool.QueryRow(ctx, `
		INSERT INTO friendships (user_id, friend_id, status, created_at, updated_at)
		VALUES ($1, $2, 'pending', $3, $4)
		RETURNING created_at, updated_at`,
		userID, friendID, f.CreatedAt, f.UpdatedAt,
	).Scan(&f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		if conflict := uniqueViolation(err, map[string]string{
			"friendships_pkey": "friend request already exists or you are already friends",
		}); conflict != nil {
			return nil, conflict
		}
		if foreignKeyViolation(err) {
			return nil, apperror.BadRequest("user does not exist")
		}
		if checkViolation(err) {
			return nil, apperror.BadRequest("cannot add yourself as a friend")
		}
		return nil, fmt.Errorf("insert friendship: %w", err)
	}
	return f, nil
}

func (s *PostgresStore) FriendshipBetween(ctx context.Context, userID, otherID string) (*Friendship, error) {
	var f Friendship
	err := s.pool.QueryRow(ctx, `
		SELECT user_id, friend_id, status, created_at, updated_at
		FROM friendships
		WHERE (user_id = $1 AND friend_id = $2) OR (user_id = $2 AND friend_id = $1)
		LIMIT 1`, userID, otherID,
	).Scan(&f.UserID, &f.FriendID, &f.Status, &f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("load friendship: %w", err)
	}
	return &f, nil
}

func (s *PostgresStore) ListFriends(ctx context.Context, userID string) ([]Friendship, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT f.user_id, f.friend_id, f.status, f.created_at, f.updated_at, u.id, u.username, u.email
		FROM friendships f
		JOIN users u ON u.id = CASE WHEN f.user_id = $1 THEN f.friend_id ELSE f.user_id END
		WHERE f.status = 'accepted'
		  AND (f.user_id = $1 OR f.friend_id = $1)
		ORDER BY f.updated_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list friends: %w", err)
	}
	defer rows.Close()

	friends := make([]Friendship, 0)
	for rows.Next() {
		f, err := scanFriendshipJoined(rows)
		if err != nil {
			return nil, err
		}
		friends = append(friends, *f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate friends: %w", err)
	}
	return friends, nil
}

func (s *PostgresStore) ListIncomingFriendRequests(ctx context.Context, userID string) ([]Friendship, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT f.user_id, f.friend_id, f.status, f.created_at, f.updated_at, u.id, u.username, u.email
		FROM friendships f
		JOIN users u ON u.id = f.user_id
		WHERE f.friend_id = $1 AND f.status = 'pending'
		ORDER BY f.created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list friend requests: %w", err)
	}
	defer rows.Close()

	requests := make([]Friendship, 0)
	for rows.Next() {
		f, err := scanFriendshipJoined(rows)
		if err != nil {
			return nil, err
		}
		requests = append(requests, *f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate friend requests: %w", err)
	}
	return requests, nil
}

// AcceptFriendRequest accepts a pending request sent from requesterID to userID.
func (s *PostgresStore) AcceptFriendRequest(ctx context.Context, userID, requesterID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE friendships SET status = 'accepted'
		WHERE user_id = $1 AND friend_id = $2 AND status = 'pending'`, requesterID, userID)
	if err != nil {
		return fmt.Errorf("accept friend request: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) DeleteFriendship(ctx context.Context, userID, otherID string) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM friendships
		WHERE (user_id = $1 AND friend_id = $2) OR (user_id = $2 AND friend_id = $1)`,
		userID, otherID)
	if err != nil {
		return fmt.Errorf("delete friendship: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
