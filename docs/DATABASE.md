# Thiết kế Database — Tuth

PostgreSQL 17. Migration nằm ở `internal/store/migrations/`, được nhúng vào binary (`go:embed`) và tự động chạy khi API khởi động. Mỗi migration được ghi nhận trong bảng `schema_migrations` và chạy trong transaction nên chỉ áp dụng đúng 1 lần.

## Quy ước chung

- **ID**: UUID v4 dạng `TEXT` (sinh ở app bằng `utils.NewID()`) cho toàn bộ entity; log/event dùng `BIGSERIAL`.
- **Thời gian**: `TIMESTAMPTZ` (UTC ở app).
- **`updated_at`**: tự cập nhật bằng trigger `set_updated_at()`.
- **Enum**: dùng `VARCHAR + CHECK` thay vì PostgreSQL ENUM để dễ bổ sung giá trị mới.
- **Secret/token**: chỉ lưu hash (SHA-256 hex), không bao giờ lưu token thô.
- **Uniqueness không phân biệt hoa/thường**: unique index trên `LOWER(...)` (email, username, slug).

## Sơ đồ quan hệ

```mermaid
erDiagram
    users ||--o{ refresh_tokens : has
    users ||--o{ organizations : owns
    users ||--o{ organization_members : joins
    organizations ||--o{ organization_members : has
    organizations ||--o{ organization_invites : invites
    users ||--o{ devices : owns
    organizations ||--o{ devices : manages
    devices ||--o{ device_tokens : authenticates
    devices ||--o{ device_access_grants : shared_to
    users ||--o{ device_access_grants : receives
    devices ||--o{ device_share_links : shares
    users ||--o{ device_favorites : favorites
    devices ||--o{ device_favorites : favorited_by
    users ||--o{ friendships : friend_of
    relay_regions ||--o{ relay_nodes : contains
    devices ||--o{ remote_sessions : hosts
    users ||--o{ remote_sessions : guests
    organizations ||--o{ remote_sessions : scoped_to
    relay_nodes ||--o{ remote_sessions : relays
    remote_sessions ||--o{ session_events : emits
    users ||--o{ audit_logs : acts
    devices ||--o{ audit_logs : acts
```

## 1. Identity & Auth

### `users`
Tài khoản người dùng (đã tồn tại từ migration 0001, mở rộng ở 0002).

| Column | Kiểu | Ghi chú |
|---|---|---|
| id | TEXT PK | UUID v4 |
| username | VARCHAR(32) | unique không phân biệt hoa/thường |
| email | VARCHAR(254) | unique, lưu lowercase |
| password_hash | TEXT | bcrypt |
| role | VARCHAR(32) | mặc định `user` (app dùng `user`, `admin`) |
| display_name | VARCHAR(80) | tên hiển thị |
| avatar_url | TEXT | URL ảnh đại diện |
| status | VARCHAR(16) | `active` / `suspended` / `deleted` |
| email_verified_at | TIMESTAMPTZ | null nếu chưa xác thực |
| last_seen_at | TIMESTAMPTZ | presence mức tài khoản |
| created_at, updated_at | TIMESTAMPTZ | |

### `refresh_tokens`
Hỗ trợ refresh token có thể thu hồi/xoay vòng (access token vẫn là JWT stateless).

| Column | Kiểu | Ghi chú |
|---|---|---|
| id | TEXT PK | |
| user_id | TEXT FK → users, CASCADE | |
| token_hash | TEXT UNIQUE | SHA-256 của refresh token |
| client_name, user_agent, ip_address | | Thông tin phiên/thiết bị |
| expires_at | TIMESTAMPTZ | |
| last_used_at, revoked_at | TIMESTAMPTZ | revoke khi logout / bị lộ |
| replaced_by_token_id | TEXT FK → refresh_tokens | chuỗi rotation: token cũ trỏ sang token mới |
| created_at | TIMESTAMPTZ | |

Indexes: `(user_id)`, `(expires_at)`.

## 2. Teams / Organizations

### `organizations`
Không gian làm việc/team sở hữu nhóm máy và thành viên.
`id`, `name`, `slug` (unique không phân biệt hoa/thường), `owner_id` (FK users, không xoá user khi còn org), `created_at`, `updated_at`.

### `organization_members`
Bảng nối org ↔ user: `role` (`owner` / `admin` / `member`), `status` (`active` / `suspended`), `joined_at`. PK `(organization_id, user_id)`.

### `organization_invites`
Lời mời vào org qua email: `token_hash` (unique), `role` (`admin` / `member`), `invited_by`, `expires_at`, `accepted_at`. Index theo org và `LOWER(email)`.

## 3. Devices & Sharing

### `devices`
Máy host có thể được điều khiển remote (PC của user hoặc máy thuộc team).

| Column | Ghi chú |
|---|---|
| id | TEXT PK |
| owner_id | FK users, CASCADE |
| organization_id | FK organizations, SET NULL (thiết bị thuộc team) |
| name, fingerprint | Tên hiển thị + mã phần cứng; UNIQUE `(owner_id, fingerprint)` |
| hostname, os, os_version, arch, app_version | Thông tin máy & agent |
| cpu_model, gpu_model, ram_mb | Thông số phần cứng phục vụ matching/codec |
| status | `online` / `offline` / `busy` |
| last_seen_at | heartbeat gần nhất |
| created_at, updated_at | |

