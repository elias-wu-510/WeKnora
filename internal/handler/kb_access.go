package handler

import (
	stderrors "errors"
	"net/http"
	"strings"

	"github.com/Tencent/WeKnora/internal/application/access"
	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/application/service"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

// resolvedKBAccess reuses only a grant for this caller and this resource. A
// Viewer grant cannot satisfy an Editor check after the tenant context switches.
func resolvedKBAccess(c *gin.Context, kbID string, required types.OrgMemberRole) (*access.KBAccess, bool) {
	grant, ok := middleware.KBAccessFromContext(c)
	return grant, ok && grant.KnowledgeBase != nil && grant.KnowledgeBase.ID == kbID &&
		grant.Caller == middleware.KBAccessRequest(c).Caller &&
		access.HasKBGrant(grant.WithGrant(c.Request.Context()), kbID, grant.EffectiveTenantID, required)
}

// resolveHandlerKBAccess is also used by body/query-based endpoints that cannot
// resolve a single KB in route middleware. It always enforces access, preserving
// the handler checks even when the middleware's RBAC rollout flag is disabled.
func resolveHandlerKBAccess(c *gin.Context, kbID string, kbService middleware.KBLookup,
	shares interfaces.KBShareService, agents interfaces.AgentShareService,
) (*access.KBAccess, error) {
	return resolveHandlerKBAccessFor(c, kbID, kbService, shares, agents, types.OrgRoleViewer)
}

func resolveHandlerKBAccessFor(c *gin.Context, kbID string, kbService middleware.KBLookup,
	shares interfaces.KBShareService, agents interfaces.AgentShareService, required types.OrgMemberRole,
) (*access.KBAccess, error) {
	ctx := c.Request.Context()
	request := middleware.KBAccessRequest(c)
	if request.Caller.TenantID == 0 {
		return nil, apperrors.NewUnauthorizedError("Unauthorized")
	}
	if kbID == "" {
		return nil, apperrors.NewBadRequestError("Knowledge base ID cannot be empty")
	}
	if err := requireTenantAPIKeyKnowledgeBase(ctx, kbID); err != nil {
		return nil, err
	}
	if grant, ok := resolvedKBAccess(c, kbID, required); ok {
		return grant, nil
	}
	kb, err := kbService.GetKnowledgeBaseByID(ctx, kbID)
	if err != nil {
		if stderrors.Is(err, repository.ErrKnowledgeBaseNotFound) {
			return nil, apperrors.NewNotFoundError("knowledge base not found")
		}
		logger.ErrorWithFields(ctx, err, nil)
		return nil, apperrors.NewInternalServerError(err.Error())
	}
	request.KBMemberRole = middleware.LookupKBMemberRole(ctx, kbService, kb.ID, request.Caller.UserID)
	grant, err := access.ResolveKB(ctx, request, kb, required, shares, agents)
	if err == nil {
		// Preserve authorization for body-based routes without changing the
		// execution tenant until the handler performs its resource operation.
		c.Request = c.Request.WithContext(grant.WithGrant(ctx))
	}
	return grant, kbAccessHTTPError(err)
}

func kbAccessHTTPError(err error) error {
	switch {
	case stderrors.Is(err, access.ErrUnauthorized):
		return apperrors.NewUnauthorizedError("Unauthorized")
	case stderrors.Is(err, access.ErrNotFound):
		return apperrors.NewNotFoundError("knowledge base not found")
	case stderrors.Is(err, access.ErrForbidden):
		return apperrors.NewForbiddenError("Permission denied to access this knowledge base")
	case stderrors.Is(err, access.ErrInvalidAgentSource):
		return apperrors.NewBadRequestError("invalid agent_source_tenant_id")
	default:
		return err
	}
}

// KBAccessHandler serves the KB administration surface for the two join
// flows: email invitations and share links. Authorization mirrors member
// management (workspace owner/admin, KB owner/creator, or kb_members admin).
type KBAccessHandler struct {
	access    interfaces.KBAccessService
	kbService interfaces.KnowledgeBaseService
}

// NewKBAccessHandler wires the invitation/share-link admin handler.
func NewKBAccessHandler(
	access interfaces.KBAccessService, kbService interfaces.KnowledgeBaseService,
) *KBAccessHandler {
	return &KBAccessHandler{access: access, kbService: kbService}
}

// requireKBAdmin reports whether the caller may manage this KB's invitations
// and share links. It mirrors KnowledgeBaseHandler.requireKBAdmin.
func (h *KBAccessHandler) requireKBAdmin(c *gin.Context, kb *types.KnowledgeBase) bool {
	caller := types.CallerFromContext(c.Request.Context())
	if kb.TenantID != caller.TenantID {
		return false
	}
	if caller.Role == types.TenantRoleOwner || caller.Role == types.TenantRoleAdmin {
		return true
	}
	if caller.UserID == "" {
		return false
	}
	if kb.OwnerUserID == caller.UserID || kb.CreatorID == caller.UserID {
		return true
	}
	return h.kbService.KBMemberRole(c.Request.Context(), kb.ID, caller.UserID) == types.KBMemberAdmin
}

// adminKnowledgeBase resolves :id and enforces KB-admin rights, writing the
// HTTP error itself when the caller is rejected.
func (h *KBAccessHandler) adminKnowledgeBase(c *gin.Context) (*types.KnowledgeBase, bool) {
	kbID := c.Param("id")
	var kb *types.KnowledgeBase
	if grant, ok := middleware.KBAccessFromContext(c); ok &&
		grant.KnowledgeBase != nil && grant.KnowledgeBase.ID == kbID {
		kb = grant.KnowledgeBase
	} else {
		loaded, err := h.kbService.GetKnowledgeBaseByID(c.Request.Context(), kbID)
		if err != nil {
			if stderrors.Is(err, repository.ErrKnowledgeBaseNotFound) {
				c.Error(apperrors.NewNotFoundError("knowledge base not found"))
				return nil, false
			}
			c.Error(err)
			return nil, false
		}
		kb = loaded
	}
	if !h.requireKBAdmin(c, kb) {
		c.Error(apperrors.NewForbiddenError(
			"only knowledge base admins can manage invitations and share links"))
		return nil, false
	}
	return kb, true
}

// invitationPath is the UI path embedded in responses (contract shape).
func invitationPath(token string) string { return "/join/" + token }

// CreateKBInvitation godoc
// @Summary      邀请成员加入知识库
// @Description  仅库管理员可调用；重复邀请同一 pending 邮箱返回 409 与已有邀请 id
// @Tags         知识库
// @Accept       json
// @Produce      json
// @Param        id    path  string  true  "知识库ID"
// @Param        body  body  object  true  "{email, role}"
// @Success      201  {object}  map[string]interface{}
// @Router       /knowledge-bases/{id}/invitations [post]
func (h *KBAccessHandler) CreateKBInvitation(c *gin.Context) {
	kb, ok := h.adminKnowledgeBase(c)
	if !ok {
		return
	}
	var req struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError("Invalid request parameters").WithDetails(err.Error()))
		return
	}
	caller := types.CallerFromContext(c.Request.Context())
	invitation, err := h.access.CreateInvitation(
		c.Request.Context(), kb, req.Email, types.KBMemberRole(req.Role), caller.UserID)
	if err != nil {
		var conflict *service.PendingInvitationExistsError
		if stderrors.As(err, &conflict) && conflict.Invitation != nil {
			c.Error(apperrors.NewConflictError(
				"an invitation for this email is already pending").WithDetails(map[string]any{
				"id":            conflict.Invitation.ID,
				"invitation_id": conflict.Invitation.ID,
			}))
			return
		}
		c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"success": true,
		"data": gin.H{
			"id":          invitation.ID,
			"email":       invitation.Email,
			"role":        invitation.Role,
			"status":      invitation.Status,
			"expires_at":  invitation.ExpiresAt,
			"invite_path": invitationPath(invitation.Token),
			"created_at":  invitation.CreatedAt,
		},
	})
}

