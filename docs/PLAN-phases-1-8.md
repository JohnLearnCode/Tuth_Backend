# Tuth — Kế hoạch triển khai Phase 1–8 (Signaling control plane)

Tài liệu này là kế hoạch thi công chi tiết cho các phase còn thiếu, dựa trên baseline đã hoàn thành: REST API + PostgreSQL + Redis/NATS (infra) + protobuf signaling v1 + helper identity (Ed25519/JWT/token) + TURN credential helper + tách layer/file.

## Baseline hiện tại (đã xong)

- `cmd/server` REST API chạy được; 4 container compose healthy (`postgres`, `redis`, `nats`, `api`).
- Toàn bộ config trong `.env` / `.env.example`; compose không hardcode/default, `api` dùng `env_file: .env`; `.env.local` ưu tiên khi `go run`.
- Postgres: 17 bảng, migration runner tracking `schema_migrations`.
- REST: auth, devices, grants/share links, device tokens + agent heartbeat, organizations/members/invites, remote sessions (REST lifecycle), relay registry, friends, audit logs, admin.
- `internal/protocol/tuth/v1`: protobuf `Envelope` + đủ message types.
- `internal/identity`: JWT access/refresh, bcrypt, secure token/hash, Ed25519 key/sign/verify/fingerprint (helper, chưa wire).
- `internal/signaling`: ticket JWT ngắn hạn + doc mapping file; chưa có WebSocket.
- `internal/turn`: ephemeral HMAC credential generator; chưa có endpoint/coturn.
- `internal/store`, `internal/handler`: đã tách file theo feature.

## Nguyên tắc

- Media không bao giờ qua server; signaling chỉ relay protobuf envelope (SDP/ICE là opaque).
- Postgres = source of truth (devices/pairing/session/audit); Redis = ephemeral (presence/room/jti/nonce/quota); NATS = cross-node routing.
- REST và WS dùng chung service layer (`internal/session`, `internal/identity`, `internal/turn`) để tránh lệch trạng thái.
- Mỗi phase phải build/vet/test pass, có test cho hành vi mới, cập nhật `.env.example` + README khi thêm config/endpoint.
- Không log payload/SDP/media; log chỉ metadata + request/session/device id.

## Phase 1 — WebSocket transport + auth ticket + Redis presence

### Mục tiêu
Có signaling server thật sự: client lấy ticket qua REST, mở WebSocket, giữ presence, heartbeat; chưa cần pairing/room.

### Việc cần làm
1. **Dependencies**
   - `github.com/coder/websocket` (WebSocket; context-aware, nhẹ) và `github.com/redis/go-redis/v9`.
2. **Config/env mới** (thêm vào `.env.example`, `.env`, compose `signaling` env_file):
   - `SIGNALING_PORT=8090`, `SIGNALING_HOST_PORT=18090`
   - `SIGNALING_PUBLIC_WS_URL=ws://localhost:18090/ws/signaling`
   - `SIGNALING_HEARTBEAT_INTERVAL=15s`, `SIGNALING_HEARTBEAT_TIMEOUT=45s`
   - `SIGNALING_MAX_MESSAGE_BYTES=65536`
   - `SIGNALING_SEND_QUEUE=64`
   - Giữ `SIGNALING_ADDR=0.0.0.0:8090` (hoặc suy ra từ SIGNALING_PORT).
3. **Redis data layer**
   - `internal/store/redis.go`: `NewRedisClient(cfg)` (`*redis.Client`), health check; dùng chung.
   - `internal/signaling/presence.go`: `PresenceStore` interface + Redis impl:
     - `Set(ctx, deviceID, presence, ttl)`, `Refresh`, `DeleteIfNode` (Lua compare-and-delete), `Get`.
     - key `presence:{deviceID}` chứa JSON `{node_id,user_id,connected_at,last_seq}`.
   - `internal/signaling/ticket_store.go`: lưu `ticket:{jti}` TTL, `Consume(jti)` bằng `GETDEL` (one-time).
