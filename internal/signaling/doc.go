// Package signaling implements the WebSocket signaling control plane.
//
// Layer 1 (Signaling server) is split by concern:
//   - ticket.go: short-lived signaling ticket issuance/verification
//   - conn.go: WebSocket connection lifecycle, read/write pumps, limits (Phase 1)
//   - hub.go: connection registry per device/node (Phase 1)
//   - presence.go: Redis presence with heartbeat TTL (Phase 1)
//   - room.go: 1 host + 1 guest session rooms and state machine (Phase 3)
//   - router.go: direct + NATS cross-instance message routing (Phase 4)
//
// Media never passes through this package; only protobuf envelopes are relayed.
package signaling
