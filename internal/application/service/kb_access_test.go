package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// ---------------------------------------------------------------------------
// Stubs
// ---------------------------------------------------------------------------

type stubInvitationRepo struct {
	interfaces.KBInvitationRepository
	rows []*types.KBInvitation
}

func (s *stubInvitationRepo) Create(_ context.Context, invitation *types.KBInvitation) error {
	s.rows = append(s.rows, invitation)
	return nil
}

func (s *stubInvitationRepo) GetByID(_ context.Context, id string) (*types.KBInvitation, error) {
	for _, row := range s.rows {
		if row.ID == id {
			return row, nil
		}
	}
	return nil, nil
}

func (s *stubInvitationRepo) GetByToken(_ context.Context, token string) (*types.KBInvitation, error) {
	for _, row := range s.rows {
		if row.Token == token {
			return row, nil
		}
	}
	return nil, nil
}

func (s *stubInvitationRepo) FindPendingByEmail(
	_ context.Context, kbID, email string,
) (*types.KBInvitation, error) {
	for _, row := range s.rows {
		if row.KBID == kbID && row.Email == email && row.Status == types.KBInvitationStatusPending {
			return row, nil
		}
	}
	return nil, nil
}

func (s *stubInvitationRepo) ListByKB(
	_ context.Context, kbID string, onlyPending bool,
) ([]*types.KBInvitation, error) {
	var out []*types.KBInvitation
	for _, row := range s.rows {
		if row.KBID != kbID {
			continue
		}
		if onlyPending && row.Status != types.KBInvitationStatusPending {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

func (s *stubInvitationRepo) UpdateFields(
	_ context.Context, id string, fields map[string]any,
) error {
	for _, row := range s.rows {
		if row.ID != id {
			continue
		}
		if status, ok := fields["status"].(string); ok {
			row.Status = types.KBInvitationStatus(status)
		}
		if acceptedBy, ok := fields["accepted_by"].(string); ok {
			row.AcceptedBy = &acceptedBy
		}
	}
	return nil
}

func (s *stubInvitationRepo) ExpirePending(
	_ context.Context, kbID string, now time.Time,
) (int64, error) {
	var changed int64
	for _, row := range s.rows {
		if kbID != "" && row.KBID != kbID {
			continue
		}
		if row.Status == types.KBInvitationStatusPending && row.IsExpired(now) {
			row.Status = types.KBInvitationStatusExpired
			changed++
		}
	}
	return changed, nil
}

type stubShareLinkRepo struct {
	interfaces.KBShareLinkRepository
	rows []*types.KBShareLink
}

func (s *stubShareLinkRepo) Create(_ context.Context, link *types.KBShareLink) error {
	s.rows = append(s.rows, link)
	return nil
}

func (s *stubShareLinkRepo) GetByID(_ context.Context, id string) (*types.KBShareLink, error) {
	for _, row := range s.rows {
		if row.ID == id {
			return row, nil
		}
	}
	return nil, nil
}

func (s *stubShareLinkRepo) GetByToken(_ context.Context, token string) (*types.KBShareLink, error) {
	for _, row := range s.rows {
		if row.Token == token {
			return row, nil
		}
	}
	return nil, nil
}

func (s *stubShareLinkRepo) ListByKB(_ context.Context, kbID string) ([]*types.KBShareLink, error) {
	var out []*types.KBShareLink
	for _, row := range s.rows {
		if row.KBID == kbID {
			out = append(out, row)
		}
	}
	return out, nil
}

func (s *stubShareLinkRepo) UpdateFields(_ context.Context, id string, fields map[string]any) error {
	for _, row := range s.rows {
		if row.ID != id {
			continue
		}
		if revokedAt, ok := fields["revoked_at"].(*time.Time); ok {
			row.RevokedAt = revokedAt
		}
	}
	return nil
}

func (s *stubShareLinkRepo) IncrementUse(_ context.Context, id string, now time.Time) error {
	for _, row := range s.rows {
		if row.ID == id {
			row.UseCount++
			row.LastUsedAt = &now
		}
	}
	return nil
}

type stubKBAccessKBRepo struct {
	interfaces.KnowledgeBaseRepository
	kb      *types.KnowledgeBase
	members map[string]*types.KBMember
}

func newStubKBAccessKBRepo() *stubKBAccessKBRepo {
	return &stubKBAccessKBRepo{
		kb:      &types.KnowledgeBase{ID: "kb-1", TenantID: 7, Name: "研发库", Description: "内部资料"},
		members: map[string]*types.KBMember{},
	}
}

func (s *stubKBAccessKBRepo) GetKnowledgeBaseByID(
	_ context.Context, id string,
) (*types.KnowledgeBase, error) {
	if s.kb == nil || s.kb.ID != id {
		return nil, errStubKBNotFound
	}
	return s.kb, nil
}

func (s *stubKBAccessKBRepo) GetKBMember(
	_ context.Context, _, userID string,
) (*types.KBMember, error) {
	return s.members[userID], nil
}

func (s *stubKBAccessKBRepo) UpsertKBMember(
	_ context.Context, member *types.KBMember,
) (*types.KBMember, error) {
	existing := s.members[member.UserID]
	if existing == nil {
		existing = &types.KBMember{
			ID: "m-" + member.UserID, TenantID: member.TenantID,
			KBID: member.KBID, UserID: member.UserID, Role: member.Role,
		}
		s.members[member.UserID] = existing
		return existing, nil
	}
	existing.Role = member.Role
	return existing, nil
}

type stubKBAccessTenantService struct {
	interfaces.TenantService
	name string
}

func (s *stubKBAccessTenantService) GetTenantByID(
	_ context.Context, id uint64,
) (*types.Tenant, error) {
	return &types.Tenant{ID: id, Name: s.name}, nil
}

type stubKBAccessUserService struct {
	interfaces.UserService
	users map[string]*types.User
}

func (s *stubKBAccessUserService) GetUserByID(
	_ context.Context, id string,
) (*types.User, error) {
	return s.users[id], nil
}

type stubKBAccessAudit struct {
	interfaces.AuditLogService
	entries []*types.AuditLog
}

func (s *stubKBAccessAudit) Log(_ context.Context, entry *types.AuditLog) error {
	s.entries = append(s.entries, entry)
	return nil
}

var errStubKBNotFound = errors.New("stub kb not found")

// ---------------------------------------------------------------------------
// Fixture
// ---------------------------------------------------------------------------

type kbAccessFixture struct {
	service   *kbAccessService
	invites   *stubInvitationRepo
	links     *stubShareLinkRepo
	kbRepo    *stubKBAccessKBRepo
	users     *stubKBAccessUserService
	audit     *stubKBAccessAudit
	now       time.Time
	knowledge *types.KnowledgeBase
}

func newKBAccessFixture() *kbAccessFixture {
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	fixture := &kbAccessFixture{
		invites: &stubInvitationRepo{},
		links:   &stubShareLinkRepo{},
		kbRepo:  newStubKBAccessKBRepo(),
		users: &stubKBAccessUserService{users: map[string]*types.User{
			"u-1": {ID: "u-1", Email: "alice@example.com"},
			"u-2": {ID: "u-2", Email: "bob@example.com"},
		}},
		audit: &stubKBAccessAudit{},
		now:   now,
	}
	fixture.knowledge = fixture.kbRepo.kb
	fixture.service = &kbAccessService{
		invitations: fixture.invites,
		links:       fixture.links,
		kbRepo:      fixture.kbRepo,
		tenants:     &stubKBAccessTenantService{name: "示例空间"},
		users:       fixture.users,
		audit:       fixture.audit,
		now:         func() time.Time { return fixture.now },
	}
	return fixture
}

func (f *kbAccessFixture) seedInvitation(status types.KBInvitationStatus, expiresAt time.Time) *types.KBInvitation {
	row := &types.KBInvitation{
		ID: "inv-1", TenantID: 7, KBID: "kb-1", Email: "alice@example.com",
		Role: types.KBMemberContributor, Token: "tok-inv", Status: status,
		InvitedBy: "owner", ExpiresAt: expiresAt, CreatedAt: f.now, UpdatedAt: f.now,
	}
	f.invites.rows = append(f.invites.rows, row)
	return row
}

func (f *kbAccessFixture) seedShareLink(expiresAt *time.Time, revokedAt *time.Time) *types.KBShareLink {
	row := &types.KBShareLink{
		ID: "link-1", TenantID: 7, KBID: "kb-1", Token: "tok-link",
		Role: types.KBMemberViewer, CreatedBy: "owner", ExpiresAt: expiresAt,
		RevokedAt: revokedAt, CreatedAt: f.now, UpdatedAt: f.now,
	}
	f.links.rows = append(f.links.rows, row)
	return row
}

func (f *kbAccessFixture) auditActions() []types.AuditAction {
	actions := make([]types.AuditAction, 0, len(f.audit.entries))
	for _, entry := range f.audit.entries {
		actions = append(actions, entry.Action)
	}
	return actions
}

// ---------------------------------------------------------------------------
// Invitations
// ---------------------------------------------------------------------------

func TestCreateInvitation(t *testing.T) {
	t.Run("creates pending invitation with 7-day expiry", func(t *testing.T) {
		fixture := newKBAccessFixture()
		invitation, err := fixture.service.CreateInvitation(
			context.Background(), fixture.knowledge, " Alice@Example.com ",
			types.KBMemberContributor, "owner")
		require.NoError(t, err)
		require.Equal(t, "alice@example.com", invitation.Email)
		require.Equal(t, types.KBInvitationStatusPending, invitation.Status)
		require.Equal(t, types.KBMemberContributor, invitation.Role)
		require.Len(t, invitation.Token, 64)
		require.Equal(t, fixture.now.Add(7*24*time.Hour), invitation.ExpiresAt)
		require.Equal(t, []types.AuditAction{types.AuditActionKBInvitationSent}, fixture.auditActions())
	})

	t.Run("duplicate pending email conflicts with existing id", func(t *testing.T) {
		fixture := newKBAccessFixture()
		first, err := fixture.service.CreateInvitation(
			context.Background(), fixture.knowledge, "alice@example.com",
			types.KBMemberViewer, "owner")
		require.NoError(t, err)
		_, err = fixture.service.CreateInvitation(
			context.Background(), fixture.knowledge, "alice@example.com",
			types.KBMemberAdmin, "owner")
		var conflict *PendingInvitationExistsError
		require.ErrorAs(t, err, &conflict)
		require.Equal(t, first.ID, conflict.Invitation.ID)
	})

	t.Run("overdue pending invitation is replaced", func(t *testing.T) {
		fixture := newKBAccessFixture()
		fixture.seedInvitation(types.KBInvitationStatusPending, fixture.now.Add(-time.Hour))
		invitation, err := fixture.service.CreateInvitation(
			context.Background(), fixture.knowledge, "alice@example.com",
			types.KBMemberViewer, "owner")
		require.NoError(t, err)
		require.NotEqual(t, "inv-1", invitation.ID)
		require.Equal(t, types.KBInvitationStatusExpired, fixture.invites.rows[0].Status)
	})

	t.Run("invalid email and role are 400", func(t *testing.T) {
		fixture := newKBAccessFixture()
		for _, email := range []string{"", "not-an-email", "Name <alice@example.com>"} {
			_, err := fixture.service.CreateInvitation(
				context.Background(), fixture.knowledge, email, types.KBMemberViewer, "owner")
			var appErr *apperrors.AppError
			require.ErrorAs(t, err, &appErr)
			require.Equal(t, 400, appErr.HTTPCode)
		}
		_, err := fixture.service.CreateInvitation(
			context.Background(), fixture.knowledge, "alice@example.com",
			types.KBMemberRole("owner"), "owner")
		var appErr *apperrors.AppError
		require.ErrorAs(t, err, &appErr)
		require.Equal(t, 400, appErr.HTTPCode)
	})
}

func TestListInvitationsLazilyExpires(t *testing.T) {
	fixture := newKBAccessFixture()
	fixture.seedInvitation(types.KBInvitationStatusPending, fixture.now.Add(-time.Minute))
	fixture.seedInvitation(types.KBInvitationStatusPending, fixture.now.Add(time.Hour))

	pending, err := fixture.service.ListInvitations(context.Background(), "kb-1", false)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	require.Equal(t, types.KBInvitationStatusExpired, fixture.invites.rows[0].Status)

	all, err := fixture.service.ListInvitations(context.Background(), "kb-1", true)
	require.NoError(t, err)
	require.Len(t, all, 2)
}

func TestRevokeInvitation(t *testing.T) {
	t.Run("pending becomes revoked and is audited", func(t *testing.T) {
		fixture := newKBAccessFixture()
		fixture.seedInvitation(types.KBInvitationStatusPending, fixture.now.Add(time.Hour))
		require.NoError(t, fixture.service.RevokeInvitation(
			context.Background(), "kb-1", "inv-1", "owner"))
		require.Equal(t, types.KBInvitationStatusRevoked, fixture.invites.rows[0].Status)
		require.Equal(t, []types.AuditAction{types.AuditActionKBInvitationRevoked}, fixture.auditActions())
	})

	t.Run("terminal invitation is rejected", func(t *testing.T) {
		fixture := newKBAccessFixture()
		fixture.seedInvitation(types.KBInvitationStatusAccepted, fixture.now.Add(time.Hour))
		err := fixture.service.RevokeInvitation(context.Background(), "kb-1", "inv-1", "owner")
		require.ErrorIs(t, err, ErrKBInvitationNotPending)
		require.Empty(t, fixture.audit.entries)
	})

	t.Run("invitation from another kb is not found", func(t *testing.T) {
		fixture := newKBAccessFixture()
		fixture.seedInvitation(types.KBInvitationStatusPending, fixture.now.Add(time.Hour))
		err := fixture.service.RevokeInvitation(context.Background(), "kb-2", "inv-1", "owner")
		require.ErrorIs(t, err, ErrKBInvitationNotFound)
	})
}

// ---------------------------------------------------------------------------
// Share links
// ---------------------------------------------------------------------------

func TestCreateShareLink(t *testing.T) {
	fixture := newKBAccessFixture()
	link, err := fixture.service.CreateShareLink(
		context.Background(), fixture.knowledge, nil, "owner")
	require.NoError(t, err)
	require.Nil(t, link.ExpiresAt, "nil expires_in_days means never expires")
	require.Equal(t, types.KBMemberViewer, link.Role)
	require.Len(t, link.Token, 64)
	require.Equal(t, []types.AuditAction{types.AuditActionKBShareLinkCreated}, fixture.auditActions())

	days := 30
	expiring, err := fixture.service.CreateShareLink(
		context.Background(), fixture.knowledge, &days, "owner")
	require.NoError(t, err)
	require.NotNil(t, expiring.ExpiresAt)
	require.Equal(t, fixture.now.Add(30*24*time.Hour), *expiring.ExpiresAt)

	for _, invalid := range []int{0, -1, 366} {
		value := invalid
		_, err := fixture.service.CreateShareLink(
			context.Background(), fixture.knowledge, &value, "owner")
		var appErr *apperrors.AppError
		require.ErrorAs(t, err, &appErr, "days=%d", invalid)
		require.Equal(t, 400, appErr.HTTPCode)
	}
}

func TestRevokeShareLinkIsIdempotent(t *testing.T) {
	fixture := newKBAccessFixture()
	fixture.seedShareLink(nil, nil)
	require.NoError(t, fixture.service.RevokeShareLink(
		context.Background(), "kb-1", "link-1", "owner"))
	require.NotNil(t, fixture.links.rows[0].RevokedAt)
	require.NoError(t, fixture.service.RevokeShareLink(
		context.Background(), "kb-1", "link-1", "owner"))
	require.Len(t, fixture.audit.entries, 1, "revoking twice must not double-audit")

	err := fixture.service.RevokeShareLink(context.Background(), "kb-2", "link-1", "owner")
	require.ErrorIs(t, err, ErrKBShareLinkNotFound)
}

// ---------------------------------------------------------------------------
// Public preview
// ---------------------------------------------------------------------------

func TestResolveJoinToken(t *testing.T) {
	expired := time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name        string
		token       string
		seed        func(*kbAccessFixture)
		wantErr     error
		wantKind    types.KBJoinTokenKind
		wantRole    types.KBMemberRole
		wantExpired bool
	}{
		{
			name:  "pending invitation preview",
			token: "tok-inv",
			seed: func(f *kbAccessFixture) {
				f.seedInvitation(types.KBInvitationStatusPending, f.now.Add(time.Hour))
			},
			wantKind:    types.KBJoinTokenKindInvitation,
			wantRole:    types.KBMemberContributor,
			wantExpired: true,
		},
		{
			name:  "expired invitation is 410 and marked expired",
			token: "tok-inv",
			seed: func(f *kbAccessFixture) {
				f.seedInvitation(types.KBInvitationStatusPending, expired)
			},
			wantErr: ErrKBJoinTokenInactive,
		},
		{
			name:  "accepted invitation is 410",
			token: "tok-inv",
			seed: func(f *kbAccessFixture) {
				f.seedInvitation(types.KBInvitationStatusAccepted, f.now.Add(time.Hour))
			},
			wantErr: ErrKBJoinTokenInactive,
		},
		{
			name:  "revoked share link is 410",
			token: "tok-link",
			seed: func(f *kbAccessFixture) {
				revokedAt := f.now
				f.seedShareLink(nil, &revokedAt)
			},
			wantErr: ErrKBJoinTokenInactive,
		},
		{
			name:  "expired share link is 410",
			token: "tok-link",
			seed: func(f *kbAccessFixture) {
				past := expired
				f.seedShareLink(&past, nil)
			},
			wantErr: ErrKBJoinTokenInactive,
		},
		{
			name:  "share link preview never expires",
			token: "tok-link",
			seed: func(f *kbAccessFixture) {
				f.seedShareLink(nil, nil)
			},
			wantKind: types.KBJoinTokenKindShareLink,
			wantRole: types.KBMemberViewer,
		},
		{
			name:    "unknown token is 404",
			token:   "missing",
			seed:    func(*kbAccessFixture) {},
			wantErr: ErrKBJoinTokenNotFound,
		},
		{
			name:    "empty token is 404",
			token:   "  ",
			seed:    func(*kbAccessFixture) {},
			wantErr: ErrKBJoinTokenNotFound,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newKBAccessFixture()
			tc.seed(fixture)
			preview, err := fixture.service.ResolveJoinToken(context.Background(), tc.token)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantKind, preview.Kind)
			require.Equal(t, tc.wantRole, preview.Role)
			require.Equal(t, "研发库", preview.KBName)
			require.Equal(t, "示例空间", preview.TenantName)
			require.Equal(t, tc.wantExpired, preview.ExpiresAt != nil)
		})
	}
}

