package handler

import (
	"time"

	"github.com/tuth/backend/internal/config"
	"github.com/tuth/backend/internal/store"
	"github.com/tuth/backend/internal/utils"
)

type Handler struct {
	cfg       *config.Config
	store     *store.MemoryStore
	tokens    *utils.TokenManager
	startedAt time.Time
}

func New(cfg *config.Config, st *store.MemoryStore, tokens *utils.TokenManager) *Handler {
	return &Handler{
		cfg:       cfg,
		store:     st,
		tokens:    tokens,
		startedAt: time.Now(),
	}
}
