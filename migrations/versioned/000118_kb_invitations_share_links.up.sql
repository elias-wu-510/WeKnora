-- Migration 000118: knowledge-base invitations and share links.
--
-- kb_invitations is the email-addressed flow ("invite alice@example.com to
-- this KB"). kb_share_links is the link-addressed flow ("anyone signed in
-- who has this link may join as a viewer"). Both live under /api/v1 and are
-- managed by the KB owner/creator, workspace admins, or kb_members admins.
--
-- Tokens are 32-byte random hex strings (64 chars) and are globally unique;
-- they are the only lookup key for the public /kb-join/:token surface.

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
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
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
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    use_count INTEGER NOT NULL DEFAULT 0,
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_kb_share_links_token
    ON kb_share_links (token);

CREATE INDEX IF NOT EXISTS idx_kb_share_links_kb
    ON kb_share_links (kb_id);