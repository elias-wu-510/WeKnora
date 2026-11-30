-- Migration 000037: knowledge-base invitations and share links (SQLite).
--
-- Mirror of versioned/000118_kb_invitations_share_links.up.sql.
--
-- Timestamps are DATETIME (not TEXT): gorm.io/driver/sqlite is backed by
-- mattn/go-sqlite3, which only converts column values to time.Time when the
-- declared column type is TIMESTAMP/DATETIME/DATE. A TEXT column comes back
-- as a string and GORM cannot scan it into time.Time, so DATETIME is required
-- for the models in internal/types/kb_invitation.go and kb_share_link.go. This
-- also matches every other timestamp column in the SQLite schema.

CREATE TABLE IF NOT EXISTS kb_invitations (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    kb_id VARCHAR(36) NOT NULL,
    email VARCHAR(255) NOT NULL,
    role VARCHAR(20) NOT NULL DEFAULT 'viewer',
    token VARCHAR(64) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    invited_by VARCHAR(36) NOT NULL DEFAULT '',
    accepted_by VARCHAR(36),
    expires_at DATETIME NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at DATETIME
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_kb_invitations_token
    ON kb_invitations (token);

CREATE INDEX IF NOT EXISTS idx_kb_invitations_kb_status
    ON kb_invitations (kb_id, status);

CREATE INDEX IF NOT EXISTS idx_kb_invitations_tenant_email
    ON kb_invitations (tenant_id, email);

CREATE TABLE IF NOT EXISTS kb_share_links (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    kb_id VARCHAR(36) NOT NULL,
    token VARCHAR(64) NOT NULL,
    role VARCHAR(20) NOT NULL DEFAULT 'viewer',
    created_by VARCHAR(36) NOT NULL DEFAULT '',
    expires_at DATETIME,
    revoked_at DATETIME,
    use_count INTEGER NOT NULL DEFAULT 0,
    last_used_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_kb_share_links_token
    ON kb_share_links (token);

CREATE INDEX IF NOT EXISTS idx_kb_share_links_kb
    ON kb_share_links (kb_id);