4. **REST ticket endpoint**
   - `internal/handler/signaling.go`: `POST /api/v1/signaling/ticket` (RequireAuth).
   - Request `{device_id}`: kiểm tra device thuộc user (dùng store hiện có) ở MVP.
   - Response `{token, jti, expires_at, nonce, ws_url}`; nonce lưu Redis `nonce:{deviceID}` TTL (dùng cho Phase 2 hello signature).
   - Ticket manager đã có ở `internal/signaling/ticket.go`; wire `TicketManager` vào Handler (thêm field/dependency) hoặc service riêng `signaling.TicketService`.
5. **Signaling binary**
   - `cmd/signaling/main.go`: load config, logger dùng chung, HTTP server listen `SIGNALING_ADDR`, graceful shutdown.
   - Endpoint `/healthz`, `/ws/signaling`.
   - `internal/telemetry/logging.go`: tách `newLogger` khỏi `cmd/server` để cả hai binary dùng chung (layer observability).
6. **WebSocket auth + connection**
   - Ticket qua query param (browser không set được Authorization header); origin allowlist từ `CORS_ALLOWED_ORIGINS`.
   - `internal/signaling/conn.go`: read/write pumps, ping/pong, deadlines, max message size, outbound queue, close codes.
   - `internal/signaling/hub.go`: registry `deviceID → *Conn`; policy duplicate connection (đóng conn cũ hoặc từ chối conn mới — chọn từ chối với error `already_connected`, cho phép reconnect sau disconnect).
   - Envelope decode protobuf (`internal/protocol/tuth/v1`); unknown type → protocol error; heartbeat message → refresh presence.
7. **Presence wiring**
   - Connect: consume ticket + set presence + update `devices.status='online'`, `last_seen_at`.
   - Disconnect/shutdown: delete presence compare-and-delete + update DB `offline` (nếu không còn conn).
   - `GET /api/v1/presence/{deviceID}` (Bearer, owner) đọc Redis, trả online/node/last_seen.
8. **Compose**
   - Dockerfile build thêm binary `tuth-signaling`; stage runtime copy cả hai.
   - Service `signaling`: `env_file: .env`, `depends_on` postgres/redis/nats healthy, ports `${SIGNALING_HOST_PORT}:${SIGNALING_PORT}`, healthcheck `/healthz`.

### Test/nghiệm thu
- Unit: ticket one-time (GETDEL), ticket expired/replay rejected; presence TTL + compare-and-delete; origin allowlist.
- Integration: 2 WS clients connect bằng ticket, presence online; disconnect → offline; heartbeat timeout.
- Security: không log payload; `go test ./...`, vet sạch; compose healthy 5 service.

### Phụ thuộc/rủi ro
- Ticket trong query có thể lọt access log của proxy → TTL ngắn, one-time, mask log; khuyến nghị proxy không log query string.
- Redis down: signaling trả lỗi `dependency_unavailable`, không fallback memory (tránh split-brain).

---

## Phase 2 — Device identity Ed25519 + pairing + ACL

### Mục tiêu
Thay device token bằng danh tính khóa thiết bị; pair host↔client bằng code/QR + approve; ACL quyết định quyền truy cập.

### Việc cần làm
1. **Migration `0010_device_identity.sql`**
   - `devices`: thêm `public_key TEXT`, `key_algorithm VARCHAR(16) DEFAULT 'ed25519'`, `key_updated_at TIMESTAMPTZ`.
   - `pairing_codes(id, host_device_id FK, created_by_device_id? , code_hash TEXT UNIQUE, expires_at, used_at, attempts INT DEFAULT 0, max_attempts INT DEFAULT 5, created_at)`.
   - `pairing_requests(id, code_id FK, host_device_id, client_device_id FK, client_public_key TEXT, client_name, client_os, status pending/approved/denied/expired, requested_at, decided_at, decided_by_device_id)`.
   - `device_pairings(id, host_device_id FK, client_device_id FK, pairing_request_id FK, status active/revoked, approved_at, revoked_at, last_used_at, created_at)`; UNIQUE(host_device_id, client_device_id); index client.
   - `device_mfa(device_id PK, totp_secret_encrypted, enabled_at)` (optional TOTP; có thể phase 2b).
