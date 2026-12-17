package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/reqctx"
	"github.com/tuth/backend/internal/store"
	"github.com/tuth/backend/internal/utils"
	"github.com/tuth/backend/internal/validate"
)

type createSessionRequest struct {
	HostDeviceID  string `json:"host_device_id" validate:"required"`
	Permission    string `json:"permission" validate:"omitempty,oneof=view control"`
	ClientName    string `json:"client_name" validate:"omitempty,max=120"`
	ClientVersion string `json:"client_version" validate:"omitempty,max=32"`
}

type connectSessionRequest struct {
	Transport       string `json:"transport" validate:"omitempty,oneof=p2p relay"`
	RelayRegionCode string `json:"relay_region_code" validate:"omitempty,max=16"`
	RelayNodeID     string `json:"relay_node_id" validate:"omitempty"`
}

type endSessionRequest struct {
	EndReason       string   `json:"end_reason" validate:"omitempty,max=32"`
	DurationSeconds *int     `json:"duration_seconds"`
	AvgFPS          *float64 `json:"avg_fps"`
	AvgBitrateKbps  *int     `json:"avg_bitrate_kbps"`
	AvgRTTMs        *float64 `json:"avg_rtt_ms"`
	PacketLossPct   *float64 `json:"packet_loss_pct"`
	BytesSent       *int64   `json:"bytes_sent"`
	BytesReceived   *int64   `json:"bytes_received"`
	VideoCodec      string   `json:"video_codec" validate:"omitempty,max=32"`
	Resolution      string   `json:"resolution" validate:"omitempty,max=16"`
}

func validateSessionMetrics(req *endSessionRequest) error {
	details := map[string]string{}
	if req.DurationSeconds != nil && *req.DurationSeconds < 0 {
		details["duration_seconds"] = "must be at least 0"
	}
	if req.AvgFPS != nil && *req.AvgFPS < 0 {
		details["avg_fps"] = "must be at least 0"
	}
	if req.AvgBitrateKbps != nil && *req.AvgBitrateKbps < 0 {
		details["avg_bitrate_kbps"] = "must be at least 0"
	}
	if req.AvgRTTMs != nil && *req.AvgRTTMs < 0 {
		details["avg_rtt_ms"] = "must be at least 0"
	}
	if req.PacketLossPct != nil && (*req.PacketLossPct < 0 || *req.PacketLossPct > 100) {
		details["packet_loss_pct"] = "must be between 0 and 100"
	}
	if req.BytesSent != nil && *req.BytesSent < 0 {
		details["bytes_sent"] = "must be at least 0"
	}
	if req.BytesReceived != nil && *req.BytesReceived < 0 {
		details["bytes_received"] = "must be at least 0"
	}
	if len(details) > 0 {
		return apperror.Validation(details)
	}
	return nil
}

func (h *Handler) loadSession(ctx context.Context, id string) (*store.RemoteSession, error) {
	session, err := h.sessions.SessionByID(ctx, id)
	if err != nil {
		return nil, mapStoreError(err, "session not found")
	}
	return session, nil
}

// sessionRoles reports whether the caller is the session guest and/or a host
// (device owner, organization owner/admin, or device admin).
func (h *Handler) sessionRoles(ctx context.Context, user reqctx.AuthUser, session *store.RemoteSession) (guest, host bool, err error) {
	guest = session.GuestUserID != "" && session.GuestUserID == user.ID

	device, err := h.devices.DeviceByID(ctx, session.HostDeviceID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return guest, false, nil
		}
		return guest, false, apperror.Internal(err)
	}
	if device.OwnerID == user.ID {
		return guest, true, nil
	}
	if device.OrganizationID != "" {
		member, err := h.organizations.OrganizationMember(ctx, device.OrganizationID, user.ID)
		if err == nil && member.Status == "active" && (member.Role == "owner" || member.Role == "admin") {
			return guest, true, nil
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return guest, false, apperror.Internal(err)
		}
	}
	return guest, false, nil
}

