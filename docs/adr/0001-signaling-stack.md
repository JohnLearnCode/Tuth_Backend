# ADR 0001 — Signaling stack cho Tuth

- Trạng thái: Accepted
- Ngày: 2026-12-17

## Bối cảnh

Tuth là remote desktop: media phải đi P2P UDP để giảm latency/chi phí; backend chỉ là control plane. Cần signaling realtime cho presence, pairing, trao đổi SDP/ICE và quản lý session lifecycle. Hệ hiện có Go REST API + PostgreSQL (devices, grants, sessions, relay registry, audit).

## Quyết định

1. **Tách hai binary**
   - `cmd/server`: REST API hiện tại (auth, devices, sessions fallback, admin).
   - `cmd/signaling`: WebSocket signaling, scale độc lập sau L4 load balancer.
   - Dùng chung package `internal/*`; signaling verify signaling ticket do REST cấp.

2. **Redis cho state ngắn hạn**
   - Presence `presence:{deviceID}` với TTL heartbeat.
   - Room/session state tạm, nonce chống replay, rate limit, quota TURN.
   - Không lưu dữ liệu không thể tái tạo; Postgres vẫn là source of truth.

3. **NATS cho cross-instance routing**
   - Subject `signal.node.{nodeID}`; node nhận message và route tới connection local.
   - Presence map device → node nằm trong Redis; NATS không lưu state.
   - Không cam kết global ordering; idempotent theo `request_id`.
   - Lý do chọn NATS thay vì Redis pub/sub cho signaling: subject wildcard, fanout nhẹ, dễ mở rộng; Redis vẫn cần cho TTL/KV.

4. **Protobuf v1 làm protocol**
   - Một `Envelope` duy nhất; `protocol_version` + `MessageType` + `request_id`.
   - Chỉ thêm field number mới; không tái sử dụng field number đã xoá.
   - SDP/ICE là opaque payload; server không parse nội dung media.

5. **Auth signaling bằng ticket ngắn hạn**
   - REST cấp ticket JWT audience `signaling`, TTL vài phút, có `jti` one-time lưu Redis.
   - WebSocket authenticate bằng ticket (browser không set Authorization header khi upgrade).
   - Sau đó device chứng minh danh tính bằng chữ ký Ed25519 trên nonce (Phase 2).

6. **TURN ephemeral credentials**
   - coturn dùng `static-auth-secret`; server sinh `username=expiry:deviceID` và HMAC-SHA1 password TTL ~10 phút.
   - Không lưu credential tĩnh ở client; quota theo device/session trong Redis.

## Hệ quả

- Có thêm Redis/NATS/coturn trong hạ tầng dev và production.
- Cần quy trình migrate schema cho device key/pairing (Phase 2).
- REST session endpoints và signaling phải dùng chung service để tránh lệch trạng thái.
- Media không bao giờ đi qua API/signaling; mọi log/metrics không chứa frame hay SDP nội dung nhạy cảm ngoài phần cần thiết.

## Phương án đã cân nhắc

- **Chỉ Redis pub/sub, không NATS**: giảm một thành phần, nhưng routing/fanout kém linh hoạt và khó tách signaling scale.
- **Gộp WS vào cmd/server**: đơn giản ban đầu nhưng scale API và signaling không độc lập, dễ ảnh hưởng latency.
- **JSON protocol**: dễ debug nhưng payload lớn hơn, versioning kém chặt hơn protobuf.
