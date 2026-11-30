package types

import "time"

// KBJoinTokenKind distinguishes the two kinds of join links the public
// /kb-join/:token surface can resolve.
type KBJoinTokenKind string

const (
	KBJoinTokenKindInvitation KBJoinTokenKind = "invitation"
	KBJoinTokenKindShareLink  KBJoinTokenKind = "share_link"
)

// KBJoinPreview is the public (unauthenticated) landing payload for a join
// token. It intentionally exposes only what the join page needs to render:
// who owns the KB, which KB it is, and which role the token grants. It never
// exposes the invited email.
type KBJoinPreview struct {
	Kind          KBJoinTokenKind `json:"kind"`
	KBID          string          `json:"kb_id"`
	KBName        string          `json:"kb_name"`
	KBDescription string          `json:"kb_description"`
	TenantName    string          `json:"tenant_name"`
	Role          KBMemberRole    `json:"role"`
	ExpiresAt     *time.Time      `json:"expires_at"`
}

// KBJoinResult is returned after a successful join. Role is the caller's
// effective membership role in the KB, which may be higher than the token's
// role when the caller was already a member.
type KBJoinResult struct {
	KBID   string       `json:"kb_id"`
	KBName string       `json:"kb_name"`
	Role   KBMemberRole `json:"role"`
}
