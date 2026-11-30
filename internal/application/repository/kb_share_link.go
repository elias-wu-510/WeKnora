package repository

import (
	"context"
	"errors"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"gorm.io/gorm"
)

// kbShareLinkRepository implements interfaces.KBShareLinkRepository.
type kbShareLinkRepository struct {
	db *gorm.DB
}

// NewKBShareLinkRepository creates the GORM-backed share-link repository.
func NewKBShareLinkRepository(db *gorm.DB) interfaces.KBShareLinkRepository {
	return &kbShareLinkRepository{db: db}
}

// Create inserts a new share link.
func (r *kbShareLinkRepository) Create(ctx context.Context, link *types.KBShareLink) error {
	return r.db.WithContext(ctx).Create(link).Error
}

// GetByID returns the link or (nil, nil) when absent.
func (r *kbShareLinkRepository) GetByID(ctx context.Context, id string) (*types.KBShareLink, error) {
	return r.getOne(ctx, "id = ?", id)
}

// GetByToken returns the link or (nil, nil) when absent.
func (r *kbShareLinkRepository) GetByToken(ctx context.Context, token string) (*types.KBShareLink, error) {
	return r.getOne(ctx, "token = ?", token)
}

func (r *kbShareLinkRepository) getOne(
	ctx context.Context, query string, args ...any,
) (*types.KBShareLink, error) {
	var link types.KBShareLink
	err := r.db.WithContext(ctx).Where(query, args...).First(&link).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &link, nil
}

// ListByKB returns every link for the KB, revoked included, newest-first.
func (r *kbShareLinkRepository) ListByKB(ctx context.Context, kbID string) ([]*types.KBShareLink, error) {
	var links []*types.KBShareLink
	if err := r.db.WithContext(ctx).
		Where("kb_id = ?", kbID).
		Order("created_at DESC").
		Find(&links).Error; err != nil {
		return nil, err
	}
	return links, nil
}

// UpdateFields patches one row and refreshes updated_at.
func (r *kbShareLinkRepository) UpdateFields(
	ctx context.Context, id string, fields map[string]any,
) error {
	if len(fields) == 0 {
		return nil
	}
	fields["updated_at"] = time.Now()
	return r.db.WithContext(ctx).
		Model(&types.KBShareLink{}).
		Where("id = ?", id).
		Updates(fields).Error
}

// IncrementUse atomically records one redemption of the link.
func (r *kbShareLinkRepository) IncrementUse(ctx context.Context, id string, now time.Time) error {
	return r.db.WithContext(ctx).
		Model(&types.KBShareLink{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"use_count":    gorm.Expr("use_count + 1"),
			"last_used_at": now,
			"updated_at":   now,
		}).Error
}

// DeleteByKB hard-deletes every share link for a removed knowledge base.
func (r *kbShareLinkRepository) DeleteByKB(ctx context.Context, kbID string) error {
	return r.db.WithContext(ctx).Where("kb_id = ?", kbID).Delete(&types.KBShareLink{}).Error
}
