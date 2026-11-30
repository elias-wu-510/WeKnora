package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"

	apprepo "github.com/Tencent/WeKnora/internal/application/repository"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

const (
	// kbInvitationTTL is the fixed lifetime of an email invitation.
	kbInvitationTTL = 7 * 24 * time.Hour
	// kbShareLinkMaxDays caps the optional share-link lifetime at one year.
	kbShareLinkMaxDays = 365
)

var (
	// ErrKBJoinTokenNotFound means no invitation or share link carries the
	// token (HTTP 404).
	ErrKBJoinTokenNotFound = errors.New("join link not found")
	// ErrKBJoinTokenInactive covers revoked, expired, and already-accepted
	// tokens (HTTP 410).
	ErrKBJoinTokenInactive = errors.New("join link is no longer active")
	// ErrKBInvitationNotFound means the invitation does not belong to the KB.
	ErrKBInvitationNotFound = errors.New("invitation not found")
	// ErrKBInvitationNotPending means the invitation is already terminal.
	ErrKBInvitationNotPending = errors.New("invitation is not pending")
	// ErrKBInvitationEmailMismatch is returned when the signed-in user's email
	// differs from the invited address (HTTP 403).
	ErrKBInvitationEmailMismatch = errors.New("invitation email does not match")
	// ErrKBShareLinkNotFound means the link does not belong to the KB.
	ErrKBShareLinkNotFound = errors.New("share link not found")
)

// PendingInvitationExistsError signals the 409 conflict on duplicate pending
// invitations. The handler returns the existing invitation's id so the UI can
// offer "resend" instead of creating a second row.
type PendingInvitationExistsError struct {
	Invitation *types.KBInvitation
}

func (e *PendingInvitationExistsError) Error() string {
	return "an invitation for this email is already pending"
}

// kbAccessService implements interfaces.KBAccessService.
type kbAccessService struct {
	invitations interfaces.KBInvitationRepository
	links       interfaces.KBShareLinkRepository
	kbRepo      interfaces.KnowledgeBaseRepository
	tenants     interfaces.TenantService
	users       interfaces.UserService
	audit       interfaces.AuditLogService
	now         func() time.Time
}

// NewKBAccessService builds the invitation/share-link service.
func NewKBAccessService(
	invitations interfaces.KBInvitationRepository,
	links interfaces.KBShareLinkRepository,
	kbRepo interfaces.KnowledgeBaseRepository,
	tenants interfaces.TenantService,
	users interfaces.UserService,
	audit interfaces.AuditLogService,
) interfaces.KBAccessService {
	return &kbAccessService{
		invitations: invitations,
		links:       links,
		kbRepo:      kbRepo,
		tenants:     tenants,
		users:       users,
		audit:       audit,
		now:         time.Now,
	}
}