// ---------------------------------------------------------------------------
// Join
// ---------------------------------------------------------------------------

func TestAcceptInvitation(t *testing.T) {
	t.Run("email mismatch is rejected without mutating membership", func(t *testing.T) {
		fixture := newKBAccessFixture()
		fixture.seedInvitation(types.KBInvitationStatusPending, fixture.now.Add(time.Hour))
		_, err := fixture.service.AcceptJoinToken(context.Background(), "tok-inv", "u-2")
		require.ErrorIs(t, err, ErrKBInvitationEmailMismatch)
		require.Empty(t, fixture.kbRepo.members)
		require.Equal(t, types.KBInvitationStatusPending, fixture.invites.rows[0].Status)
	})

	t.Run("matching email accepts and grants the invited role", func(t *testing.T) {
		fixture := newKBAccessFixture()
		fixture.seedInvitation(types.KBInvitationStatusPending, fixture.now.Add(time.Hour))
		result, err := fixture.service.AcceptJoinToken(context.Background(), "tok-inv", "u-1")
		require.NoError(t, err)
		require.Equal(t, "kb-1", result.KBID)
		require.Equal(t, types.KBMemberContributor, result.Role)
		require.Equal(t, types.KBInvitationStatusAccepted, fixture.invites.rows[0].Status)
		require.Equal(t, "u-1", *fixture.invites.rows[0].AcceptedBy)
		require.Equal(t, types.KBMemberContributor, fixture.kbRepo.members["u-1"].Role)
		require.Equal(t, []types.AuditAction{types.AuditActionKBInvitationAccepted}, fixture.auditActions())
	})

	t.Run("re-submitting the same accepted invitation is idempotent", func(t *testing.T) {
		fixture := newKBAccessFixture()
		fixture.seedInvitation(types.KBInvitationStatusPending, fixture.now.Add(time.Hour))
		_, err := fixture.service.AcceptJoinToken(context.Background(), "tok-inv", "u-1")
		require.NoError(t, err)
		result, err := fixture.service.AcceptJoinToken(context.Background(), "tok-inv", "u-1")
		require.NoError(t, err)
		require.Equal(t, types.KBMemberContributor, result.Role)
		require.Len(t, fixture.audit.entries, 1, "idempotent retry must not re-audit")
	})

	t.Run("accepted invitation for another user is 410", func(t *testing.T) {
		fixture := newKBAccessFixture()
		acceptedBy := "u-2"
		row := fixture.seedInvitation(types.KBInvitationStatusAccepted, fixture.now.Add(time.Hour))
		row.AcceptedBy = &acceptedBy
		_, err := fixture.service.AcceptJoinToken(context.Background(), "tok-inv", "u-1")
		require.ErrorIs(t, err, ErrKBJoinTokenInactive)
	})

	t.Run("expired invitation is 410 and marked expired", func(t *testing.T) {
		fixture := newKBAccessFixture()
		fixture.seedInvitation(types.KBInvitationStatusPending, fixture.now.Add(-time.Second))
		_, err := fixture.service.AcceptJoinToken(context.Background(), "tok-inv", "u-1")
		require.ErrorIs(t, err, ErrKBJoinTokenInactive)
		require.Equal(t, types.KBInvitationStatusExpired, fixture.invites.rows[0].Status)
	})
}

