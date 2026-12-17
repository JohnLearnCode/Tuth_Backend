# Tuth Backend

Nền tảng backend bằng Go cho dự án remote desktop **Tuth**: config, validator, middleware, utils, error handling, router, handler mẫu và test.

## Yêu cầu

- Go 1.24+ (đã test với Go 1.26)
- `make` (tuỳ chọn)

## Chạy nhanh bằng Docker Compose (khuyến nghị)

```bash
cp .env.example .env    # toàn bộ cấu hình nằm ở .env (compose truyền nguyên file vào container)
docker compose up -d --build
curl http://localhost:8080/healthz
```

`docker-compose.yml` không hardcode giá trị nào: mọi biến được đọc từ `.env` (ports, Postgres/Redis/NATS host ports, API host port, toàn bộ env của `api` qua `env_file: .env`).

Services:
- `postgres` — PostgreSQL 17 (Alpine), dữ liệu lưu ở volume `postgres_data`, có healthcheck `pg_isready`
- `redis` — Redis 7 (Alpine), presence/room state/nonce/TURN quota (state ngắn hạn, TTL)
- `nats` — NATS 2 (Alpine) + monitoring port 8222, routing signaling giữa các instance
- `api` — build từ `Dockerfile` (multi-stage, image Alpine nhỏ gọn), chờ `postgres`/`redis`/`nats` healthy rồi mới khởi động, tự chạy migration `internal/store/migrations` khi start

Lệnh hữu ích:

```bash
docker compose ps
docker compose logs -f api
docker compose exec postgres psql -U tuth -d tuth -c "SELECT id, username, email, created_at FROM users;"
docker compose down        # tắt (giữ dữ liệu)
docker compose down -v     # tắt và xoá volume DB
```

## Chạy local (không Docker)

Cần Postgres/Redis/NATS đang chạy (ví dụ `docker compose up -d postgres redis nats`). `.env` dùng hostname nội bộ của container (`postgres`, `redis`, `nats`) nên khi chạy `go run` trên host, tạo thêm `.env.local` (gitignored, được ưu tiên load trước `.env`):

```dotenv
DATABASE_URL=postgres://tuth:tuth@localhost:5433/tuth?sslmode=disable
REDIS_URL=redis://localhost:6379/0
NATS_URL=nats://localhost:4222
SERVER_HOST=127.0.0.1
SERVER_PORT=18080
```

```bash
go mod tidy
go run ./cmd/server
```

Kiểm tra:

```bash
curl http://localhost:18080/healthz
```

## Cấu trúc thư mục

