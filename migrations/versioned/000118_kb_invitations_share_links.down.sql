-- Rollback for migration 000118: knowledge-base invitations and share links.
DROP TABLE IF EXISTS kb_share_links;
DROP TABLE IF EXISTS kb_invitations;