func TestAcceptShareLink(t *testing.T) {
	t.Run("grants viewer and records a use", func(t *testing.T) {
		fixture := newKBAccessFixture()
		fixture.seedShareLink(nil, nil)
		result, err := fixture.service.AcceptJoinToken(context.Background(), "tok-link", "u-2")
		require.NoError(t, err)
		require.Equal(t, types.KBMemberViewer, result.Role)
		require.Equal(t, 1, fixture.links.rows[0].UseCount)
		require.NotNil(t, fixture.links.rows[0].LastUsedAt)
		require.Equal(t, types.KBMemberViewer, fixture.kbRepo.members["u-2"].Role)
		require.Equal(t, []types.AuditAction{types.AuditActionKBShareLinkUsed}, fixture.auditActions())
	})

	t.Run("existing higher role is preserved and counts another use", func(t *testing.T) {
		fixture := newKBAccessFixture()
		fixture.seedShareLink(nil, nil)
		fixture.kbRepo.members["u-1"] = &types.KBMember{
			ID: "m-u-1", TenantID: 7, KBID: "kb-1", UserID: "u-1", Role: types.KBMemberAdmin,
		}
		result, err := fixture.service.AcceptJoinToken(context.Background(), "tok-link", "u-1")
		require.NoError(t, err)
		require.Equal(t, types.KBMemberAdmin, result.Role)
		require.Equal(t, 1, fixture.links.rows[0].UseCount)
	})

	t.Run("revoked link is 410 and is not counted", func(t *testing.T) {
		fixture := newKBAccessFixture()
		revokedAt := fixture.now
		fixture.seedShareLink(nil, &revokedAt)
		_, err := fixture.service.AcceptJoinToken(context.Background(), "tok-link", "u-1")
		require.ErrorIs(t, err, ErrKBJoinTokenInactive)
		require.Equal(t, 0, fixture.links.rows[0].UseCount)
		require.Empty(t, fixture.audit.entries)
	})

	t.Run("unknown user is rejected", func(t *testing.T) {
		fixture := newKBAccessFixture()
		fixture.seedShareLink(nil, nil)
		_, err := fixture.service.AcceptJoinToken(context.Background(), "tok-link", "ghost")
		require.Error(t, err)
	})
}