// CreateInvitation records an email invitation for the KB.
func (s *kbAccessService) CreateInvitation(
	ctx context.Context, kb *types.KnowledgeBase, email string,
	role types.KBMemberRole, inviterID string,
) (*types.KBInvitation, error) {
	if kb == nil {
		return nil, apperrors.NewBadRequestError("knowledge base is required")
	}
	normalized, err := normalizeInvitationEmail(email)
	if err != nil {
		return nil, err
	}
	if role == "" {
		role = types.KBMemberViewer
	}
	if !role.IsValid() {
		return nil, apperrors.NewBadRequestError("role must be viewer, contributor or admin")
	}

	now := s.now()
	if _, err := s.invitations.ExpirePending(ctx, kb.ID, now); err != nil {
		return nil, err
	}
	existing, err := s.invitations.FindPendingByEmail(ctx, kb.ID, normalized)
	if err != nil {
		return nil, err
	}
	if existing != nil && !existing.IsExpired(now) {
		return nil, &PendingInvitationExistsError{Invitation: existing}
	}

	token, err := newJoinToken()
	if err != nil {
		return nil, err
	}
	invitation := &types.KBInvitation{
		ID:        uuid.NewString(),
		TenantID:  kb.TenantID,
		KBID:      kb.ID,
		Email:     normalized,
		Role:      role,
		Token:     token,
		Status:    types.KBInvitationStatusPending,
		InvitedBy: inviterID,
		ExpiresAt: now.Add(kbInvitationTTL),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.invitations.Create(ctx, invitation); err != nil {
		return nil, err
	}
	recordKBActivity(
		ctx, s.audit, kb.TenantID, kb.ID,
		types.AuditActionKBInvitationSent, "kb_invitation", invitation.ID,
		types.AuditOutcomeSuccess,
		map[string]any{"email": invitation.Email, "role": string(invitation.Role)},
	)
	return invitation, nil
}

// ListInvitations lazily expires overdue rows, then lists the KB's invitations.
func (s *kbAccessService) ListInvitations(
	ctx context.Context, kbID string, includeAll bool,
) ([]*types.KBInvitation, error) {
	if _, err := s.invitations.ExpirePending(ctx, kbID, s.now()); err != nil {
		return nil, err
	}
	invitations, err := s.invitations.ListByKB(ctx, kbID, !includeAll)
	if err != nil {
		return nil, err
	}
	if invitations == nil {
		invitations = []*types.KBInvitation{}
	}
	return invitations, nil
}

// RevokeInvitation withdraws a pending invitation.
func (s *kbAccessService) RevokeInvitation(ctx context.Context, kbID, invitationID, actorID string) error {
	invitation, err := s.invitations.GetByID(ctx, invitationID)
	if err != nil {
		return err
	}
	if invitation == nil || invitation.KBID != kbID {
		return ErrKBInvitationNotFound
	}
	if invitation.Status != types.KBInvitationStatusPending {
		return ErrKBInvitationNotPending
	}
	if err := s.invitations.UpdateFields(ctx, invitation.ID, map[string]any{
		"status": string(types.KBInvitationStatusRevoked),
	}); err != nil {
		return err
	}
	recordKBActivity(
		ctx, s.audit, invitation.TenantID, kbID,
		types.AuditActionKBInvitationRevoked, "kb_invitation", invitation.ID,
		types.AuditOutcomeSuccess,
		map[string]any{"email": invitation.Email, "role": string(invitation.Role)},
	)
	return nil
}

// CreateShareLink creates a viewer link for the KB.
func (s *kbAccessService) CreateShareLink(
	ctx context.Context, kb *types.KnowledgeBase, expiresInDays *int, creatorID string,
) (*types.KBShareLink, error) {
	if kb == nil {
		return nil, apperrors.NewBadRequestError("knowledge base is required")
	}
	now := s.now()
	var expiresAt *time.Time
	if expiresInDays != nil {
		days := *expiresInDays
		if days < 1 || days > kbShareLinkMaxDays {
			return nil, apperrors.NewBadRequestError("expires_in_days must be between 1 and 365")
		}
		expiry := now.Add(time.Duration(days) * 24 * time.Hour)
		expiresAt = &expiry
	}
	token, err := newJoinToken()
	if err != nil {
		return nil, err
	}
	link := &types.KBShareLink{
		ID:        uuid.NewString(),
		TenantID:  kb.TenantID,
		KBID:      kb.ID,
		Token:     token,
		Role:      types.KBMemberViewer,
		CreatedBy: creatorID,
		ExpiresAt: expiresAt,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.links.Create(ctx, link); err != nil {
		return nil, err
	}
	details := map[string]any{
		"link_id": link.ID,
		"role":    string(link.Role),
	}
	if expiresAt != nil {
		details["expires_at"] = expiresAt.UTC().Format(time.RFC3339)
	} else {
		details["expires_at"] = nil
	}
	recordKBActivity(
		ctx, s.audit, kb.TenantID, kb.ID,
		types.AuditActionKBShareLinkCreated, "kb_share_link", link.ID,
		types.AuditOutcomeSuccess, details,
	)
	return link, nil
}

// ListShareLinks returns every link for the KB, revoked ones included.
func (s *kbAccessService) ListShareLinks(ctx context.Context, kbID string) ([]*types.KBShareLink, error) {
	links, err := s.links.ListByKB(ctx, kbID)
	if err != nil {
		return nil, err
	}
	if links == nil {
		links = []*types.KBShareLink{}
	}
	return links, nil
}

// RevokeShareLink withdraws a link. Revoking an already-revoked link is a
// no-op so a retried request stays idempotent.
func (s *kbAccessService) RevokeShareLink(ctx context.Context, kbID, linkID, actorID string) error {
	link, err := s.links.GetByID(ctx, linkID)
	if err != nil {
		return err
	}
	if link == nil || link.KBID != kbID {
		return ErrKBShareLinkNotFound
	}
	if link.IsRevoked() {
		return nil
	}
	now := s.now()
	if err := s.links.UpdateFields(ctx, link.ID, map[string]any{"revoked_at": &now}); err != nil {
		return err
	}
	recordKBActivity(
		ctx, s.audit, link.TenantID, kbID,
		types.AuditActionKBShareLinkRevoked, "kb_share_link", link.ID,
		types.AuditOutcomeSuccess, map[string]any{"link_id": link.ID},
	)
	return nil
}

// ResolveJoinToken returns the public preview for a join token.
// PurgeArtifactsForKB removes invitation and share-link rows that belonged to
// a knowledge base which is being deleted. Knowledge bases are soft-deleted, so
// no database cascade fires; DeleteKnowledgeBase calls this hook explicitly.
func (s *kbAccessService) PurgeArtifactsForKB(ctx context.Context, kbID string) error {
	if err := s.invitations.DeleteByKB(ctx, kbID); err != nil {
		return err
	}
	return s.links.DeleteByKB(ctx, kbID)
}

func (s *kbAccessService) ResolveJoinToken(
	ctx context.Context, token string,
) (*types.KBJoinPreview, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, ErrKBJoinTokenNotFound
	}
	now := s.now()

	invitation, err := s.invitations.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if invitation != nil {
		if invitation.IsPending() && invitation.IsExpired(now) {
			if err := s.invitations.UpdateFields(ctx, invitation.ID, map[string]any{
				"status": string(types.KBInvitationStatusExpired),
			}); err != nil {
				return nil, err
			}
			return nil, ErrKBJoinTokenInactive
		}
		if !invitation.IsPending() {
			return nil, ErrKBJoinTokenInactive
		}
		kb, tenantName, err := s.loadJoinKnowledgeBase(ctx, invitation.KBID)
		if err != nil {
			return nil, err
		}
		expiresAt := invitation.ExpiresAt
		return &types.KBJoinPreview{
			Kind:          types.KBJoinTokenKindInvitation,
			KBID:          kb.ID,
			KBName:        kb.Name,
			KBDescription: kb.Description,
			TenantName:    tenantName,
			Role:          invitation.Role,
			ExpiresAt:     &expiresAt,
		}, nil
	}

	link, err := s.links.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if link == nil {
		return nil, ErrKBJoinTokenNotFound
	}
	if !link.IsUsable(now) {
		return nil, ErrKBJoinTokenInactive
	}
	kb, tenantName, err := s.loadJoinKnowledgeBase(ctx, link.KBID)
	if err != nil {
		return nil, err
	}
	return &types.KBJoinPreview{
		Kind:          types.KBJoinTokenKindShareLink,
		KBID:          kb.ID,
		KBName:        kb.Name,
		KBDescription: kb.Description,
		TenantName:    tenantName,
		Role:          link.Role,
		ExpiresAt:     link.ExpiresAt,
	}, nil
}

// AcceptJoinToken redeems a token for the signed-in user.
func (s *kbAccessService) AcceptJoinToken(
	ctx context.Context, token, userID string,
) (*types.KBJoinResult, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, ErrKBJoinTokenNotFound
	}
	user, err := s.users.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, apperrors.NewUnauthorizedError("user not found")
	}
	userEmail := strings.ToLower(strings.TrimSpace(user.Email))
	now := s.now()

	invitation, err := s.invitations.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if invitation != nil {
		return s.acceptInvitation(ctx, invitation, userID, userEmail, now)
	}

	link, err := s.links.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if link == nil {
		return nil, ErrKBJoinTokenNotFound
	}
	return s.acceptShareLink(ctx, link, userID, now)
}

