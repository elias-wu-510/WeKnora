/**
 * 知识库邀请、分享链接、加入与活动记录（C-Knowledge W5）。
 *
 * 管理端接口需要登录且要求库管理员权限；加入端预览 `/kb-join/:token`
 * 必须匿名可访问，因此不走 axios 实例（那套 401 → refresh → /login 的
 * 拦截会把公开页面直接踢去登录页），改用原生 fetch。
 */
import { del, get, post } from '@/utils/request';
import { getApiBaseUrl } from '@/utils/api-base';
import type {
  KnowledgeBaseMemberRole,
  ListKnowledgeBaseActivityParams,
} from '@/api/knowledge-base';
import { listKnowledgeBaseActivity } from '@/api/knowledge-base';
import type { ListAuditLogResponse } from '@/api/tenant/audit-log';

export type KbInvitationStatus = 'pending' | 'accepted' | 'revoked' | 'expired';

export interface KbInvitation {
  id: string;
  email: string;
  role: KnowledgeBaseMemberRole;
  status: KbInvitationStatus | string;
  expires_at?: string | null;
  created_at?: string;
  accepted_by?: string | null;
  /** 仅创建接口返回：服务端约定路径 `/join/<token>`。 */
  invite_path?: string;
}

export interface CreateKbInvitationPayload {
  email: string;
  role: KnowledgeBaseMemberRole;
}

export type KbShareLinkExpiry = 7 | 30 | 0;

export interface KbShareLink {
  id: string;
  token?: string;
  /** 服务端约定路径 `/join/<token>`。 */
  path?: string;
  role: KnowledgeBaseMemberRole | string;
  expires_at?: string | null;
  revoked_at?: string | null;
  use_count?: number;
  last_used_at?: string | null;
  created_at?: string;
}

export interface CreateKbShareLinkPayload {
  /** 省略 = 永久有效；后端范围 1–365 天。 */
  expires_in_days?: number;
}

export interface KbJoinPreview {
  kind: 'invitation' | 'share_link';
  kb_id: string;
  kb_name: string;
  kb_description?: string;
  tenant_name?: string;
  role: KnowledgeBaseMemberRole | string;
  expires_at?: string | null;
}

export interface KbJoinAccepted {
  kb_id: string;
  kb_name: string;
  role: KnowledgeBaseMemberRole | string;
}

interface ApiEnvelope<T> {
  success: boolean;
  data?: T;
  message?: string;
  error?: { code?: string; message?: string } | string;
}

function unwrapMessage(body: any): string {
  if (typeof body === 'string') return body;
  if (body && typeof body === 'object') {
    if (typeof body.error === 'string') return body.error;
    if (body.error && typeof body.error.message === 'string') return body.error.message;
    if (typeof body.message === 'string') return body.message;
  }
  return '';
}

/** 加入页错误：status 供页面区分 404 / 410 / 403。 */
export class KbJoinError extends Error {
  status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = 'KbJoinError';
    this.status = status;
  }
}

function kbJoinUrl(token: string): string {
  const base = getApiBaseUrl().replace(/\/+$/, '');
  return `${base}/api/v1/kb-join/${encodeURIComponent(token)}`;
}

/**
 * 公开预览加入链接。严禁附带登录凭据，也绝不触发登录跳转。
 */
export async function previewKbJoin(token: string): Promise<KbJoinPreview> {
  let response: Response;
  try {
    response = await fetch(kbJoinUrl(token), {
      method: 'GET',
      headers: {
        Accept: 'application/json',
        'Accept-Language': localStorage.getItem('locale') || 'zh-CN',
      },
    });
  } catch {
    throw new KbJoinError(0, '网络异常，请稍后重试');
  }

  let body: ApiEnvelope<KbJoinPreview> | null = null;
  try {
    body = (await response.json()) as ApiEnvelope<KbJoinPreview>;
  } catch {
    body = null;
  }

  if (!response.ok || !body?.success || !body.data) {
    if (response.status === 404 || response.status === 410) {
      throw new KbJoinError(
        response.status,
        response.status === 404 ? '链接无效或已被删除' : '链接已失效或被撤销',
      );
    }
    throw new KbJoinError(
      response.status,
      unwrapMessage(body) || `加载邀请信息失败（HTTP ${response.status}）`,
    );
  }
  return body.data;
}

/** 接受邀请 / 使用分享链接加入知识库（需登录，幂等）。 */
export function acceptKbJoin(token: string) {
  return post(`/api/v1/kb-join/${encodeURIComponent(token)}`, {}) as unknown as Promise<
    ApiEnvelope<KbJoinAccepted>
  >;
}

/** GET /knowledge-bases/:id/invitations?status=pending|all */
export function listKbInvitations(kbId: string, status: 'pending' | 'all' = 'pending') {
  const qs = status === 'pending' ? '' : `?status=${status}`;
  return get(
    `/api/v1/knowledge-bases/${encodeURIComponent(kbId)}/invitations${qs}`,
  ) as unknown as Promise<ApiEnvelope<KbInvitation[]>>;
}

/** POST /knowledge-bases/:id/invitations */
export function createKbInvitation(kbId: string, payload: CreateKbInvitationPayload) {
  return post(
    `/api/v1/knowledge-bases/${encodeURIComponent(kbId)}/invitations`,
    payload,
  ) as unknown as Promise<ApiEnvelope<KbInvitation>>;
}

/** DELETE /knowledge-bases/:id/invitations/:invitationId */
export function revokeKbInvitation(kbId: string, invitationId: string) {
  return del(
    `/api/v1/knowledge-bases/${encodeURIComponent(kbId)}/invitations/${encodeURIComponent(invitationId)}`,
  ) as unknown as Promise<ApiEnvelope<null>>;
}

/** GET /knowledge-bases/:id/share-links */
export function listKbShareLinks(kbId: string) {
  return get(
    `/api/v1/knowledge-bases/${encodeURIComponent(kbId)}/share-links`,
  ) as unknown as Promise<ApiEnvelope<KbShareLink[]>>;
}

/** POST /knowledge-bases/:id/share-links */
export function createKbShareLink(kbId: string, payload: CreateKbShareLinkPayload = {}) {
  return post(
    `/api/v1/knowledge-bases/${encodeURIComponent(kbId)}/share-links`,
    payload,
  ) as unknown as Promise<ApiEnvelope<KbShareLink>>;
}

/** DELETE /knowledge-bases/:id/share-links/:linkId */
export function revokeKbShareLink(kbId: string, linkId: string) {
  return del(
    `/api/v1/knowledge-bases/${encodeURIComponent(kbId)}/share-links/${encodeURIComponent(linkId)}`,
  ) as unknown as Promise<ApiEnvelope<null>>;
}

/** GET /knowledge-bases/:id/activity（复用现有审计查询，倒序 + after_id 游标）。 */
export function listKbActivity(kbId: string, params: ListKnowledgeBaseActivityParams = {}) {
  return listKnowledgeBaseActivity(kbId, params) as Promise<ListAuditLogResponse>;
}