2. **Store layer**
   - `internal/store/device_identity.go` (models + interface `DeviceIdentityStore`) và `postgres` impl tách file `postgres_device_identity.go`, `postgres_pairing.go`.
   - Methods: set/rotate public key; create/consume pairing code; create/get/list pairing request; approve/deny (transaction tạo pairing); revoke pairing; list pairings; `HasActivePairing(host,client)`.
3. **Identity helpers**
   - `internal/identity/pairing.go`: sinh code ngắn (6–8 chữ số, crypto/rand), hash SHA-256; validate format/expiry/attempts.
   - `internal/identity/acl.go`: hàm thuần `ResolveDeviceAccess(ownerID, userID, permission, pairings, orgRole, grant)`; trả permission hiệu lực + lý do; dùng chung handler/session/signaling.
   - Wire Ed25519: khi `hello`, client ký `nonce` (từ ticket) + `device_id`; server verify với `devices.public_key`; nonce one-time Redis (Phase 1 đã tạo).
4. **REST API**
   - `PUT /api/v1/devices/{id}/key` (owner): register/rotate public key; audit.
   - `POST /api/v1/devices/{id}/pairing-codes` (owner): tạo code + QR payload (`tuth://pair?code=...&host=...`); TTL env `PAIRING_CODE_TTL=5m`; `PAIRING_MAX_ATTEMPTS=5`.
   - `POST /api/v1/pairing/requests` (client): `{code, client_device_id, client_public_key, client_name, client_os, totp_code?}`; verify code hash/TTL/attempts; tạo request pending; notify host qua WS `pair_request`.
   - `GET /api/v1/pairing/requests?host_device_id=` (owner); `POST /api/v1/pairing/requests/{id}/approve|deny`.
   - `GET /api/v1/devices/{id}/pairings`; `DELETE /api/v1/devices/{id}/pairings/{pairingId}` (revoke); optional list active.
   - WS: host nhận `pair_request`; client nhận `pair_approve/pair_deny`; sau approve có thể tự tạo session invite.
5. **ACL integration**
   - Cập nhật `devicePermission` (hoặc dùng acl helper) để cho phép pairing active (control mặc định; view nếu thiết kế cho phép); vẫn giữ owner/grant/org.
   - TOTP (nếu bật): verify code trước khi approve; secret lưu encrypted (AES-GCM key từ env `MFA_SECRET`); rate limit và lockout pairing theo IP/device.
6. **Env mới**: `PAIRING_CODE_TTL`, `PAIRING_MAX_ATTEMPTS`, `PAIRING_RATE_LIMIT_*`, optional `MFA_SECRET`.

### Test/nghiệm thu
- Pair happy path (code → request → approve → pairing), sai code/expired/lockout, revoke chặn ngay.
- Chữ ký hello đúng/sai/replay/nonce hết hạn; rotate key làm chữ ký cũ fail.
- ACL: user không pair không vào được; pairing active thấy device/session như grant control.
- Audit có `device.pairing.*`.

---

## Phase 3 — Room signaling (offer/answer/ICE) local

### Mục tiêu
Một room = 1 host + 1 guest; relay SDP/ICE; lifecycle thống nhất REST + WS.

### Việc cần làm
1. **Session service dùng chung**
   - `internal/session/service.go`: Create, Accept, Deny, Connect, End, Get, List, AddEvent; phụ thuộc interface store + identity ACL + audit.
   - Refactor `internal/handler/session.go` gọi service (giữ nguyên DTO/HTTP status); signaling gọi cùng service.
2. **Room manager**
   - `internal/signaling/room.go`: map `sessionID → participants {hostConn, guestConn}`; join/leave idempotent; only host+guest; TTL/cleanup khi disconnect.
   - Authorization: session participant + ACL; host accept từ REST hoặc WS; guest connect chỉ khi `accepted`.