func (s *kbAccessService) acceptInvitation(
	ctx context.Context, invitation *types.KBInvitation,
	userID, userEmail string, now time.Time,
) (*types.KBJoinResult, error) {
	kb, err := s.kbRepo.GetKnowledgeBaseByID(ctx, invitation.KBID)
	if err != nil {
		if errors.Is(err, apprepo.ErrKnowledgeBaseNotFound) {
			return nil, ErrKBJoinTokenNotFound
		}
		return nil, err
	}

	// Re-submitting an already-accepted invitation for the same user is a
	// successful no-op (for example a double-clicked join button).
	alreadyAccepted := invitation.Status == types.KBInvitationStatusAccepted &&
		invitation.AcceptedBy != nil && *invitation.AcceptedBy == userID

	if !alreadyAccepted {
		if invitation.Status == types.KBInvitationStatusAccepted ||
			invitation.Status == types.KBInvitationStatusRevoked ||
			invitation.Status == types.KBInvitationStatusExpired {
			return nil, ErrKBJoinTokenInactive
		}
		if invitation.IsExpired(now) {
			if err := s.invitations.UpdateFields(ctx, invitation.ID, map[string]any{
				"status": string(types.KBInvitationStatusExpired),
			}); err != nil {
				return nil, err
			}
			return nil, ErrKBJoinTokenInactive
		}
		if userEmail == "" || !strings.EqualFold(userEmail, invitation.Email) {
			return nil, ErrKBInvitationEmailMismatch
		}
	}

	role, err := s.grantMemberRole(ctx, kb, userID, invitation.Role)
	if err != nil {
		return nil, err
	}

	if !alreadyAccepted {
		if err := s.invitations.UpdateFields(ctx, invitation.ID, map[string]any{
			"status":      string(types.KBInvitationStatusAccepted),
			"accepted_by": userID,
		}); err != nil {
			return nil, err
		}
		recordKBActivity(
			ctx, s.audit, kb.TenantID, kb.ID,
			types.AuditActionKBInvitationAccepted, "kb_invitation", invitation.ID,
			types.AuditOutcomeSuccess,
			map[string]any{"email": invitation.Email, "role": string(role)},
		)
	}

	return &types.KBJoinResult{KBID: kb.ID, KBName: kb.Name, Role: role}, nil
}

