package store

import (
	"strings"
	"sync"
	"time"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/utils"
)

type User struct {
	ID           string
	Username     string
	Email        string
	PasswordHash string
	Role         string
	CreatedAt    time.Time
}

// MemoryStore is an in-memory user repository for development. Swap it for a
// database-backed implementation when persistence is needed.
type MemoryStore struct {
	mu         sync.RWMutex
	users      map[string]*User
	byEmail    map[string]string
	byUsername map[string]string
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		users:      make(map[string]*User),
		byEmail:    make(map[string]string),
		byUsername: make(map[string]string),
	}
}

func (s *MemoryStore) CreateUser(user *User) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	email := strings.ToLower(strings.TrimSpace(user.Email))
	usernameKey := strings.ToLower(strings.TrimSpace(user.Username))

	if _, exists := s.byEmail[email]; exists {
		return apperror.Conflict("email is already registered")
	}
	if _, exists := s.byUsername[usernameKey]; exists {
		return apperror.Conflict("username is already taken")
	}

	if user.ID == "" {
		user.ID = utils.NewID()
	}
	if user.Role == "" {
		user.Role = "user"
	}
	if user.CreatedAt.IsZero() {
		user.CreatedAt = time.Now().UTC()
	}
	user.Email = email
	user.Username = strings.TrimSpace(user.Username)

	stored := *user
	s.users[stored.ID] = &stored
	s.byEmail[email] = stored.ID
	s.byUsername[usernameKey] = stored.ID
	return nil
}

func (s *MemoryStore) FindByEmail(email string) (*User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	id, ok := s.byEmail[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return nil, false
	}
	return s.cloneByID(id)
}

func (s *MemoryStore) FindByID(id string) (*User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.cloneByID(id)
}

func (s *MemoryStore) cloneByID(id string) (*User, bool) {
	u, ok := s.users[id]
	if !ok {
		return nil, false
	}
	clone := *u
	return &clone, true
}
