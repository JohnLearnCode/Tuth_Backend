package store

import (
	"context"
	"time"
)

type Friendship struct {
	UserID        string    `json:"user_id,omitempty"`
	FriendID      string    `json:"friend_id,omitempty"`
	Status        string    `json:"status"`
	OtherUserID   string    `json:"other_user_id,omitempty"`
	OtherUsername string    `json:"other_username,omitempty"`
	OtherEmail    string    `json:"other_email,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type FriendshipStore interface {
	CreateFriendshipRequest(ctx context.Context, userID, friendID string) (*Friendship, error)
	FriendshipBetween(ctx context.Context, userID, otherID string) (*Friendship, error)
	ListFriends(ctx context.Context, userID string) ([]Friendship, error)
	ListIncomingFriendRequests(ctx context.Context, userID string) ([]Friendship, error)
	AcceptFriendRequest(ctx context.Context, userID, requesterID string) error
	DeleteFriendship(ctx context.Context, userID, otherID string) error
}
