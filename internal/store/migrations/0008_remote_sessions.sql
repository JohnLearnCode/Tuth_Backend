CREATE TABLE IF NOT EXISTS remote_sessions (
    id                TEXT PRIMARY KEY,
    host_device_id    TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    guest_user_id     TEXT REFERENCES users(id) ON DELETE SET NULL,
    organization_id   TEXT REFERENCES organizations(id) ON DELETE SET NULL,
    relay_region_code VARCHAR(16) REFERENCES relay_regions(code) ON DELETE SET NULL,
    relay_node_id     TEXT REFERENCES relay_nodes(id) ON DELETE SET NULL,
    permission        VARCHAR(16) NOT NULL DEFAULT 'control',
    status            VARCHAR(16) NOT NULL DEFAULT 'pending',
    transport         VARCHAR(16),
    end_reason        VARCHAR(32),
    client_name       VARCHAR(120),
    client_version    VARCHAR(32),
    guest_ip          INET,
    requested_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    connected_at      TIMESTAMPTZ,
    ended_at          TIMESTAMPTZ,
    duration_seconds  INTEGER,
    avg_fps           NUMERIC(6, 2),
    avg_bitrate_kbps  INTEGER,
    avg_rtt_ms        NUMERIC(8, 2),
    packet_loss_pct   NUMERIC(5, 2),
    bytes_sent        BIGINT,
    bytes_received    BIGINT,
    video_codec       VARCHAR(32),
    resolution        VARCHAR(16),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT remote_sessions_permission_check CHECK (permission IN ('view', 'control')),
    CONSTRAINT remote_sessions_status_check CHECK (status IN ('pending', 'accepted', 'active', 'ended', 'denied', 'failed')),
    CONSTRAINT remote_sessions_transport_check CHECK (transport IS NULL OR transport IN ('p2p', 'relay')),
    CONSTRAINT remote_sessions_metrics_check CHECK (
        (avg_fps IS NULL OR avg_fps >= 0)
        AND (avg_bitrate_kbps IS NULL OR avg_bitrate_kbps >= 0)
        AND (avg_rtt_ms IS NULL OR avg_rtt_ms >= 0)
        AND (packet_loss_pct IS NULL OR (packet_loss_pct >= 0 AND packet_loss_pct <= 100))
        AND (duration_seconds IS NULL OR duration_seconds >= 0)
    )
);

CREATE INDEX IF NOT EXISTS remote_sessions_host_device_id_idx
    ON remote_sessions (host_device_id, requested_at DESC);
CREATE INDEX IF NOT EXISTS remote_sessions_guest_user_id_idx
    ON remote_sessions (guest_user_id, requested_at DESC);
CREATE INDEX IF NOT EXISTS remote_sessions_organization_id_idx
    ON remote_sessions (organization_id, requested_at DESC);
CREATE INDEX IF NOT EXISTS remote_sessions_active_idx
    ON remote_sessions (host_device_id)
    WHERE status IN ('pending', 'accepted', 'active');

DROP TRIGGER IF EXISTS remote_sessions_set_updated_at ON remote_sessions;
CREATE TRIGGER remote_sessions_set_updated_at
    BEFORE UPDATE ON remote_sessions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS session_events (
    id         BIGSERIAL PRIMARY KEY,
    session_id TEXT NOT NULL REFERENCES remote_sessions(id) ON DELETE CASCADE,
    event_type VARCHAR(32) NOT NULL,
    payload    JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS session_events_session_id_idx
    ON session_events (session_id, created_at);
