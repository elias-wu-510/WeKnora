package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/Tencent/WeKnora/internal/types"
)

// TestKBInvitationShareLinkSQLiteMigration runs the real SQLite migration and
// then exercises both repositories against it. It is the regression guard for
// the DATETIME column choice: a TEXT timestamp would scan as string and fail
// here.
func TestKBInvitationShareLinkSQLiteMigration(t *testing.T) {
	migrationPath := filepath.Join("..", "..", "..", "migrations", "sqlite",
		"000037_kb_invitations_share_links.up.sql")
	migration, err := os.ReadFile(migrationPath)
	require.NoError(t, err, "read migration %s", migrationPath)

	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(migration)).Error)

	ctx := context.Background()
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	invitations := NewKBInvitationRepository(db)
	links := NewKBShareLinkRepository(db)

	invitation := &types.KBInvitation{
		ID: uuid.NewString(), TenantID: 7, KBID: "kb-1", Email: "alice@example.com",
		Role: types.KBMemberContributor, Token: "invitation-token", Status: types.KBInvitationStatusPending,
		InvitedBy: "owner", ExpiresAt: now.Add(7 * 24 * time.Hour), CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, invitations.Create(ctx, invitation))

	loaded, err := invitations.GetByToken(ctx, "invitation-token")
	require.NoError(t, err)
	require.NotNil(t, loaded)
	require.True(t, loaded.ExpiresAt.Equal(invitation.ExpiresAt), "timestamp round-trips through DATETIME")

	pending, err := invitations.FindPendingByEmail(ctx, "kb-1", "alice@example.com")
	require.NoError(t, err)
	require.NotNil(t, pending)

	// An overdue row is flipped to expired and disappears from pending lists.
	overdue := &types.KBInvitation{
		ID: uuid.NewString(), TenantID: 7, KBID: "kb-1", Email: "bob@example.com",
		Role: types.KBMemberViewer, Token: "overdue-token", Status: types.KBInvitationStatusPending,
		ExpiresAt: now.Add(-time.Hour), CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, invitations.Create(ctx, overdue))
	changed, err := invitations.ExpirePending(ctx, "kb-1", now)
	require.NoError(t, err)
	require.EqualValues(t, 1, changed)
	pendingList, err := invitations.ListByKB(ctx, "kb-1", true)
	require.NoError(t, err)
	require.Len(t, pendingList, 1)

	// Share links: use_count is incremented atomically and last_used_at lands.
	link := &types.KBShareLink{
		ID: uuid.NewString(), TenantID: 7, KBID: "kb-1", Token: "share-token",
		Role: types.KBMemberViewer, CreatedBy: "owner", CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, links.Create(ctx, link))
	require.NoError(t, links.IncrementUse(ctx, link.ID, now))
	require.NoError(t, links.IncrementUse(ctx, link.ID, now))

	loadedLink, err := links.GetByToken(ctx, "share-token")
	require.NoError(t, err)
	require.NotNil(t, loadedLink)
	require.Equal(t, 2, loadedLink.UseCount)
	require.NotNil(t, loadedLink.LastUsedAt)
	require.False(t, loadedLink.IsRevoked())

	revokedAt := now.Add(time.Minute)
	require.NoError(t, links.UpdateFields(ctx, link.ID, map[string]any{"revoked_at": &revokedAt}))
	loadedLink, err = links.GetByID(ctx, link.ID)
	require.NoError(t, err)
	require.True(t, loadedLink.IsRevoked())
	require.False(t, loadedLink.IsUsable(now))
}
