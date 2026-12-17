package handler

import (
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/tuth/backend/internal/apperror"
	"github.com/tuth/backend/internal/httpx"
	"github.com/tuth/backend/internal/store"
	"github.com/tuth/backend/internal/utils"
	"github.com/tuth/backend/internal/validate"
)

var relayCodePattern = regexp.MustCompile(`^[a-z0-9-]{2,16}$`)

type createRelayRegionRequest struct {
	Code      string `json:"code" validate:"required,min=2,max=16"`
	Name      string `json:"name" validate:"required,min=1,max=64"`
	Continent string `json:"continent" validate:"omitempty,max=16"`
}

type createRelayNodeRequest struct {
	RegionCode string `json:"region_code" validate:"required,max=16"`
	Hostname   string `json:"hostname" validate:"required,max=255"`
	PublicIP   string `json:"public_ip" validate:"omitempty"`
	Port       int    `json:"port" validate:"omitempty,min=1,max=65535"`
	Capacity   int    `json:"capacity" validate:"omitempty,min=1"`
}

type updateRelayNodeRequest struct {
	Status         string `json:"status" validate:"omitempty,oneof=online offline maintenance draining"`
	Capacity       *int   `json:"capacity"`
	ActiveSessions *int   `json:"active_sessions"`
}

func (h *Handler) ListRelayRegions(w http.ResponseWriter, r *http.Request) error {
	regions, err := h.relay.ListRelayRegions(r.Context(), true)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, regions)
	return nil
}

func (h *Handler) ListRelayNodes(w http.ResponseWriter, r *http.Request) error {
	regionCode := strings.TrimSpace(r.URL.Query().Get("region"))
	nodes, err := h.relay.ListRelayNodes(r.Context(), regionCode)
	if err != nil {
		return asAppError(err)
	}
	httpx.OK(w, r, nodes)
	return nil
}

func (h *Handler) AdminCreateRelayRegion(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	var req createRelayRegionRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	code := strings.ToLower(strings.TrimSpace(req.Code))
	if !relayCodePattern.MatchString(code) {
		return apperror.Validation(map[string]string{
			"code": "must contain only lowercase letters, numbers and hyphens",
		})
	}

	region := &store.RelayRegion{
		Code:      code,
		Name:      strings.TrimSpace(req.Name),
		Continent: strings.TrimSpace(req.Continent),
		Enabled:   true,
	}
	if err := h.relay.CreateRelayRegion(r.Context(), region); err != nil {
		return asAppError(err)
	}

	h.auditUser(r, user, "", "relay.region.create", "relay_region", region.Code, nil)
	httpx.Created(w, r, region)
	return nil
}

func (h *Handler) AdminCreateRelayNode(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	var req createRelayNodeRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	publicIP := strings.TrimSpace(req.PublicIP)
	if publicIP != "" && net.ParseIP(publicIP) == nil {
		return apperror.Validation(map[string]string{"public_ip": "must be a valid IP address"})
	}

	port := req.Port
	if port == 0 {
		port = 3478
	}
	capacity := req.Capacity
	if capacity == 0 {
		capacity = 1000
	}

	node := &store.RelayNode{
		ID:         utils.NewID(),
		RegionCode: strings.ToLower(strings.TrimSpace(req.RegionCode)),
		Hostname:   strings.TrimSpace(req.Hostname),
		PublicIP:   publicIP,
		Port:       port,
		Status:     "offline",
		Capacity:   capacity,
	}
	if err := h.relay.CreateRelayNode(r.Context(), node); err != nil {
		return asAppError(err)
	}

	h.auditUser(r, user, "", "relay.node.create", "relay_node", node.ID,
		map[string]any{"region_code": node.RegionCode, "hostname": node.Hostname})
	httpx.Created(w, r, node)
	return nil
}

func (h *Handler) AdminUpdateRelayNode(w http.ResponseWriter, r *http.Request) error {
	user, err := currentUser(r)
	if err != nil {
		return err
	}

	node, err := h.relay.RelayNodeByID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return mapStoreError(err, "relay node not found")
	}

	var req updateRelayNodeRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := validate.Struct(&req); err != nil {
		return err
	}

	details := map[string]string{}
	if req.Capacity != nil && *req.Capacity < 1 {
		details["capacity"] = "must be at least 1"
	}
	if req.ActiveSessions != nil && *req.ActiveSessions < 0 {
		details["active_sessions"] = "must be at least 0"
	}
	if len(details) > 0 {
		return apperror.Validation(details)
	}

	if req.Status != "" {
		node.Status = req.Status
	}
	if req.Capacity != nil {
		node.Capacity = *req.Capacity
	}
	if req.ActiveSessions != nil {
		node.ActiveSessions = *req.ActiveSessions
	}
	now := time.Now().UTC()
	node.LastHeartbeatAt = &now

	if err := h.relay.UpdateRelayNode(r.Context(), node); err != nil {
		return mapStoreError(err, "relay node not found")
	}

	h.auditUser(r, user, "", "relay.node.update", "relay_node", node.ID,
		map[string]any{"status": node.Status})
	httpx.OK(w, r, node)
	return nil
}