func (h *Handler) CreateSession(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	var req createSessionRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	permission := req.Permission
	if permission == "" {
		permission = "control"
	}

	device, err := h.loadDevice(r.Context(), req.HostDeviceID)
	if err != nil {
		return err
	}

	access, _, err := h.devicePermission(r.Context(), user, device)
	if err != nil {
		return err
	}
	if permission == "control" && access == "view" {
		return apperror.Forbidden("you only have view access to this device")
	}

	session := &store.RemoteSession{
		ID:             utils.NewID(),
		HostDeviceID:   device.ID,
		HostDeviceName: device.Name,
		GuestUserID:    user.ID,
		GuestUsername:  user.Username,
		OrganizationID: device.OrganizationID,
		Permission:     permission,
		Status:         "pending",
		ClientName:     req.ClientName,
		ClientVersion:  req.ClientVersion,
		GuestIP:        requestIP(r),
	}
	if err := h.sessions.CreateSession(r.Context(), session); err != nil {
		return asAppError(err)
	}

	if err := h.sessions.AddSessionEvent(r.Context(), session.ID, "requested", map[string]any{
		"permission":    permission,
		"guest_user_id": user.ID,
	}); err != nil {
		return asAppError(err)
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: device.OrganizationID,
		Action:         "session.request",
		ResourceType:   "session",
		ResourceID:     session.ID,
	}, map[string]any{"host_device_id": device.ID, "permission": permission})

	httpx.Created(w, r, session)
	return nil
}

func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	limit := queryLimit(r, 50, 200)
	sessions, err := h.sessions.ListSessionsForUser(r.Context(), user.ID, limit)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, sessions)
	return nil
}

func (h *Handler) GetSession(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	session, err := h.loadSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}

	guest, host, err := h.sessionRoles(r.Context(), user, session)
	if err != nil {
		return err
	}
	if !guest && !host {
		return apperror.Forbidden("you are not a participant of this session")
	}

	httpx.OK(w, r, session)
	return nil
}

func (h *Handler) AcceptSession(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	session, err := h.loadSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}

	_, host, err := h.sessionRoles(r.Context(), user, session)
	if err != nil {
		return err
	}
	if !host {
		return apperror.Forbidden("only the host can accept a session")
	}
	if session.Status != "pending" {
		return apperror.BadRequest("session is not pending")
	}

	session.Status = "accepted"
	if err := h.sessions.UpdateSession(r.Context(), session); err != nil {
		return mapStoreError(err, "session not found")
	}
	if err := h.sessions.AddSessionEvent(r.Context(), session.ID, "accepted", map[string]any{"by": user.ID}); err != nil {
		return asAppError(err)
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: session.OrganizationID,
		Action:         "session.accept",
		ResourceType:   "session",
		ResourceID:     session.ID,
	}, nil)

	httpx.OK(w, r, session)
	return nil
}

func (h *Handler) DenySession(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	session, err := h.loadSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}

	_, host, err := h.sessionRoles(r.Context(), user, session)
	if err != nil {
		return err
	}
	if !host {
		return apperror.Forbidden("only the host can deny a session")
	}
	if session.Status != "pending" {
		return apperror.BadRequest("session is not pending")
	}

	now := time.Now().UTC()
	session.Status = "denied"
	session.EndReason = "host_denied"
	session.EndedAt = &now
	if err := h.sessions.UpdateSession(r.Context(), session); err != nil {
		return mapStoreError(err, "session not found")
	}
	if err := h.sessions.AddSessionEvent(r.Context(), session.ID, "denied", map[string]any{"by": user.ID}); err != nil {
		return asAppError(err)
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: session.OrganizationID,
		Action:         "session.deny",
		ResourceType:   "session",
		ResourceID:     session.ID,
	}, nil)

	httpx.OK(w, r, session)
	return nil
}

