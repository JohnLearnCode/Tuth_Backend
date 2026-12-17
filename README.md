# Tuth Backend

Nền tảng backend bằng Go cho dự án remote desktop **Tuth**: config, validator, middleware, utils, error handling, router, handler mẫu và test.

## Yêu cầu

- Go 1.24+ (đã test với Go 1.26)
- `make` (tuỳ chọn)

## Chạy nhanh

```bash
cp .env.example .env
# Sửa JWT_SECRET trong .env thành chuỗi ngẫu nhiên >= 32 ký tự
go mod tidy
go run ./cmd/server
```

Kiểm tra:

```bash
curl http://localhost:8080/healthz
```

## Cấu trúc thư mục

```
Tuth_Backend/
├── cmd/server/main.go              # Entrypoint, graceful shutdown
├── internal/
│   ├── config/config.go            # Load + validate biến môi trường
│   ├── apperror/errors.go          # AppError, error code, constructor
│   ├── httpx/
│   │   ├── response.go             # JSON envelope, Handler adapter, Error writer
│   │   └── request.go              # DecodeJSON an toàn (chặn unknown field)
│   ├── validate/validate.go        # Wrapper go-playground/validator
│   ├── reqctx/context.go           # Request ID + AuthUser trong context
│   ├── utils/
│   │   ├── jwt.go                  # TokenManager (access/refresh)
│   │   ├── password.go             # bcrypt hash/verify
│   │   └── random.go               # UUID v4, random hex
│   ├── middleware/
│   │   ├── request_id.go           # X-Request-ID
│   │   ├── logger.go               # Structured request logging (slog)
│   │   ├── recovery.go             # Bắt panic -> 500 JSON
│   │   ├── cors.go                 # CORS + preflight
│   │   ├── security_headers.go     # Header bảo mật cơ bản
│   │   ├── auth.go                 # RequireAuth (Bearer JWT)
│   │   ├── ratelimit.go            # Rate limit theo IP
│   │   └── body_limit.go           # Giới hạn body request
│   ├── store/memory.go             # User store in-memory (thay bằng DB sau)
│   ├── handler/
│   │   ├── handler.go
│   │   ├── health.go               # GET /healthz
│   │   └── auth.go                 # register / login / refresh / me
│   └── router/router.go            # Gom middleware + route
├── .env.example
├── Dockerfile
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

## Endpoints mẫu

| Method | Path | Auth | Mô tả |
|---|---|---|---|
| GET | `/healthz` | Không | Health check |
| POST | `/api/v1/auth/register` | Không | Đăng ký, trả access + refresh token |
| POST | `/api/v1/auth/login` | Không | Đăng nhập |
| POST | `/api/v1/auth/refresh` | Không | Làm mới token bằng refresh token |
| GET | `/api/v1/auth/me` | Bearer | Thông tin user hiện tại |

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

Tất cả qua biến môi trường (hoặc file `.env`), xem `.env.example`. Config được validate lúc khởi động và fail-fast nếu sai (ví dụ `JWT_SECRET` < 32 ký tự, port không hợp lệ, TTL refresh <= access...).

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
- Thay `store.MemoryStore` bằng PostgreSQL/Redis

## Dev commands

```bash
go run ./cmd/server     # chạy dev server
go test ./... -cover    # chạy test
go vet ./...            # static check
gofmt -s -w .           # format code
```
