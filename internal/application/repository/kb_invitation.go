package repository

import (
	"context"
	"errors"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"gorm.io/gorm"
)

// kbInvitationRepository implements interfaces.KBInvitationRepository.
type kbInvitationRepository struct {
	db *gorm.DB
}

// NewKBInvitationRepository creates the GORM-backed invitation repository.
func NewKBInvitationRepository(db *gorm.DB) interfaces.KBInvitationRepository {
	return &kbInvitationRepository{db: db}
}

// Create inserts a new invitation row.
func (r *kbInvitationRepository) Create(ctx context.Context, invitation *types.KBInvitation) error {
	return r.db.WithContext(ctx).Create(invitation).Error
}

// GetByID returns the invitation or (nil, nil) when absent.
func (r *kbInvitationRepository) GetByID(ctx context.Context, id string) (*types.KBInvitation, error) {
	return r.getOne(ctx, "id = ?", id)
}

// GetByToken returns the invitation or (nil, nil) when absent.
func (r *kbInvitationRepository) GetByToken(ctx context.Context, token string) (*types.KBInvitation, error) {
	return r.getOne(ctx, "token = ?", token)
}

func (r *kbInvitationRepository) getOne(
	ctx context.Context, query string, args ...any,
) (*types.KBInvitation, error) {
	var invitation types.KBInvitation
	err := r.db.WithContext(ctx).
		Where(query+" AND deleted_at IS NULL", args...).
		First(&invitation).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &invitation, nil
}

// FindPendingByEmail returns the newest pending invitation for the pair.
func (r *kbInvitationRepository) FindPendingByEmail(
	ctx context.Context, kbID, email string,
) (*types.KBInvitation, error) {
	var invitation types.KBInvitation
	err := r.db.WithContext(ctx).
		Where(
			"kb_id = ? AND email = ? AND status = ? AND deleted_at IS NULL",
			kbID, email, string(types.KBInvitationStatusPending),
		).
		Order("created_at DESC").
		First(&invitation).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &invitation, nil
}

// ListByKB returns invitations newest-first.
func (r *kbInvitationRepository) ListByKB(
	ctx context.Context, kbID string, onlyPending bool,
) ([]*types.KBInvitation, error) {
	query := r.db.WithContext(ctx).
		Model(&types.KBInvitation{}).
		Where("kb_id = ? AND deleted_at IS NULL", kbID)
	if onlyPending {
		query = query.Where("status = ?", string(types.KBInvitationStatusPending))
	}
	var invitations []*types.KBInvitation
	if err := query.Order("created_at DESC").Find(&invitations).Error; err != nil {
		return nil, err
	}
	return invitations, nil
}

// UpdateFields patches one row. updated_at is always refreshed so callers do
// not have to remember it.
func (r *kbInvitationRepository) UpdateFields(
	ctx context.Context, id string, fields map[string]any,
) error {
	if len(fields) == 0 {
		return nil
	}
	fields["updated_at"] = time.Now()
	return r.db.WithContext(ctx).
		Model(&types.KBInvitation{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(fields).Error
}

// ExpirePending flips overdue pending invitations to expired.
func (r *kbInvitationRepository) ExpirePending(
	ctx context.Context, kbID string, now time.Time,
) (int64, error) {
	query := r.db.WithContext(ctx).
		Model(&types.KBInvitation{}).
		Where(
			"status = ? AND expires_at < ? AND deleted_at IS NULL",
			string(types.KBInvitationStatusPending), now,
		)
	if kbID != "" {
		query = query.Where("kb_id = ?", kbID)
	}
	result := query.Updates(map[string]any{
		"status":     string(types.KBInvitationStatusExpired),
		"updated_at": now,
	})
	return result.RowsAffected, result.Error
}

// DeleteByKB hard-deletes every invitation for a removed knowledge base.
func (r *kbInvitationRepository) DeleteByKB(ctx context.Context, kbID string) error {
	return r.db.WithContext(ctx).Where("kb_id = ?", kbID).Delete(&types.KBInvitation{}).Error
}