// ListKBInvitations godoc
// @Summary      知识库邀请列表
// @Description  status=pending（默认）或 all；列表前会惰性标记过期邀请
// @Tags         知识库
// @Produce      json
// @Param        id      path   string  true   "知识库ID"
// @Param        status  query  string  false  "pending|all"
// @Success      200  {object}  map[string]interface{}
// @Router       /knowledge-bases/{id}/invitations [get]
func (h *KBAccessHandler) ListKBInvitations(c *gin.Context) {
	kb, ok := h.adminKnowledgeBase(c)
	if !ok {
		return
	}
	status := strings.ToLower(strings.TrimSpace(c.DefaultQuery("status", "pending")))
	var includeAll bool
	switch status {
	case "", "pending":
		includeAll = false
	case "all":
		includeAll = true
	default:
		c.Error(apperrors.NewBadRequestError("status must be pending or all"))
		return
	}
	invitations, err := h.access.ListInvitations(c.Request.Context(), kb.ID, includeAll)
	if err != nil {
		c.Error(err)
		return
	}
	data := make([]gin.H, 0, len(invitations))
	for _, invitation := range invitations {
		data = append(data, gin.H{
			"id":          invitation.ID,
			"email":       invitation.Email,
			"role":        invitation.Role,
			"status":      invitation.Status,
			"expires_at":  invitation.ExpiresAt,
			"created_at":  invitation.CreatedAt,
			"accepted_by": invitation.AcceptedBy,
		})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

// RevokeKBInvitation godoc
// @Summary      撤销知识库邀请
// @Description  仅可撤销 pending 状态的邀请
// @Tags         知识库
// @Produce      json
// @Param        id             path  string  true  "知识库ID"
// @Param        invitation_id  path  string  true  "邀请ID"
// @Success      200  {object}  map[string]interface{}
// @Router       /knowledge-bases/{id}/invitations/{invitation_id} [delete]
func (h *KBAccessHandler) RevokeKBInvitation(c *gin.Context) {
	kb, ok := h.adminKnowledgeBase(c)
	if !ok {
		return
	}
	caller := types.CallerFromContext(c.Request.Context())
	err := h.access.RevokeInvitation(
		c.Request.Context(), kb.ID, c.Param("invitation_id"), caller.UserID)
	if err != nil {
		switch {
		case stderrors.Is(err, service.ErrKBInvitationNotFound):
			c.Error(apperrors.NewNotFoundError("invitation not found"))
		case stderrors.Is(err, service.ErrKBInvitationNotPending):
			c.Error(apperrors.NewConflictError("invitation is not pending"))
		default:
			c.Error(err)
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// CreateKBShareLink godoc
// @Summary      创建知识库分享链接
// @Description  viewer 角色链接；expires_in_days 可选，1-365
// @Tags         知识库
// @Accept       json
// @Produce      json
// @Param        id    path  string  true  "知识库ID"
// @Param        body  body  object  true  "{expires_in_days}"
// @Success      201  {object}  map[string]interface{}
// @Router       /knowledge-bases/{id}/share-links [post]
func (h *KBAccessHandler) CreateKBShareLink(c *gin.Context) {
	kb, ok := h.adminKnowledgeBase(c)
	if !ok {
		return
	}
	var req struct {
		ExpiresInDays *int `json:"expires_in_days"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError("Invalid request parameters").WithDetails(err.Error()))
		return
	}
	caller := types.CallerFromContext(c.Request.Context())
	link, err := h.access.CreateShareLink(
		c.Request.Context(), kb, req.ExpiresInDays, caller.UserID)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"success": true,
		"data": gin.H{
			"id":         link.ID,
			"token":      link.Token,
			"path":       invitationPath(link.Token),
			"role":       link.Role,
			"expires_at": link.ExpiresAt,
			"created_at": link.CreatedAt,
		},
	})
}

// ListKBShareLinks godoc
// @Summary      知识库分享链接列表
// @Description  包含已撤销的链接
// @Tags         知识库
// @Produce      json
// @Param        id  path  string  true  "知识库ID"
// @Success      200  {object}  map[string]interface{}
// @Router       /knowledge-bases/{id}/share-links [get]
func (h *KBAccessHandler) ListKBShareLinks(c *gin.Context) {
	kb, ok := h.adminKnowledgeBase(c)
	if !ok {
		return
	}
	links, err := h.access.ListShareLinks(c.Request.Context(), kb.ID)
	if err != nil {
		c.Error(err)
		return
	}
	data := make([]gin.H, 0, len(links))
	for _, link := range links {
		data = append(data, gin.H{
			"id":           link.ID,
			"token":        link.Token,
			"path":         invitationPath(link.Token),
			"role":         link.Role,
			"expires_at":   link.ExpiresAt,
			"revoked_at":   link.RevokedAt,
			"use_count":    link.UseCount,
			"last_used_at": link.LastUsedAt,
			"created_at":   link.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

// RevokeKBShareLink godoc
// @Summary      撤销知识库分享链接
// @Tags         知识库
// @Produce      json
// @Param        id       path  string  true  "知识库ID"
// @Param        link_id  path  string  true  "链接ID"
// @Success      200  {object}  map[string]interface{}
// @Router       /knowledge-bases/{id}/share-links/{link_id} [delete]
func (h *KBAccessHandler) RevokeKBShareLink(c *gin.Context) {
	kb, ok := h.adminKnowledgeBase(c)
	if !ok {
		return
	}
	caller := types.CallerFromContext(c.Request.Context())
	err := h.access.RevokeShareLink(
		c.Request.Context(), kb.ID, c.Param("link_id"), caller.UserID)
	if err != nil {
		if stderrors.Is(err, service.ErrKBShareLinkNotFound) {
			c.Error(apperrors.NewNotFoundError("share link not found"))
			return
		}
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}