```
Tuth_Backend/
├── cmd/server/main.go              # Entrypoint REST control-plane, graceful shutdown
├── internal/
│   ├── config/config.go            # Load env (.env.local ưu tiên trước .env) + validate
│   ├── protocol/tuth/v1/           # Go code generate từ signaling.proto
│   ├── signaling/                  # LAYER 1 — Signaling server (WebSocket control plane)
│   │   ├── doc.go                  # Bảng file theo concern (conn/hub/room/presence/router)
│   │   ├── ticket.go               # Signaling ticket JWT ngắn hạn (audience signaling, jti)
│   │   └── ticket_test.go
│   ├── identity/                   # LAYER 2 — Auth & device identity
│   │   ├── jwt.go / jwt_test.go    # TokenManager (access/refresh JWT)
│   │   ├── password.go             # bcrypt hash/verify
│   │   ├── token.go / token_test.go # secure random token + SHA-256 hash
│   │   └── device_key.go / device_key_test.go  # Ed25519 key, sign/verify nonce, fingerprint
│   ├── turn/                       # LAYER 3 — TURN/STUN control plane
│   │   ├── credentials.go          # ephemeral coturn HMAC-SHA1 credentials (TTL)
│   │   └── credentials_test.go
│   ├── store/                      # LAYER 4 — Data layer (Postgres, pgx/v5)
│   │   ├── store.go, memory.go     # User model + interface, in-memory user store (tests)
│   │   ├── devices.go              # Device/Grant/ShareLink/Token models + DeviceStore interface
│   │   ├── organizations.go, sessions.go, relay.go, friendships.go, audit.go  # models + interfaces
│   │   ├── postgres.go             # pool + migrations runner + user queries
│   │   ├── postgres_devices.go     # device CRUD/heartbeat
│   │   ├── postgres_device_grants.go
│   │   ├── postgres_device_share_links.go
│   │   ├── postgres_device_tokens.go
│   │   ├── postgres_favorites.go
│   │   ├── postgres_organizations.go
│   │   ├── postgres_organization_invites.go
│   │   ├── postgres_sessions.go, postgres_relay.go, postgres_friendships.go, postgres_audit.go
│   │   └── migrations/*.sql        # Migration nhúng vào binary (go:embed), tracking qua schema_migrations
│   ├── handler/                    # HTTP transport (REST), tách theo feature
│   │   ├── handler.go, helpers.go, health.go, auth.go
│   │   ├── device.go               # device CRUD, heartbeat, attach/detach org
│   │   ├── device_grants.go
│   │   ├── device_share_links.go
│   │   ├── device_tokens.go        # device token CRUD + /agent/heartbeat
│   │   ├── device_favorites.go
│   │   ├── organization.go, organization_invites.go
│   │   ├── session.go, relay.go, friendship.go, admin.go
│   ├── middleware/                 # request_id, logger, recovery, cors, security_headers, auth, device_auth, admin, ratelimit, body_limit
│   ├── httpx/, validate/, apperror/, reqctx/, utils/random.go
│   └── router/router.go            # Gom middleware + route
├── proto/tuth/v1/signaling.proto   # Protobuf protocol v1 cho signaling (envelope + message types)
├── buf.yaml, buf.gen.yaml          # buf lint + codegen (make proto)
├── docs/DATABASE.md                # Thiết kế DB + ERD
├── docs/adr/0001-signaling-stack.md # ADR: Redis/NATS/protobuf/tách binary/ticket
├── .env.example                    # Template đầy đủ mọi biến cấu hình
├── Dockerfile                      # Multi-stage build + HEALTHCHECK
├── docker-compose.yml              # postgres + redis + nats + api (env_file: .env)
└── Makefile
```

## Luồng xử lý request

```
Request
  -> RequestID        (gắn X-Request-ID vào context + response)
  -> Logger           (log method/path/status/duration)
  -> Recovery         (panic -> 500 JSON)
  -> SecurityHeaders
  -> CORS
  -> LimitBody        (MaxBytesReader)
  -> RateLimit        (token bucket theo IP)
  -> Route
       -> RequireAuth (verify Bearer access token, gắn user vào context)
       -> Handler     (trả về error nếu có)
            -> httpx.Wrap -> httpx.Error (map AppError -> JSON envelope)
```

## Định dạng response

Thành công:

```json
{
  "success": true,
  "data": { "status": "ok" },
  "request_id": "...",
  "timestamp": "2026-12-17T00:00:00Z"
}
```

Lỗi:

```json
{
  "success": false,
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "validation failed",
    "details": { "password": "must be at least 8 characters long" }
  },
  "request_id": "...",
  "timestamp": "2026-12-17T00:00:00Z"
}
```

Error code: `BAD_REQUEST`, `VALIDATION_ERROR`, `UNAUTHORIZED`, `FORBIDDEN`, `NOT_FOUND`, `METHOD_NOT_ALLOWED`, `CONFLICT`, `PAYLOAD_TOO_LARGE`, `TOO_MANY_REQUESTS`, `INTERNAL_ERROR`.

## API Endpoints

Tất cả route nằm dưới `/api/v1` (trừ `/healthz`), response là JSON envelope thống nhất. Auth có 3 loại: **Bearer** (JWT access token), **Device** (`X-Device-Token: <token>` cho host agent), **Admin** (Bearer + `users.role = admin`).

