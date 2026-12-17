CREATE TABLE IF NOT EXISTS devices (
    id              TEXT PRIMARY KEY,
    owner_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    organization_id TEXT REFERENCES organizations(id) ON DELETE SET NULL,
    name            VARCHAR(100) NOT NULL,
    fingerprint     VARCHAR(128) NOT NULL,
    hostname        VARCHAR(255),
    os              VARCHAR(32),
    os_version      VARCHAR(64),
    arch            VARCHAR(16),
    app_version     VARCHAR(32),
    cpu_model       VARCHAR(128),
    gpu_model       VARCHAR(128),
    ram_mb          INTEGER,
    status          VARCHAR(16) NOT NULL DEFAULT 'offline',
    last_seen_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT devices_status_check CHECK (status IN ('online', 'offline', 'busy')),
    CONSTRAINT devices_ram_mb_check CHECK (ram_mb IS NULL OR ram_mb >= 0),
    CONSTRAINT devices_owner_fingerprint_unique UNIQUE (owner_id, fingerprint)
);

CREATE INDEX IF NOT EXISTS devices_owner_id_idx ON devices (owner_id);
CREATE INDEX IF NOT EXISTS devices_organization_id_idx ON devices (organization_id);
CREATE INDEX IF NOT EXISTS devices_status_last_seen_idx ON devices (status, last_seen_at DESC);

DROP TRIGGER IF EXISTS devices_set_updated_at ON devices;
CREATE TRIGGER devices_set_updated_at
    BEFORE UPDATE ON devices
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS device_tokens (
    id            TEXT PRIMARY KEY,
    device_id     TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    label         VARCHAR(64) NOT NULL DEFAULT 'default',
    token_hash    TEXT NOT NULL UNIQUE,
    expires_at    TIMESTAMPTZ,
    last_used_at  TIMESTAMPTZ,
    revoked_at    TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS device_tokens_device_id_idx ON device_tokens (device_id);

CREATE TABLE IF NOT EXISTS device_access_grants (
    id         TEXT PRIMARY KEY,
    device_id  TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission VARCHAR(16) NOT NULL DEFAULT 'control',
    granted_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT device_access_grants_permission_check CHECK (permission IN ('view', 'control', 'admin')),
    CONSTRAINT device_access_grants_device_user_unique UNIQUE (device_id, user_id)
);

CREATE INDEX IF NOT EXISTS device_access_grants_user_id_idx ON device_access_grants (user_id);

DROP TRIGGER IF EXISTS device_access_grants_set_updated_at ON device_access_grants;
CREATE TRIGGER device_access_grants_set_updated_at
    BEFORE UPDATE ON device_access_grants
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS device_share_links (
    id          TEXT PRIMARY KEY,
    device_id   TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    created_by  TEXT REFERENCES users(id) ON DELETE SET NULL,
    token_hash  TEXT NOT NULL UNIQUE,
    permission  VARCHAR(16) NOT NULL DEFAULT 'control',
    expires_at  TIMESTAMPTZ,
    max_uses    INTEGER,
    use_count   INTEGER NOT NULL DEFAULT 0,
    revoked_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT device_share_links_permission_check CHECK (permission IN ('view', 'control')),
    CONSTRAINT device_share_links_max_uses_check CHECK (max_uses IS NULL OR max_uses > 0),
    CONSTRAINT device_share_links_use_count_check CHECK (use_count >= 0)
);

CREATE INDEX IF NOT EXISTS device_share_links_device_id_idx ON device_share_links (device_id);

CREATE TABLE IF NOT EXISTS device_favorites (
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    device_id  TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, device_id)
);

CREATE INDEX IF NOT EXISTS device_favorites_device_id_idx ON device_favorites (device_id);