3. **Message relay**
   - `offer`, `answer`, `ice_candidate`, `ice_failed`, `stats`, `session_end`; validate envelope participant/state; forward nguyên payload tới peer.
   - Không parse SDP; chỉ kiểm tra field bắt buộc, kích thước, rate limit.
   - Backpressure: outbound queue hữu hạn, ưu tiên signaling; drop/aggregate stats; đóng conn quá chậm với error.
   - Reconnect/resume: join lại room bằng session_id; idempotent; timeout room `SIGNALING_ROOM_TTL`.
4. **Session events/audit**
   - Mỗi transition ghi `session_events` + `audit_logs` (service đảm bảo, không phân biệt REST/WS).
5. **Env mới**: `SIGNALING_ROOM_TTL`, `SIGNALING_MAX_PENDING_MESSAGES`, `SIGNALING_OFFER_TIMEOUT`.

### Test/nghiệm thu
- 2 client: pair → invite → accept → offer/answer/ICE → end; sai role/state bị từ chối.
- Test xác nhận server không inspect media (chỉ SDP opaque); message size/rate limit/backpressure.
- REST và WS gọi cùng service → trạng thái DB/event giống nhau.
- Reconnect/resume hoạt động; room cleanup sau disconnect/TTL.

---

## Phase 4 — Cross-instance routing (NATS)

### Mục tiêu
2 signaling node trở lên vẫn route được message giữa peer; node chết được phát hiện.

### Việc cần làm
1. **NATS client + router**
   - `internal/store/nats.go`: connect NATS (reconnect, max reconnect, name).
   - `internal/signaling/router.go`: interface `Router.Send(ctx, targetDeviceID, envelope)`; local hub lookup trước, nếu không có → publish NATS `tuth.signal.node.{nodeID}`; subscribe subject của node mình; decode envelope, route local.
2. **Node presence/routing state**
   - Redis `node:{nodeID}` TTL heartbeat; presence JSON thêm `node_id`; map device→node lấy từ presence.
   - Node heartbeat goroutine refresh TTL; graceful shutdown xoá presence local.
   - Peer offline → trả `peer_offline` (retryable) cho sender; node chết → presence hết TTL, cleanup room.
3. **Compose**
   - `signaling` scale 2 replicas (compose scale hoặc service thứ hai); NATS monitoring; test đa node.
4. **Env mới**: `SIGNALING_NODE_ID` (nếu trống generate từ hostname/random, log ra), `SIGNALING_NODE_TTL=30s`, `NATS_SUBJECT_PREFIX=tuth.signal`.

### Test/nghiệm thu
- 2 node: host ở node A, guest node B, toàn bộ handshake OK; kill node B → client nhận lỗi/route lại.
- Presence không trỏ node chết sau TTL; NATS reconnect không mất connection local.
- Idempotent theo `request_id` (retry không tạo hiệu ứng trùng ở mức application).

---

## Phase 5 — TURN/STUN ephemeral credentials + relay bookkeeping

### Mục tiêu
Fallback relay qua coturn với credential ngắn hạn, quota và chọn node; session ghi nhận direct/relay.

### Việc cần làm
1. **Coturn trong compose**
   - Service `coturn` (image `coturn/coturn`), env từ `.env`: `TURN_SECRET`, `TURN_REALM`, `TURN_EXTERNAL_IP` (optional), port UDP 3478, optional TLS 5349.
   - Cấu hình `static-auth-secret` (từ env), `no-cli`, `fingerprint`, realm; map ports host từ env (`TURN_HOST_PORT`, `TURN_TLS_HOST_PORT`).
   - Healthcheck: UDP khó check; dùng process/`turnutils_uclient` nếu có, hoặc TCP 3478 healthcheck nhẹ.
2. **TURN service**
   - `internal/turn/service.go`: bọc `credentials.go`; quota Redis (`turn:quota:{deviceID}`), chọn relay node từ `relay_nodes` (online, region ưu tiên, load/capacity) qua `RelayStore`.
   - Methods: `IssueForSession(ctx, session, deviceID)` → credentials + node; enforce participant + quota; audit.
3. **API/WS**
   - REST `POST /api/v1/turn/credentials` (Bearer, participant session) dùng service.
   - WS: khi nhận `ice_failed` → server issue credentials, push `turn_credentials`.
   - Session update: nếu cấp relay credentials/ghi nhận transport → `transport='relay'`, `relay_node_id/region`.
