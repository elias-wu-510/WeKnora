package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Tencent/WeKnora/internal/application/service"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// KBJoinHandler serves the public join-link surface (/kb-join/:token).
//
// GET is intentionally unauthenticated so the join page can render the KB
// name, workspace, and granted role before the visitor signs in. POST is
// mounted behind the normal auth middleware and is the only method that
// mutates membership.
type KBJoinHandler struct {
	access interfaces.KBAccessService
}

// NewKBJoinHandler wires the join handler.
func NewKBJoinHandler(access interfaces.KBAccessService) *KBJoinHandler {
	return &KBJoinHandler{access: access}
}

// PreviewJoinToken godoc
// @Summary      查看知识库加入链接
// @Description  公开接口：返回邀请/分享链接对应的知识库、空间与角色，不包含被邀请邮箱
// @Tags         知识库
// @Produce      json
// @Param        token  path  string  true  "加入令牌"
// @Success      200  {object}  map[string]interface{}
// @Failure      404  {object}  map[string]interface{}
// @Failure      410  {object}  map[string]interface{}
// @Router       /kb-join/{token} [get]
func (h *KBJoinHandler) PreviewJoinToken(c *gin.Context) {
	token := strings.TrimSpace(c.Param("token"))
	preview, err := h.access.ResolveJoinToken(c.Request.Context(), token)
	if err != nil {
		c.Error(kbJoinHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": preview})
}

// AcceptJoinToken godoc
// @Summary      接受知识库邀请/分享链接
// @Description  登录后加入知识库；已是成员时幂等返回当前角色
// @Tags         知识库
// @Accept       json
// @Produce      json
// @Param        token  path  string  true  "加入令牌"
// @Success      200  {object}  map[string]interface{}
// @Failure      403  {object}  map[string]interface{}
// @Failure      404  {object}  map[string]interface{}
// @Failure      410  {object}  map[string]interface{}
// @Router       /kb-join/{token} [post]
func (h *KBJoinHandler) AcceptJoinToken(c *gin.Context) {
	caller := types.CallerFromContext(c.Request.Context())
	if caller.UserID == "" {
		c.Error(apperrors.NewUnauthorizedError("authentication required"))
		return
	}
	token := strings.TrimSpace(c.Param("token"))
	result, err := h.access.AcceptJoinToken(c.Request.Context(), token, caller.UserID)
	if err != nil {
		c.Error(kbJoinHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

// kbJoinHTTPError maps join-service errors onto the HTTP contract:
// unknown token 404, revoked/expired/accepted 410, email mismatch 403.
func kbJoinHTTPError(err error) error {
	switch {
	case errors.Is(err, service.ErrKBJoinTokenNotFound):
		return apperrors.NewNotFoundError("join link not found")
	case errors.Is(err, service.ErrKBJoinTokenInactive):
		return &apperrors.AppError{
			Code:     apperrors.ErrNotFound,
			Message:  "join link is no longer active",
			HTTPCode: http.StatusGone,
		}
	case errors.Is(err, service.ErrKBInvitationEmailMismatch):
		return apperrors.NewForbiddenError(service.ErrKBInvitationEmailMismatch.Error())
	default:
		return err
	}
}
