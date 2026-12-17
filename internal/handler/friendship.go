package handler

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/store"
	"github.com/tuth/backend/internal/validate"
)

type friendRequestBody struct {
	Username string `json:"username" validate:"required,min=3,max=32"`
}

func (h *Handler) CreateFriendRequest(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	var req friendRequestBody
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	target, err := h.users.FindByUsername(r.Context(), req.Username)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return apperror.NotFound("user not found")
		}
		return apperror.Internal(err)
	}
	if target.ID == user.ID {
		return apperror.BadRequest("cannot add yourself as a friend")
	}

	existing, err := h.friendships.FriendshipBetween(r.Context(), user.ID, target.ID)
	if err == nil {
		switch existing.Status {
		case "accepted":
			return apperror.Conflict("you are already friends")
		case "blocked":
			return apperror.Conflict("friendship is blocked")
		default:
			if existing.FriendID == user.ID {
				// The other user already sent us a pending request: auto-accept.
				if err := h.friendships.AcceptFriendRequest(r.Context(), user.ID, target.ID); err != nil {
					return mapStoreError(err, "friend request not found")
				}
				existing.Status = "accepted"
				existing.OtherUserID = target.ID
				existing.OtherUsername = target.Username
				existing.OtherEmail = target.Email

				h.auditUser(r, user, "", "friend.accept", "user", target.ID, nil)
				httpx.OK(w, r, existing)
				return nil
			}
			return apperror.Conflict("friend request already sent")
		}
	}
	if !errors.Is(err, store.ErrNotFound) {
		return apperror.Internal(err)
	}

	friendship, err := h.friendships.CreateFriendshipRequest(r.Context(), user.ID, target.ID)
	if err != nil {
		return asAppError(err)
	}
	friendship.OtherUserID = target.ID
	friendship.OtherUsername = target.Username
	friendship.OtherEmail = target.Email

	h.auditUser(r, user, "", "friend.request", "user", target.ID, nil)
	httpx.Created(w, r, friendship)
	return nil
}

func (h *Handler) ListFriends(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	friends, err := h.friendships.ListFriends(r.Context(), user.ID)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, friends)
	return nil
}

func (h *Handler) ListIncomingFriendRequests(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	requests, err := h.friendships.ListIncomingFriendRequests(r.Context(), user.ID)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, requests)
	return nil
}

func (h *Handler) AcceptFriendRequest(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	requesterID := chi.URLParam(r, "userId")
	if err := h.friendships.AcceptFriendRequest(r.Context(), user.ID, requesterID); err != nil {
		return mapStoreError(err, "friend request not found")
	}

	h.auditUser(r, user, "", "friend.accept", "user", requesterID, nil)
	httpx.OK(w, r, map[string]string{"status": "accepted"})
	return nil
}

func (h *Handler) DeleteFriendship(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	otherID := chi.URLParam(r, "userId")
	if err := h.friendships.DeleteFriendship(r.Context(), user.ID, otherID); err != nil {
		return mapStoreError(err, "friendship not found")
	}

	h.auditUser(r, user, "", "friend.remove", "user", otherID, nil)
	httpx.NoContent(w)
	return nil
}