4. **Ops**
   - Admin/relay heartbeat đã có; thêm job health check nodes (Phase 6) hoặc endpoint admin refresh.
   - Không trả secret; credentials chỉ một lần, TTL env `TURN_TTL`.
5. **Env mới**: `TURN_HOST_PORT`, `TURN_TLS_HOST_PORT`, `TURN_EXTERNAL_IP`, `TURN_QUOTA_WINDOW`.

### Test/nghiệm thu
- Unit HMAC khớp công thức coturn; TTL/quota/permission.
- Integration coturn: cấp credential, kết nối TURN UDP thành công (manual hoặc test container).
- Session ghi transport relay; admin thấy relay ratio; không lộ secret trong log/response.

---

## Phase 6 — Telemetry, audit integration & cleanup

### Mục tiêu
Dữ liệu vận hành đầy đủ từ WS; dọn state hết hạn; audit phủ cả signaling.

### Việc cần làm
1. **Telemetry qua WS**
   - Xử lý `Stats` message: rate limit (ví dụ 1 msg/2s/session), cập nhật session metrics; flush cuối khi end.
   - Cập nhật `devices.last_seen_at/status` từ heartbeat; presence stale → offline.
2. **Audit service**
   - Tách audit helper thành `internal/audit/service.go` dùng chung; ghi cho pair/approve/revoke/session connect/end/turn issue.
   - Đảm bảo actor device/user, org, metadata nhỏ (không SDP).
3. **Maintenance jobs**
   - `internal/maintenance/jobs.go` chạy ticker env `MAINTENANCE_INTERVAL=1m`:
     - DB: expire pairing codes/requests, revoke expired grants/share links, đóng session treo quá ngưỡng, xoá audit cũ theo retention?
     - Redis: quét presence stale (nếu TTL tự hết không cần), quota windows, tickets/nonces (TTL tự hết).
   - Idempotent, chạy được ở cả api/signaling (dùng advisory lock Postgres hoặc thao tác idempotent).
4. **Admin/ops endpoint**
   - `GET /admin/stats/overview`: sessions active, devices online, relay ratio, pairing count; `GET /admin/audit-logs` đã có.
5. **Env mới**: `MAINTENANCE_INTERVAL`, `SESSION_STALE_AFTER`, `AUDIT_RETENTION_DAYS`.

### Test/nghiệm thu
- Stats cập nhật đúng session; end flush; stale session được dọn; pairing hết hạn không dùng được.
- Audit có đủ event signaling; log không chứa payload; metrics query đúng.

---

## Phase 7 — Observability, hardening & scale

### Mục tiêu
Vận hành được: metrics/tracing/alerts, giới hạn tấn công, load test, CI.

### Việc cần làm
1. **Telemetry layer**
   - `internal/telemetry/logging.go` (đã tách ở Phase 1), `metrics.go`, `tracing.go`.
   - Prometheus metrics: WS connections, messages/s theo type, auth failures, p95 signaling latency, room count, NATS reconnect/lag, relay ratio, TURN quota, session duration.
   - OTel tracing: ticket → WS auth → room → relay; propagate request_id/session_id.
   - `/metrics` trên port nội bộ `METRICS_ADDR`; Grafana dashboard + alert rules.
2. **Security hardening**
   - Origin allowlist riêng cho WS (`SIGNALING_ALLOWED_ORIGINS`); rate limit WS message/device/IP; pairing/turn rate limits; max message bytes; protobuf fuzz test; secret rotation (JWT/TURN); key rotation flow.
   - Ensure no SDP/media in logs; sanitize errors.
3. **Load & chaos**
   - Script load test (k6/ws hoặc Go client) mục tiêu 10k WS/node, handshake p95, memory; soak 1h; test backpressure/slow client; kill NATS/Redis/node.
4. **CI/CD**
   - CI: buf lint, go test/vet/build, docker build, image scan, migration test (compose up + smoke).
   - Deploy notes: L4 LB cho WS (no sticky cần nếu NATS routing), Redis/NATS HA, coturn anycast/geo, Prometheus scrape.