func (h *Handler) ConnectSession(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	session, err := h.loadSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if session.GuestUserID != user.ID {
		return apperror.Forbidden("only the invited guest can connect")
	}
	if session.Status != "accepted" {
		return apperror.BadRequest("session must be accepted before connecting")
	}

	var req connectSessionRequest
	if err := httpx.DecodeJSONOptional(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	transport := req.Transport
	if transport == "" {
		transport = "p2p"
	}

	switch transport {
	case "relay":
		switch {
		case req.RelayNodeID != "":
			node, err := h.relay.RelayNodeByID(r.Context(), req.RelayNodeID)
			if err != nil {
				return mapStoreError(err, "relay node not found")
			}
			if req.RelayRegionCode != "" && !strings.EqualFold(req.RelayRegionCode, node.RegionCode) {
				return apperror.BadRequest("relay region does not match the relay node")
			}
			if node.Status != "online" {
				return apperror.BadRequest("relay node is not online")
			}
			session.RelayNodeID = node.ID
			session.RelayRegionCode = node.RegionCode
		case req.RelayRegionCode != "":
			region, err := h.relay.RelayRegionByCode(r.Context(), req.RelayRegionCode)
			if err != nil {
				return mapStoreError(err, "relay region not found")
			}
			if !region.Enabled {
				return apperror.BadRequest("relay region is disabled")
			}
			session.RelayRegionCode = region.Code
			session.RelayNodeID = ""
		default:
			return apperror.BadRequest("relay transport requires relay_node_id or relay_region_code")
		}
	case "p2p":
		session.RelayNodeID = ""
		session.RelayRegionCode = ""
	}

	now := time.Now().UTC()
	session.Transport = transport
	session.Status = "active"
	session.ConnectedAt = &now

	if err := h.sessions.UpdateSession(r.Context(), session); err != nil {
		return mapStoreError(err, "session not found")
	}
	if err := h.sessions.AddSessionEvent(r.Context(), session.ID, "connected", map[string]any{
		"transport":         transport,
		"relay_region_code": session.RelayRegionCode,
		"relay_node_id":     session.RelayNodeID,
	}); err != nil {
		return asAppError(err)
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: session.OrganizationID,
		Action:         "session.connect",
		ResourceType:   "session",
		ResourceID:     session.ID,
	}, map[string]any{"transport": transport})

	httpx.OK(w, r, session)
	return nil
}

func (h *Handler) EndSession(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	session, err := h.loadSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}

	guest, host, err := h.sessionRoles(r.Context(), user, session)
	if err != nil {
		return err
	}
	if !guest && !host {
		return apperror.Forbidden("you are not a participant of this session")
	}
	if session.Status == "ended" || session.Status == "denied" || session.Status == "failed" {
		return apperror.BadRequest("session has already ended")
	}

	var req endSessionRequest
	if err := httpx.DecodeJSONOptional(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}
	if err := validateSessionMetrics(&req); err != nil {
		return err
	}

	now := time.Now().UTC()
	session.Status = "ended"
	if req.EndReason != "" {
		session.EndReason = req.EndReason
	} else {
		session.EndReason = "user_closed"
	}
	session.EndedAt = &now

	if req.DurationSeconds != nil {
		session.DurationSeconds = *req.DurationSeconds
	} else if session.ConnectedAt != nil {
		elapsed := int(now.Sub(*session.ConnectedAt).Seconds())
		if elapsed < 0 {
			elapsed = 0
		}
		session.DurationSeconds = elapsed
	}
	if req.AvgFPS != nil {
		session.AvgFPS = *req.AvgFPS
	}
	if req.AvgBitrateKbps != nil {
		session.AvgBitrateKbps = *req.AvgBitrateKbps
	}
	if req.AvgRTTMs != nil {
		session.AvgRTTMs = *req.AvgRTTMs
	}
	if req.PacketLossPct != nil {
		session.PacketLossPct = *req.PacketLossPct
	}
	if req.BytesSent != nil {
		session.BytesSent = *req.BytesSent
	}
	if req.BytesReceived != nil {
		session.BytesReceived = *req.BytesReceived
	}
	if req.VideoCodec != "" {
		session.VideoCodec = req.VideoCodec
	}
	if req.Resolution != "" {
		session.Resolution = req.Resolution
	}

	if err := h.sessions.UpdateSession(r.Context(), session); err != nil {
		return mapStoreError(err, "session not found")
	}
	if err := h.sessions.AddSessionEvent(r.Context(), session.ID, "ended", map[string]any{
		"end_reason":       session.EndReason,
		"duration_seconds": session.DurationSeconds,
	}); err != nil {
		return asAppError(err)
	}

	h.writeAudit(r, store.AuditLog{
		ActorUserID:    user.ID,
		OrganizationID: session.OrganizationID,
		Action:         "session.end",
		ResourceType:   "session",
		ResourceID:     session.ID,
	}, map[string]any{"end_reason": session.EndReason, "duration_seconds": session.DurationSeconds})

	httpx.OK(w, r, session)
	return nil
}

func (h *Handler) ListSessionEvents(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	session, err := h.loadSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}

	guest, host, err := h.sessionRoles(r.Context(), user, session)
	if err != nil {
		return err
	}
	if !guest && !host {
		return apperror.Forbidden("you are not a participant of this session")
	}

	limit := queryLimit(r, 100, 500)
	events, err := h.sessions.ListSessionEvents(r.Context(), session.ID, limit)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, events)
	return nil
}
