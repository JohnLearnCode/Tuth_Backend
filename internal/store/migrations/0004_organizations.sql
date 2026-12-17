CREATE TABLE IF NOT EXISTS organizations (
    id         TEXT PRIMARY KEY,
    name       VARCHAR(100) NOT NULL,
    slug       VARCHAR(64) NOT NULL,
    owner_id   TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS organizations_slug_lower_unique
    ON organizations (LOWER(slug));

DROP TRIGGER IF EXISTS organizations_set_updated_at ON organizations;
CREATE TRIGGER organizations_set_updated_at
    BEFORE UPDATE ON organizations
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS organization_members (
    organization_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role            VARCHAR(16) NOT NULL DEFAULT 'member',
    status          VARCHAR(16) NOT NULL DEFAULT 'active',
    joined_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, user_id),
    CONSTRAINT organization_members_role_check CHECK (role IN ('owner', 'admin', 'member')),
    CONSTRAINT organization_members_status_check CHECK (status IN ('active', 'suspended'))
);

CREATE INDEX IF NOT EXISTS organization_members_user_id_idx
    ON organization_members (user_id);

CREATE TABLE IF NOT EXISTS organization_invites (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    email           VARCHAR(254) NOT NULL,
    role            VARCHAR(16) NOT NULL DEFAULT 'member',
    token_hash      TEXT NOT NULL UNIQUE,
    invited_by      TEXT REFERENCES users(id) ON DELETE SET NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    accepted_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT organization_invites_role_check CHECK (role IN ('admin', 'member'))
);

CREATE INDEX IF NOT EXISTS organization_invites_organization_id_idx
    ON organization_invites (organization_id);
CREATE INDEX IF NOT EXISTS organization_invites_email_idx
    ON organization_invites (LOWER(email));
