CREATE TABLE IF NOT EXISTS relay_regions (
    code       VARCHAR(16) PRIMARY KEY,
    name       VARCHAR(64) NOT NULL,
    continent  VARCHAR(16),
    enabled    BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS relay_nodes (
    id                TEXT PRIMARY KEY,
    region_code       VARCHAR(16) NOT NULL REFERENCES relay_regions(code) ON DELETE RESTRICT,
    hostname          VARCHAR(255) NOT NULL UNIQUE,
    public_ip         INET,
    port              INTEGER NOT NULL DEFAULT 3478,
    status            VARCHAR(16) NOT NULL DEFAULT 'offline',
    capacity          INTEGER NOT NULL DEFAULT 1000,
    active_sessions   INTEGER NOT NULL DEFAULT 0,
    last_heartbeat_at TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT relay_nodes_port_check CHECK (port BETWEEN 1 AND 65535),
    CONSTRAINT relay_nodes_status_check CHECK (status IN ('online', 'offline', 'maintenance', 'draining')),
    CONSTRAINT relay_nodes_capacity_check CHECK (capacity >= 0),
    CONSTRAINT relay_nodes_active_sessions_check CHECK (active_sessions >= 0)
);

CREATE INDEX IF NOT EXISTS relay_nodes_region_status_idx ON relay_nodes (region_code, status);

DROP TRIGGER IF EXISTS relay_nodes_set_updated_at ON relay_nodes;
CREATE TRIGGER relay_nodes_set_updated_at
    BEFORE UPDATE ON relay_nodes
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
