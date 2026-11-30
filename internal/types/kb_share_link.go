package types

import "time"

// KBShareLink is a link-addressed grant to join a knowledge base. Links are
// always viewer-scoped: they are meant for "send this to a colleague" flows,
// while higher roles go through explicit invitations or member management.
// expires_at nil means the link never expires; revoked_at nil means active.
type KBShareLink struct {
	ID        string       `json:"id"           gorm:"type:varchar(36);primaryKey"`
	TenantID  uint64       `json:"tenant_id"    gorm:"column:tenant_id;index"`
	KBID      string       `json:"kb_id"        gorm:"column:kb_id;index"`
	Token     string       `json:"token"        gorm:"type:varchar(64);not null;uniqueIndex"`
	Role      KBMemberRole `json:"role"         gorm:"type:varchar(20);not null;default:'viewer'"`
	CreatedBy string       `json:"created_by"   gorm:"type:varchar(36);not null;default:''"`
	// ExpiresAt nil means the link never expires.
	ExpiresAt  *time.Time `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	UseCount   int        `json:"use_count"     gorm:"not null;default:0"`
	LastUsedAt *time.Time `json:"last_used_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// TableName pins the storage name so migrations and GORM never diverge.
func (KBShareLink) TableName() string { return "kb_share_links" }

// IsRevoked reports whether the link was withdrawn by an administrator.
func (l *KBShareLink) IsRevoked() bool {
	return l != nil && l.RevokedAt != nil
}

// IsExpired reports whether the link's optional deadline has passed at now.
// A nil expires_at never expires.
func (l *KBShareLink) IsExpired(now time.Time) bool {
	if l == nil || l.ExpiresAt == nil {
		return false
	}
	return !now.Before(*l.ExpiresAt)
}

// IsUsable reports whether the link can still be redeemed at now.
func (l *KBShareLink) IsUsable(now time.Time) bool {
	return l != nil && !l.IsRevoked() && !l.IsExpired(now)
}
