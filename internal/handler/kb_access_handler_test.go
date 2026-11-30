package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/WeKnora/internal/application/service"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// stubKBAccessAdminService embeds the full service and overrides only what the
// admin handler calls.
type stubKBAccessAdminService struct {
	interfaces.KBAccessService
	createInvitation func(ctx context.Context, kb *types.KnowledgeBase, email string,
		role types.KBMemberRole, inviterID string) (*types.KBInvitation, error)
	listInvitations  func(ctx context.Context, kbID string, includeAll bool) ([]*types.KBInvitation, error)
	revokeInvitation func(ctx context.Context, kbID, invitationID, actorID string) error
	createShareLink  func(ctx context.Context, kb *types.KnowledgeBase,
		expiresInDays *int, creatorID string) (*types.KBShareLink, error)
	listShareLinks  func(ctx context.Context, kbID string) ([]*types.KBShareLink, error)
	revokeShareLink func(ctx context.Context, kbID, linkID, actorID string) error
}

func (s *stubKBAccessAdminService) CreateInvitation(
	ctx context.Context, kb *types.KnowledgeBase, email string,
	role types.KBMemberRole, inviterID string,
) (*types.KBInvitation, error) {
	return s.createInvitation(ctx, kb, email, role, inviterID)
}

func (s *stubKBAccessAdminService) ListInvitations(
	ctx context.Context, kbID string, includeAll bool,
) ([]*types.KBInvitation, error) {
	return s.listInvitations(ctx, kbID, includeAll)
}

func (s *stubKBAccessAdminService) RevokeInvitation(
	ctx context.Context, kbID, invitationID, actorID string,
) error {
	return s.revokeInvitation(ctx, kbID, invitationID, actorID)
}

func (s *stubKBAccessAdminService) CreateShareLink(
	ctx context.Context, kb *types.KnowledgeBase, expiresInDays *int, creatorID string,
) (*types.KBShareLink, error) {
	return s.createShareLink(ctx, kb, expiresInDays, creatorID)
}

func (s *stubKBAccessAdminService) ListShareLinks(
	ctx context.Context, kbID string,
) ([]*types.KBShareLink, error) {
	return s.listShareLinks(ctx, kbID)
}

func (s *stubKBAccessAdminService) RevokeShareLink(
	ctx context.Context, kbID, linkID, actorID string,
) error {
	return s.revokeShareLink(ctx, kbID, linkID, actorID)
}

func newKBAdminTestContext(
	t *testing.T, method, path, body string, caller types.Caller,
) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	c.Request = req.WithContext(types.WithCaller(req.Context(), caller))
	c.Params = gin.Params{{Key: "id", Value: "kb-1"}}
	return c, recorder
}

func TestKBAccessHandlerCreateInvitation(t *testing.T) {
	kb := &types.KnowledgeBase{ID: "kb-1", TenantID: 7, CreatorID: "owner"}
	serviceStub := func(invitation *types.KBInvitation, err error) *stubKBAccessAdminService {
		return &stubKBAccessAdminService{
			createInvitation: func(context.Context, *types.KnowledgeBase, string,
				types.KBMemberRole, string,
			) (*types.KBInvitation, error) {
				return invitation, err
			},
		}
	}
	kbService := &stubKBService{
		get: func(context.Context, string) (*types.KnowledgeBase, error) { return kb, nil },
	}

	t.Run("creator receives 201 with invite path", func(t *testing.T) {
		expires := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
		handler := NewKBAccessHandler(serviceStub(&types.KBInvitation{
			ID: "inv-1", Email: "alice@example.com", Role: types.KBMemberContributor,
			Token: "tok", Status: types.KBInvitationStatusPending, ExpiresAt: expires,
		}, nil), kbService)
		router := newKBAdminTestRouter(handler)
		recorder := serveWithCaller(t, router, http.MethodPost,
			"/knowledge-bases/kb-1/invitations",
			`{"email":"alice@example.com","role":"contributor"}`,
			types.Caller{TenantID: 7, UserID: "owner", Role: types.TenantRoleViewer})
		require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
		body := decodeJSONBody(t, recorder)
		data, ok := body["data"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "inv-1", data["id"])
		require.Equal(t, "alice@example.com", data["email"])
		require.Equal(t, "contributor", data["role"])
		require.Equal(t, "pending", data["status"])
		require.Equal(t, "/join/tok", data["invite_path"])
		require.Equal(t, "2026-12-07T09:00:00Z", data["expires_at"])
	})

	t.Run("workspace viewer who is not a KB admin gets 403", func(t *testing.T) {
		handler := NewKBAccessHandler(serviceStub(&types.KBInvitation{}, nil), kbService)
		c, _ := newKBAdminTestContext(t, http.MethodPost, "/knowledge-bases/kb-1/invitations",
			`{"email":"alice@example.com"}`,
			types.Caller{TenantID: 7, UserID: "stranger", Role: types.TenantRoleViewer})
		handler.CreateKBInvitation(c)
		require.Len(t, c.Errors, 1)
		require.Equal(t, http.StatusForbidden, errorHTTPStatus(t, c))
	})

	t.Run("kb_members admin may invite", func(t *testing.T) {
		handler := NewKBAccessHandler(serviceStub(&types.KBInvitation{
			ID: "inv-2", Email: "bob@example.com", Role: types.KBMemberViewer,
			Token: "tok2", Status: types.KBInvitationStatusPending,
		}, nil), &stubKBService{
			get:  func(context.Context, string) (*types.KnowledgeBase, error) { return kb, nil },
			role: types.KBMemberAdmin,
		})
		c, _ := newKBAdminTestContext(t, http.MethodPost, "/knowledge-bases/kb-1/invitations",
			`{"email":"bob@example.com"}`,
			types.Caller{TenantID: 7, UserID: "kb-admin", Role: types.TenantRoleViewer})
		handler.CreateKBInvitation(c)
		require.Empty(t, c.Errors)
	})
}

