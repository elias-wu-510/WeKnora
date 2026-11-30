package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/WeKnora/internal/application/service"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// stubKBJoinAccess embeds the full service interface and overrides only the
// two methods the join handler calls.
type stubKBJoinAccess struct {
	interfaces.KBAccessService
	preview      *types.KBJoinPreview
	previewErr   error
	joinResult   *types.KBJoinResult
	joinErr      error
	receivedTok  string
	receivedUser string
}

func (s *stubKBJoinAccess) ResolveJoinToken(
	_ context.Context, token string,
) (*types.KBJoinPreview, error) {
	s.receivedTok = token
	return s.preview, s.previewErr
}

func (s *stubKBJoinAccess) AcceptJoinToken(
	_ context.Context, token, userID string,
) (*types.KBJoinResult, error) {
	s.receivedTok = token
	s.receivedUser = userID
	return s.joinResult, s.joinErr
}

func TestKBJoinPreview(t *testing.T) {
	expires := mustParseTime(t, "2026-12-07T00:00:00Z")
	cases := []struct {
		name       string
		preview    *types.KBJoinPreview
		err        error
		wantStatus int
		wantField  map[string]any
	}{
		{
			name: "pending invitation renders kb and workspace",
			preview: &types.KBJoinPreview{
				Kind: types.KBJoinTokenKindInvitation, KBID: "kb-1", KBName: "研发库",
				KBDescription: "内部资料", TenantName: "示例空间",
				Role: types.KBMemberContributor, ExpiresAt: &expires,
			},
			wantStatus: http.StatusOK,
			wantField: map[string]any{
				"kind": "invitation", "kb_id": "kb-1", "kb_name": "研发库",
				"tenant_name": "示例空间", "role": "contributor",
			},
		},
		{
			name: "share link renders viewer role without expiry",
			preview: &types.KBJoinPreview{
				Kind: types.KBJoinTokenKindShareLink, KBID: "kb-2", KBName: "公开库",
				TenantName: "示例空间", Role: types.KBMemberViewer,
			},
			wantStatus: http.StatusOK,
			wantField: map[string]any{
				"kind": "share_link", "kb_id": "kb-2", "role": "viewer",
			},
		},
		{
			name:       "unknown token is 404",
			err:        service.ErrKBJoinTokenNotFound,
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "accepted invitation is 410",
			err:        service.ErrKBJoinTokenInactive,
			wantStatus: http.StatusGone,
		},
		{
			name:       "revoked share link is 410",
			err:        service.ErrKBJoinTokenInactive,
			wantStatus: http.StatusGone,
		},
		{
			name:       "expired invitation is 410",
			err:        service.ErrKBJoinTokenInactive,
			wantStatus: http.StatusGone,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			access := &stubKBJoinAccess{preview: tc.preview, previewErr: tc.err}
			router := newKBJoinTestRouter(access)
			recorder := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/kb-join/tok-1", nil)
			router.ServeHTTP(recorder, req)

			require.Equal(t, tc.wantStatus, recorder.Code, recorder.Body.String())
			require.Equal(t, "tok-1", access.receivedTok)
			if tc.wantStatus != http.StatusOK {
				return
			}
			body := decodeJSONBody(t, recorder)
			require.Equal(t, true, body["success"])
			data, ok := body["data"].(map[string]any)
			require.True(t, ok)
			for key, want := range tc.wantField {
				require.Equal(t, want, data[key], "field %s", key)
			}
			// The invited email must never leak through the public preview.
			require.NotContains(t, data, "email")
		})
	}
}

func TestKBJoinAccept(t *testing.T) {
	cases := []struct {
		name       string
		caller     *types.Caller
		result     *types.KBJoinResult
		err        error
		wantStatus int
		wantRole   string
		wantBody   string
	}{
		{
			name:       "invitation accepted returns effective role",
			caller:     &types.Caller{TenantID: 1, UserID: "u-1", Role: types.TenantRoleViewer},
			result:     &types.KBJoinResult{KBID: "kb-1", KBName: "研发库", Role: types.KBMemberContributor},
			wantStatus: http.StatusOK,
			wantRole:   "contributor",
		},
		{
			name:       "share link join is idempotent for existing members",
			caller:     &types.Caller{TenantID: 1, UserID: "u-2", Role: types.TenantRoleViewer},
			result:     &types.KBJoinResult{KBID: "kb-1", KBName: "研发库", Role: types.KBMemberAdmin},
			wantStatus: http.StatusOK,
			wantRole:   "admin",
		},
		{
			name:       "email mismatch is 403 with contract message",
			caller:     &types.Caller{TenantID: 1, UserID: "u-3", Role: types.TenantRoleViewer},
			err:        service.ErrKBInvitationEmailMismatch,
			wantStatus: http.StatusForbidden,
			wantBody:   "invitation email does not match",
		},
		{
			name:       "revoked link is 410",
			caller:     &types.Caller{TenantID: 1, UserID: "u-4", Role: types.TenantRoleViewer},
			err:        service.ErrKBJoinTokenInactive,
			wantStatus: http.StatusGone,
		},
		{
			name:       "unknown token is 404",
			caller:     &types.Caller{TenantID: 1, UserID: "u-5", Role: types.TenantRoleViewer},
			err:        service.ErrKBJoinTokenNotFound,
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "anonymous caller is 401",
			wantStatus: http.StatusUnauthorized,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			access := &stubKBJoinAccess{joinResult: tc.result, joinErr: tc.err}
			router := newKBJoinTestRouter(access)
			recorder := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/kb-join/tok-2", nil)
			if tc.caller != nil {
				req = req.WithContext(types.WithCaller(req.Context(), *tc.caller))
			}
			router.ServeHTTP(recorder, req)

			require.Equal(t, tc.wantStatus, recorder.Code, recorder.Body.String())
			if tc.wantStatus == http.StatusOK {
				body := decodeJSONBody(t, recorder)
				data, ok := body["data"].(map[string]any)
				require.True(t, ok)
				require.Equal(t, "kb-1", data["kb_id"])
				require.Equal(t, tc.wantRole, data["role"])
				require.Equal(t, tc.caller.UserID, access.receivedUser)
			}
			if tc.wantBody != "" {
				require.Contains(t, recorder.Body.String(), tc.wantBody)
			}
		})
	}
}

func newKBJoinTestRouter(access interfaces.KBAccessService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	h := NewKBJoinHandler(access)
	router.GET("/kb-join/:token", h.PreviewJoinToken)
	router.POST("/kb-join/:token", h.AcceptJoinToken)
	return router
}

func mustParseTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	require.NoError(t, err)
	return parsed
}

func decodeJSONBody(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), recorder.Body.String())
	return body
}