### Test/nghiệm thu
- Dashboard/alert chạy; load test đạt target đã chốt (10k conn/node, relay ratio alert < threshold); fuzz không panic; security checklist pass.

---

## Phase 8 — Mở rộng sau MVP

- Account-less guest hoàn chỉnh (pairing không cần tài khoản), push notification (Web Push/APNs) khi host offline.
- Clipboard/file transfer: chỉ P2P data channel; fallback S3/R2 có mã hoá + quota; policy server chỉ cấp metadata.
- Recorded sessions opt-in; update payload/installer qua S3+CDN.
- Quota/billing theo device/TURN; multi-tenant org controls nâng cao; analytics ẩn danh.

---

## Thứ tự & phụ thuộc

```
Phase 1 (WS + ticket + presence)
  └─ Phase 2 (device key + pairing + ACL)
       └─ Phase 3 (rooms + ICE relay local)
            └─ Phase 4 (NATS cross-node)
                 └─ Phase 5 (TURN credentials + coturn)
                      └─ Phase 6 (telemetry/audit/cleanup)
                           └─ Phase 7 (observability/hardening/scale)
                                └─ Phase 8 (expansion)
```

## File/dir dự kiến thêm (theo layer)

```
cmd/signaling/main.go
internal/
  telemetry/{logging.go, metrics.go, tracing.go}
  signaling/
    conn.go            # WebSocket connection
    hub.go             # device registry/local routing
    presence.go        # Redis presence
    ticket_store.go    # jti one-time store
    room.go            # session rooms
    router.go          # NATS cross-instance routing
    ticket.go          # (đã có) ticket JWT
  identity/
    pairing.go         # pairing code/request/approval helpers
    acl.go             # permission resolution
  session/service.go   # shared lifecycle cho REST + WS
  turn/service.go      # credentials + node selection + quota
  audit/service.go     # audit dùng chung
  maintenance/jobs.go  # cleanup jobs
  store/
    redis.go, nats.go
    device_identity.go, postgres_device_identity.go, postgres_pairing.go
    (migrations/0010_device_identity.sql, 0011_*.sql nếu cần)
  handler/
    signaling.go       # POST /signaling/ticket, presence API
    pairing.go         # pairing endpoints
    turn.go            # POST /turn/credentials, admin stats
```

## Env mới cần thêm (tổng hợp)

- Signaling: `SIGNALING_PORT`, `SIGNALING_HOST_PORT`, `SIGNALING_PUBLIC_WS_URL`, `SIGNALING_HEARTBEAT_INTERVAL`, `SIGNALING_HEARTBEAT_TIMEOUT`, `SIGNALING_MAX_MESSAGE_BYTES`, `SIGNALING_SEND_QUEUE`, `SIGNALING_ROOM_TTL`, `SIGNALING_ALLOWED_ORIGINS`, `SIGNALING_NODE_TTL`, `SIGNALING_MAX_PENDING_MESSAGES`.
- Pairing: `PAIRING_CODE_TTL`, `PAIRING_MAX_ATTEMPTS`, `PAIRING_RATE_LIMIT_*`, optional `MFA_SECRET`.
- TURN: `TURN_HOST_PORT`, `TURN_TLS_HOST_PORT`, `TURN_EXTERNAL_IP`, `TURN_QUOTA_WINDOW`.
- Ops: `MAINTENANCE_INTERVAL`, `SESSION_STALE_AFTER`, `AUDIT_RETENTION_DAYS`, `METRICS_ADDR`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `WS_RATE_LIMIT_*`.

## Câu hỏi cần chốt (đề xuất mặc định)

1. Account model Phase 2: giữ account sở hữu device + pairing device-to-device (đề xuất), account-less guest để Phase 8.
2. TOTP: làm ngay Phase 2 hay để 2b (đề xuất 2b, ưu tiên pairing core trước).
3. Mục tiêu load Phase 7: 10k WS/node, alert relay ratio > 25% (đề xuất; chỉnh sau khi đo).
4. Redis + NATS cùng lúc (đề xuất giữ) hay chỉ một thành phần.
