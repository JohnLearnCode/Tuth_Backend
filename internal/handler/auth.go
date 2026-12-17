package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/identity"
	"github.com/tuth/backend/internal/reqctx"
	"github.com/tuth/backend/internal/store"
	"github.com/tuth/backend/internal/validate"
)

type registerRequest struct {
	Username string `json:"username" validate:"required,min=3,max=32,alphanum"`
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required,min=8,max=72"`
}

type loginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

type UserResponse struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type AuthResponse struct {
	User   UserResponse        `json:"user"`
	Tokens *identity.TokenPair `json:"tokens"`
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) error {
	var req registerRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	hash, err := identity.HashPassword(req.Password, h.cfg.Security.BcryptCost)
	if err != nil {
		return apperror.Internal(err)
	}

	user := &store.User{
		Username:     req.Username,
		Email:        req.Email,
		PasswordHash: hash,
	}
	if err := h.users.CreateUser(r.Context(), user); err != nil {
		return err
	}

	pair, err := h.tokens.GeneratePair(user.ID, user.Username, user.Role)
	if err != nil {
		return apperror.Internal(err)
	}

	httpx.Created(w, r, AuthResponse{User: toUserResponse(user), Tokens: pair})
	return nil
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) error {
	var req loginRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	user, err := h.users.FindByEmail(r.Context(), req.Email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return apperror.Unauthorized("invalid email or password")
		}
		return apperror.Internal(err)
	}
	if !identity.VerifyPassword(user.PasswordHash, req.Password) {
		return apperror.Unauthorized("invalid email or password")
	}

	pair, err := h.tokens.GeneratePair(user.ID, user.Username, user.Role)
	if err != nil {
		return apperror.Internal(err)
	}

	httpx.OK(w, r, AuthResponse{User: toUserResponse(user), Tokens: pair})
	return nil
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) error {
	var req refreshRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	claims, err := h.tokens.ParseRefresh(req.RefreshToken)
	if err != nil {
		return err
	}

	user, err := h.users.FindByID(r.Context(), claims.UserID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return apperror.Unauthorized("user no longer exists")
		}
		return apperror.Internal(err)
	}

	pair, err := h.tokens.GeneratePair(user.ID, user.Username, user.Role)
	if err != nil {
		return apperror.Internal(err)
	}

	httpx.OK(w, r, AuthResponse{User: toUserResponse(user), Tokens: pair})
	return nil
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) error {
	authUser, ok := reqctx.User(r.Context())
	if !ok {
		return apperror.Unauthorized("authentication required")
	}

	user, err := h.users.FindByID(r.Context(), authUser.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return apperror.Unauthorized("user no longer exists")
		}
		return apperror.Internal(err)
	}

	httpx.OK(w, r, toUserResponse(user))
	return nil
}

func toUserResponse(u *store.User) UserResponse {
	return UserResponse{
		ID:        u.ID,
		Username:  u.Username,
		Email:     u.Email,
		Role:      u.Role,
		CreatedAt: u.CreatedAt,
	}
}