func (s *kbAccessService) acceptShareLink(
	ctx context.Context, link *types.KBShareLink, userID string, now time.Time,
) (*types.KBJoinResult, error) {
	if !link.IsUsable(now) {
		return nil, ErrKBJoinTokenInactive
	}
	kb, err := s.kbRepo.GetKnowledgeBaseByID(ctx, link.KBID)
	if err != nil {
		if errors.Is(err, apprepo.ErrKnowledgeBaseNotFound) {
			return nil, ErrKBJoinTokenNotFound
		}
		return nil, err
	}

	role, err := s.grantMemberRole(ctx, kb, userID, types.KBMemberViewer)
	if err != nil {
		return nil, err
	}
	if err := s.links.IncrementUse(ctx, link.ID, now); err != nil {
		return nil, err
	}
	recordKBActivity(
		ctx, s.audit, kb.TenantID, kb.ID,
		types.AuditActionKBShareLinkUsed, "kb_share_link", link.ID,
		types.AuditOutcomeSuccess,
		map[string]any{"link_id": link.ID, "role": string(role)},
	)
	return &types.KBJoinResult{KBID: kb.ID, KBName: kb.Name, Role: role}, nil
}

// grantMemberRole materialises the kb_members grant, keeping an existing
// higher role instead of downgrading it, and returns the effective role.
func (s *kbAccessService) grantMemberRole(
	ctx context.Context, kb *types.KnowledgeBase, userID string, role types.KBMemberRole,
) (types.KBMemberRole, error) {
	existing, err := s.kbRepo.GetKBMember(ctx, kb.ID, userID)
	if err != nil {
		return "", err
	}
	if existing != nil {
		if existing.Role.Level() >= role.Level() {
			return existing.Role, nil
		}
		if _, err := s.kbRepo.UpsertKBMember(ctx, &types.KBMember{
			TenantID: kb.TenantID,
			KBID:     kb.ID,
			UserID:   userID,
			Role:     role,
		}); err != nil {
			return "", err
		}
		return role, nil
	}
	if _, err := s.kbRepo.UpsertKBMember(ctx, &types.KBMember{
		TenantID: kb.TenantID,
		KBID:     kb.ID,
		UserID:   userID,
		Role:     role,
	}); err != nil {
		return "", err
	}
	return role, nil
}

// loadJoinKnowledgeBase resolves the KB and its workspace name for the public
// join preview. A deleted KB behaves like an unknown token.
func (s *kbAccessService) loadJoinKnowledgeBase(
	ctx context.Context, kbID string,
) (*types.KnowledgeBase, string, error) {
	kb, err := s.kbRepo.GetKnowledgeBaseByID(ctx, kbID)
	if err != nil {
		if errors.Is(err, apprepo.ErrKnowledgeBaseNotFound) {
			return nil, "", ErrKBJoinTokenNotFound
		}
		return nil, "", err
	}
	tenantName := ""
	if s.tenants != nil && kb.TenantID != 0 {
		if tenant, err := s.tenants.GetTenantByID(ctx, kb.TenantID); err == nil && tenant != nil {
			tenantName = tenant.Name
		}
	}
	return kb, tenantName, nil
}

// normalizeInvitationEmail lowercases and validates the invited address.
func normalizeInvitationEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" {
		return "", apperrors.NewBadRequestError("email is required")
	}
	if len(email) > 255 {
		return "", apperrors.NewBadRequestError("email is too long")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return "", apperrors.NewBadRequestError("invalid email address")
	}
	return email, nil
}

// newJoinToken returns a 32-byte random hex token (64 chars).
func newJoinToken() (string, error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate join token: %w", err)
	}
	return hex.EncodeToString(buffer), nil
}
