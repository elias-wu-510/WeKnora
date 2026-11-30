package types

import "time"

// KBInvitationStatus is the lifecycle state of an email invitation to a
// knowledge base. Invitations start pending and end in exactly one terminal
// state: accepted, revoked, or expired (the lazy marker written when a
// pending invitation is observed past its expires_at).
type KBInvitationStatus string

const (
	KBInvitationStatusPending  KBInvitationStatus = "pending"
	KBInvitationStatusAccepted KBInvitationStatus = "accepted"
	KBInvitationStatusRevoked  KBInvitationStatus = "revoked"
	KBInvitationStatusExpired  KBInvitationStatus = "expired"
)

// IsValid reports whether the status is one of the four supported values.
func (s KBInvitationStatus) IsValid() bool {
	switch s {
	case KBInvitationStatusPending, KBInvitationStatusAccepted,
		KBInvitationStatusRevoked, KBInvitationStatusExpired:
		return true
	default:
		return false
	}
}

// KBInvitation is an email-addressed invitation to join a knowledge base at a
// per-KB role. The token is the join-link secret and is never serialised.
type KBInvitation struct {
	ID        string             `json:"id"         gorm:"type:varchar(36);primaryKey"`
	TenantID  uint64             `json:"tenant_id"  gorm:"column:tenant_id;index"`
	KBID      string             `json:"kb_id"      gorm:"column:kb_id;index"`
	Email     string             `json:"email"      gorm:"type:varchar(255);not null"`
	Role      KBMemberRole       `json:"role"       gorm:"type:varchar(20);not null;default:'viewer'"`
	Token     string             `json:"-"          gorm:"type:varchar(64);not null;uniqueIndex"`
	Status    KBInvitationStatus `json:"status"     gorm:"type:varchar(20);not null;default:'pending'"`
	InvitedBy string             `json:"invited_by" gorm:"type:varchar(36);not null;default:''"`
	// AcceptedBy is the user id that redeemed the invitation; nil until then.
	AcceptedBy *string    `json:"accepted_by" gorm:"type:varchar(36)"`
	ExpiresAt  time.Time  `json:"expires_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	DeletedAt  *time.Time `json:"-"         gorm:"index"`
}

// TableName pins the storage name so migrations and GORM never diverge.
func (KBInvitation) TableName() string { return "kb_invitations" }

// IsPending reports whether the invitation is still redeemable in principle
// (ignoring the clock; combine with IsExpired for the full check).
func (i *KBInvitation) IsPending() bool {
	return i != nil && i.Status == KBInvitationStatusPending
}

// IsExpired reports whether the invitation's deadline has passed at now.
func (i *KBInvitation) IsExpired(now time.Time) bool {
	if i == nil || i.ExpiresAt.IsZero() {
		return false
	}
	return !now.Before(i.ExpiresAt)
}

// IsUsable reports whether the invitation can still be accepted at now.
func (i *KBInvitation) IsUsable(now time.Time) bool {
	return i.IsPending() && !i.IsExpired(now)
}