func TestKBAccessHandlerCreateInvitationResponses(t *testing.T) {
	kb := &types.KnowledgeBase{ID: "kb-1", TenantID: 7, CreatorID: "owner"}
	kbService := &stubKBService{
		get: func(context.Context, string) (*types.KnowledgeBase, error) { return kb, nil },
	}
	caller := types.Caller{TenantID: 7, UserID: "owner", Role: types.TenantRoleViewer}

	t.Run("duplicate pending invitation is 409 with existing id", func(t *testing.T) {
		handler := NewKBAccessHandler(&stubKBAccessAdminService{
			createInvitation: func(context.Context, *types.KnowledgeBase, string,
				types.KBMemberRole, string,
			) (*types.KBInvitation, error) {
				return nil, &service.PendingInvitationExistsError{
					Invitation: &types.KBInvitation{ID: "inv-existing"},
				}
			},
		}, kbService)
		router := newKBAdminTestRouter(handler)
		recorder := serveWithCaller(t, router, http.MethodPost,
			"/knowledge-bases/kb-1/invitations", `{"email":"alice@example.com"}`, caller)
		require.Equal(t, http.StatusConflict, recorder.Code, recorder.Body.String())
		require.Contains(t, recorder.Body.String(), "inv-existing")
	})

	t.Run("invalid status filter is 400", func(t *testing.T) {
		handler := NewKBAccessHandler(&stubKBAccessAdminService{}, kbService)
		router := newKBAdminTestRouter(handler)
		recorder := serveWithCaller(t, router, http.MethodGet,
			"/knowledge-bases/kb-1/invitations?status=bogus", "", caller)
		require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
	})

	t.Run("revoking a non-pending invitation is 409", func(t *testing.T) {
		handler := NewKBAccessHandler(&stubKBAccessAdminService{
			revokeInvitation: func(context.Context, string, string, string) error {
				return service.ErrKBInvitationNotPending
			},
		}, kbService)
		router := newKBAdminTestRouter(handler)
		recorder := serveWithCaller(t, router, http.MethodDelete,
			"/knowledge-bases/kb-1/invitations/inv-1", "", caller)
		require.Equal(t, http.StatusConflict, recorder.Code, recorder.Body.String())
	})

	t.Run("share link creation returns token and path", func(t *testing.T) {
		handler := NewKBAccessHandler(&stubKBAccessAdminService{
			createShareLink: func(context.Context, *types.KnowledgeBase,
				*int, string,
			) (*types.KBShareLink, error) {
				return &types.KBShareLink{
					ID: "link-1", Token: "share-tok", Role: types.KBMemberViewer,
					CreatedAt: time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC),
				}, nil
			},
		}, kbService)
		router := newKBAdminTestRouter(handler)
		recorder := serveWithCaller(t, router, http.MethodPost,
			"/knowledge-bases/kb-1/share-links", `{}`, caller)
		require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
		body := decodeJSONBody(t, recorder)
		data, ok := body["data"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "share-tok", data["token"])
		require.Equal(t, "/join/share-tok", data["path"])
		require.Equal(t, "viewer", data["role"])
	})
}

func newKBAdminTestRouter(handler *KBAccessHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	router.POST("/knowledge-bases/:id/invitations", handler.CreateKBInvitation)
	router.GET("/knowledge-bases/:id/invitations", handler.ListKBInvitations)
	router.DELETE("/knowledge-bases/:id/invitations/:invitation_id", handler.RevokeKBInvitation)
	router.POST("/knowledge-bases/:id/share-links", handler.CreateKBShareLink)
	router.GET("/knowledge-bases/:id/share-links", handler.ListKBShareLinks)
	router.DELETE("/knowledge-bases/:id/share-links/:link_id", handler.RevokeKBShareLink)
	return router
}

func serveWithCaller(
	t *testing.T, router *gin.Engine, method, path, body string, caller types.Caller,
) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req = req.WithContext(types.WithCaller(req.Context(), caller))
	router.ServeHTTP(recorder, req)
	return recorder
}

func errorHTTPStatus(t *testing.T, c *gin.Context) int {
	t.Helper()
	require.NotNil(t, c.Errors.Last())
	var appErr *apperrors.AppError
	require.True(t, errors.As(c.Errors.Last().Err, &appErr))
	return appErr.HTTPCode
}