### Auth & Health

| Method | Path | Auth | Mô tả |
|---|---|---|---|
| GET | `/healthz` | Không | Health check |
| POST | `/api/v1/auth/register` | Không | Đăng ký, trả access + refresh token |
| POST | `/api/v1/auth/login` | Không | Đăng nhập |
| POST | `/api/v1/auth/refresh` | Không | Làm mới token bằng refresh token |
| GET | `/api/v1/auth/me` | Bearer | Thông tin user hiện tại |

### Devices & sharing

| Method | Path | Auth | Mô tả |
|---|---|---|---|
| POST / GET | `/devices` | Bearer | Đăng ký / list thiết bị của mình |
| GET | `/devices/shared` | Bearer | Thiết bị được chia sẻ qua grant hoặc organization |
| GET / PATCH / DELETE | `/devices/{id}` | Bearer | Xem (owner/được grant/member org) / sửa / xoá (owner) |
| POST | `/devices/{id}/heartbeat` | Bearer | Host tự cập nhật trạng thái `online` / `busy` |
| POST / DELETE | `/devices/{id}/organization` | Bearer | Gắn / gỡ thiết bị khỏi organization |
| PUT / DELETE | `/devices/{id}/favorite` | Bearer | Thêm / bỏ yêu thích |
| GET | `/favorites` | Bearer | Danh sách thiết bị yêu thích |
| GET / POST | `/devices/{id}/grants` | Bearer | List / cấp quyền `view|control|admin` cho user theo email |
| DELETE | `/devices/{id}/grants/{userId}` | Bearer | Thu hồi grant |
| GET / POST | `/devices/{id}/share-links` | Bearer | List / tạo link chia sẻ (token trả về 1 lần) |
| DELETE | `/devices/{id}/share-links/{linkId}` | Bearer | Thu hồi share link |
| POST | `/share-links/redeem` | Bearer | Đổi share link token lấy quyền truy cập thiết bị |
| GET / POST | `/devices/{id}/tokens` | Bearer | List / tạo device token cho host agent |
| DELETE | `/devices/{id}/tokens/{tokenId}` | Bearer | Thu hồi device token |

### Organizations

| Method | Path | Auth | Mô tả |
|---|---|---|---|
| POST / GET | `/organizations` | Bearer | Tạo / list organization của mình |
| GET / PATCH / DELETE | `/organizations/{id}` | Bearer | Xem / sửa (admin+) / xoá (owner) |
| GET | `/organizations/{id}/members` | Bearer | Danh sách thành viên |
| PATCH / DELETE | `/organizations/{id}/members/{userId}` | Bearer | Đổi role / xoá thành viên |
| GET / POST | `/organizations/{id}/invites` | Bearer | List / tạo lời mời qua email (token trả về 1 lần) |
| DELETE | `/organizations/{id}/invites/{inviteId}` | Bearer | Thu hồi lời mời |
| POST | `/invites/accept` | Bearer | Chấp nhận lời mời (email phải khớp) |
| GET | `/organizations/{id}/devices` | Bearer | Thiết bị thuộc organization |

### Remote sessions

| Method | Path | Auth | Mô tả |
|---|---|---|---|
| POST / GET | `/sessions` | Bearer | Yêu cầu kết nối thiết bị / list session liên quan |
| GET | `/sessions/{id}` | Bearer | Chi tiết session (guest hoặc host) |
| POST | `/sessions/{id}/accept` | Bearer | Host chấp nhận (`pending` → `accepted`) |
| POST | `/sessions/{id}/deny` | Bearer | Host từ chối (`pending` → `denied`) |
| POST | `/sessions/{id}/connect` | Bearer | Guest bắt đầu kết nối (`transport`: `p2p` / `relay`) |
| POST | `/sessions/{id}/end` | Bearer | Kết thúc phiên + ghi metrics (fps, rtt, bytes, codec...) |
| GET | `/sessions/{id}/events` | Bearer | Lịch sử event của phiên |