Indexes: `owner_id`, `organization_id`, `(status, last_seen_at DESC)`.

### `device_tokens`
Token xác thực cho host agent (đăng ký/online/heartbeat): `token_hash` unique, `label`, `expires_at`, `last_used_at`, `revoked_at`.

### `device_access_grants`
Chia sẻ quyền điều khiển máy cho user khác (hoặc user trong team):
`device_id`, `user_id`, `permission` (`view` / `control` / `admin`), `granted_by`, `expires_at`, `revoked_at`. UNIQUE `(device_id, user_id)`.

### `device_share_links`
Link chia sẻ một lần cho khách: `token_hash` unique, `permission` (`view` / `control`), `expires_at`, `max_uses`, `use_count`, `revoked_at`.

### `device_favorites`
Bookmark máy của user: PK `(user_id, device_id)`.

## 4. Social

### `friendships`
Quan hệ bạn bè một chiều trong bảng, app diễn giải: `(user_id, friend_id, status)` với `status` ∈ `pending` / `accepted` / `blocked`; check `user_id <> friend_id`. PK `(user_id, friend_id)`.

## 5. Remote sessions

### `remote_sessions`
Lịch sử và trạng thái mỗi phiên điều khiển từ xa.

| Nhóm | Columns |
|---|---|
| Định danh | `id`, `host_device_id` (FK devices, CASCADE), `guest_user_id` (FK users, SET NULL), `organization_id` (FK organizations, SET NULL) |
| Quyền & trạng thái | `permission` (`view` / `control`), `status` (`pending` → `accepted` → `active` → `ended`, hoặc `denied` / `failed`), `end_reason` |
| Kết nối | `transport` (`p2p` / `relay`), `relay_region_code`, `relay_node_id`, `client_name`, `client_version`, `guest_ip` |
| Thời gian | `requested_at`, `connected_at`, `ended_at`, `duration_seconds` |
| Chất lượng | `avg_fps`, `avg_bitrate_kbps`, `avg_rtt_ms`, `packet_loss_pct`, `bytes_sent`, `bytes_received`, `video_codec`, `resolution` |
| Khác | `updated_at` |

Indexes: `(host_device_id, requested_at DESC)`, `(guest_user_id, requested_at DESC)`, `(organization_id, requested_at DESC)`, và **partial index** `(host_device_id) WHERE status IN ('pending','accepted','active')` để tìm phiên đang chạy cực nhanh.

### `session_events`
Nhật ký vòng đời phiên: `session_id` (FK CASCADE), `event_type` (`requested`, `accepted`, `connected`, `relay_allocated`, `disconnected`, ...), `payload JSONB`, `created_at`. Index `(session_id, created_at)`.

## 6. Relay / TURN Network

### `relay_regions`
`code` PK (vd `sg`, `us`, `eu`), `name`, `continent`, `enabled`.

### `relay_nodes`
Danh sách server TURN/relay: `id`, `region_code` (FK regions, RESTRICT), `hostname` unique, `public_ip`, `port` (mặc định 3478), `status` (`online` / `offline` / `maintenance` / `draining`), `capacity`, `active_sessions`, `last_heartbeat_at`, `created_at`, `updated_at`. Index `(region_code, status)`.

## 7. Audit

### `audit_logs`
Append-only log các hành động nhạy cảm: `actor_user_id`, `actor_device_id`, `organization_id`, `action` (vd `auth.login`, `device.create`, `device.grant`, `session.start`), `resource_type`, `resource_id`, `metadata JSONB`, `ip_address`, `user_agent`, `created_at`. Index theo actor, org, resource, thời gian. Khi scale lớn có thể chuyển sang partitioned table theo `created_at`.

## Luồng nghiệp vụ chính

1. **Đăng nhập**: tạo access JWT + refresh token; lưu SHA-256 của refresh token vào `refresh_tokens`, khi refresh tạo token mới và set `replaced_by_token_id` + `revoked_at` cho token cũ.
2. **Đăng ký máy**: host agent xác thực bằng `device_tokens`, tạo/cập nhật `devices`, heartbeat cập nhật `status`, `last_seen_at`.
3. **Kiểm tra quyền điều khiển**: cho phép nếu `devices.owner_id = guest` OR có `device_access_grants` còn hiệu lực OR user là thành viên org sở hữu device OR dùng `device_share_links` hợp lệ.
4. **Kết nối**: tạo `remote_sessions` (`pending`), ghi `session_events`, chọn `relay_regions`/`relay_nodes` khi cần, chuyển `active` khi WebRTC connected, ghi metrics khi kết thúc (`ended`) + lý do.
5. **Audit**: mọi thao tác quan trọng ghi `audit_logs` với metadata JSONB linh hoạt.

## Vận hành

```bash
# Xem migration đã áp dụng
docker compose exec postgres psql -U tuth -d tuth -c "SELECT * FROM schema_migrations ORDER BY version;"

# Liệt kê bảng
docker compose exec postgres psql -U tuth -d tuth -c "\dt"
```

Reset toàn bộ DB (xoá volume): `docker compose down -v && docker compose up -d --build`.
