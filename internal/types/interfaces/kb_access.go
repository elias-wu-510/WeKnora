package interfaces

import (
	"context"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
)

// KBInvitationRepository persists email invitations to knowledge bases.
// Lookups return (nil, nil) when the row does not exist so callers can
// distinguish "not found" from a storage error without sentinel wrapping.
type KBInvitationRepository interface {
	Create(ctx context.Context, invitation *types.KBInvitation) error
	GetByID(ctx context.Context, id string) (*types.KBInvitation, error)
	GetByToken(ctx context.Context, token string) (*types.KBInvitation, error)
	// FindPendingByEmail returns the newest pending invitation for the pair,
	// regardless of whether it is past its deadline (the caller decides).
	FindPendingByEmail(ctx context.Context, kbID, email string) (*types.KBInvitation, error)
	// ListByKB returns invitations newest-first; onlyPending filters out every
	// terminal state (accepted / revoked / expired).
	ListByKB(ctx context.Context, kbID string, onlyPending bool) ([]*types.KBInvitation, error)
	// UpdateFields patches a single row. An empty map is a no-op.
	UpdateFields(ctx context.Context, id string, fields map[string]any) error
	// ExpirePending flips every overdue pending invitation to expired and
	// returns how many rows changed. An empty kbID covers all knowledge bases.
	ExpirePending(ctx context.Context, kbID string, now time.Time) (int64, error)
	// DeleteByKB hard-deletes every invitation for a removed knowledge base.
	DeleteByKB(ctx context.Context, kbID string) error
}

// KBShareLinkRepository persists link-addressed viewer grants.
type KBShareLinkRepository interface {
	Create(ctx context.Context, link *types.KBShareLink) error
	GetByID(ctx context.Context, id string) (*types.KBShareLink, error)
	GetByToken(ctx context.Context, token string) (*types.KBShareLink, error)
	// ListByKB returns every link for the KB, including revoked ones.
	ListByKB(ctx context.Context, kbID string) ([]*types.KBShareLink, error)
	// UpdateFields patches a single row. An empty map is a no-op.
	UpdateFields(ctx context.Context, id string, fields map[string]any) error
	// IncrementUse records one successful redemption atomically: it bumps
	// use_count, stamps last_used_at, and refreshes updated_at.
	IncrementUse(ctx context.Context, id string, now time.Time) error
	// DeleteByKB hard-deletes every share link for a removed knowledge base.
	DeleteByKB(ctx context.Context, kbID string) error
}

// KBAccessArtifactCleaner removes invitation and share-link rows that point at
// a knowledge base which is being deleted. Knowledge bases are soft-deleted,
// so database-level cascades never fire; the owner service calls this hook to
// avoid leaving dangling rows behind.
type KBAccessArtifactCleaner interface {
	PurgeArtifactsForKB(ctx context.Context, kbID string) error
}

// KBAccessService manages the two knowledge-base join flows and resolves the
// public join surface. Authorization for the admin endpoints lives in the
// HTTP handler (same rules as member management); this service assumes the
// caller has already been checked and focuses on persistence + audit.
type KBAccessService interface {
	// CreateInvitation sends (records) an invitation for email at role.
	CreateInvitation(
		ctx context.Context, kb *types.KnowledgeBase, email string,
		role types.KBMemberRole, inviterID string,
	) (*types.KBInvitation, error)
	// ListInvitations lazily expires overdue rows before listing them.
	ListInvitations(ctx context.Context, kbID string, includeAll bool) ([]*types.KBInvitation, error)
	RevokeInvitation(ctx context.Context, kbID, invitationID, actorID string) error
	// CreateShareLink creates a viewer link; expiresInDays nil means never.
	CreateShareLink(
		ctx context.Context, kb *types.KnowledgeBase, expiresInDays *int, creatorID string,
	) (*types.KBShareLink, error)
	ListShareLinks(ctx context.Context, kbID string) ([]*types.KBShareLink, error)
	RevokeShareLink(ctx context.Context, kbID, linkID, actorID string) error
	// ResolveJoinToken maps a public token to the preview payload.
	ResolveJoinToken(ctx context.Context, token string) (*types.KBJoinPreview, error)
	// AcceptJoinToken redeems a token for userID, materialising the kb_members
	// grant and writing the audit event. It is idempotent for existing members.
	AcceptJoinToken(ctx context.Context, token, userID string) (*types.KBJoinResult, error)
}