### Relay network, friends & admin

| Method | Path | Auth | Mô tả |
|---|---|---|---|
| GET | `/relay/regions` | Bearer | Danh sách region đang bật |
| GET | `/relay/nodes?region=...` | Bearer | Danh sách relay/TURN node |
| GET | `/friends` | Bearer | Danh sách bạn bè (accepted) |
| GET / POST | `/friends/requests` | Bearer | Lời mời kết bạn đến / gửi lời mời theo username |
| POST | `/friends/requests/{userId}/accept` | Bearer | Chấp nhận lời mời kết bạn |
| DELETE | `/friends/{userId}` | Bearer | Huỷ kết bạn / từ chối lời mời |
| GET | `/admin/audit-logs?limit=&action=&resource_type=` | Admin | Xem audit log |
| POST | `/admin/relay/regions` | Admin | Tạo relay region |
| POST | `/admin/relay/nodes` | Admin | Tạo relay node |
| PATCH | `/admin/relay/nodes/{id}` | Admin | Cập nhật trạng thái/capacity/active_sessions |
| POST | `/agent/heartbeat` | Device | Host agent heartbeat qua `X-Device-Token` |

Ví dụ đăng ký:

```bash
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"username":"alice","email":"alice@example.com","password":"supersecret"}'
```

Gọi endpoint bảo vệ:

```bash
curl http://localhost:8080/api/v1/auth/me \
  -H "Authorization: Bearer <access_token>"
```

## Cấu hình

Tất cả qua biến môi trường (hoặc file `.env`), xem `.env.example`. Config được validate lúc khởi động và fail-fast nếu sai (ví dụ `JWT_SECRET` < 32 ký tự, `DATABASE_URL` thiếu, port không hợp lệ, TTL refresh <= access...).

Kết nối PostgreSQL qua `DATABASE_URL` (mặc định trong compose: `postgres://tuth:tuth@postgres:5432/tuth?sslmode=disable`). Schema hiện có bảng `users`:

| Column | Kiểu | Ghi chú |
|---|---|---|
| id | TEXT | UUID v4, primary key |
| username | VARCHAR(32) | unique (không phân biệt hoa/thường) |
| email | VARCHAR(254) | unique, lưu lowercase |
| password_hash | TEXT | bcrypt |
| role | VARCHAR(32) | mặc định `user` |
| created_at | TIMESTAMPTZ | mặc định `now()` |

Thiết kế đầy đủ (users/auth, organizations, devices, sharing, remote sessions, relay network, friendships, audit logs) + ERD: xem **[docs/DATABASE.md](docs/DATABASE.md)**.

## Viết handler mới

```go
func (h *Handler) Ping(w http.ResponseWriter, r *http.Request) error {
    if err := validate.Struct(&req); err != nil {
        return err // httpx.Wrap tự map ra JSON response
    }
    httpx.OK(w, r, map[string]string{"pong": "ok"})
    return nil
}
```

```go
r.Get("/ping", httpx.Wrap(h.Ping))
```

## Thêm vào cho remote desktop (gợi ý bước tiếp theo)

- WebSocket signaling (WebRTC offer/answer/ICE) cho kết nối peer-to-peer độ trễ thấp
- Session/token join để cấp quyền điều khiển máy
- TURN server credentials + relay fallback
- Device registry, presence, Redis pub/sub cho nhiều instance
- WebSocket presence/signaling lưu session trong PostgreSQL/Redis

## Dev commands

```bash
docker compose up -d --build   # build + chạy api + postgres + redis + nats
docker compose logs -f api     # xem log api
go run ./cmd/server            # chạy dev server local (cần postgres đang chạy)
make proto                     # buf lint + generate Go từ proto (cần buf + protoc-gen-go trong PATH)
go test ./... -cover           # chạy test
go vet ./...                   # static check
gofmt -s -w .                  # format code
```
