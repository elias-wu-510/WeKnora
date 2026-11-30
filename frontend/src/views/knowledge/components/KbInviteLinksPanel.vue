<script setup lang="ts">
/**
 * 「邀请与链接」标签页：邮箱邀请 + 分享链接。
 *
 * 只有库管理员（can_manage_members）会看到生成/撤销入口；非管理员
 * 保持只读提示，且不发起任何管理端请求。
 */
import { computed, ref, watch } from 'vue';
import { MessagePlugin } from 'tdesign-vue-next';
import { copyToClipboard } from '@/utils/clipboard';
import { withAppBase } from '@/utils/basePath';
import { formatLocalDateTime } from '@/utils/datetime';
import {
  createKbInvitation,
  createKbShareLink,
  listKbInvitations,
  listKbShareLinks,
  revokeKbInvitation,
  revokeKbShareLink,
  type KbInvitation,
  type KbShareLink,
} from '@/api/kb-access';
import type { KnowledgeBaseMemberRole } from '@/api/knowledge-base';

const props = defineProps<{
  kbId: string;
  canManage: boolean;
  active: boolean;
}>();

const ROLE_OPTIONS = [
  { value: 'viewer', label: '只读' },
  { value: 'contributor', label: '可编辑' },
  { value: 'admin', label: '管理员' },
];
const ROLE_LABELS: Record<string, string> = {
  viewer: '只读',
  contributor: '可编辑',
  admin: '管理员',
};

// 与后端契约保持一致：7 / 30 天，0 表示永久。
const SHARE_EXPIRY_OPTIONS = [
  { value: 7, label: '7 天' },
  { value: 30, label: '30 天' },
  { value: 0, label: '永久有效' },
];

const invitations = ref<KbInvitation[]>([]);
const invitationsLoading = ref(false);
const inviteEmail = ref('');
const inviteRole = ref<KnowledgeBaseMemberRole>('viewer');
const inviteSubmitting = ref(false);
const createdInviteUrl = ref('');
const revokingInvitationId = ref('');

const shareLinks = ref<KbShareLink[]>([]);
const shareLinksLoading = ref(false);
const shareExpiry = ref<number>(7);
const shareSubmitting = ref(false);
const createdShareUrl = ref('');
const revokingLinkId = ref('');

const roleLabel = (role?: string) => (role && ROLE_LABELS[role]) || role || '—';

/** 服务端返回 `/join/<token>`；拼上当前部署 base，复制出去才是可打开的地址。 */
const buildJoinUrl = (path?: string, token?: string) => {
  const raw = path && path.trim() ? path.trim() : token ? `/join/${token}` : '';
  if (!raw) return '';
  const normalized = raw.startsWith('/') ? raw : `/${raw}`;
  return `${window.location.origin}${withAppBase(normalized)}`;
};

const isRevoked = (item: KbShareLink) => Boolean(item.revoked_at);

const copyLink = async (url: string) => {
  if (!url) return;
  const ok = await copyToClipboard(url);
  if (ok) MessagePlugin.success('链接已复制');
  else MessagePlugin.error('复制失败，请手动选择链接');
};

const loadInvitations = async () => {
  if (!props.canManage || !props.kbId) return;
  invitationsLoading.value = true;
  try {
    // 拉全部状态：撤销后要留在列表里置灰，而不是凭空消失。
    const resp = await listKbInvitations(props.kbId, 'all');
    invitations.value = resp?.data || [];
  } catch (error: any) {
    MessagePlugin.error(error?.message || '加载邀请列表失败');
  } finally {
    invitationsLoading.value = false;
  }
};

const loadShareLinks = async () => {
  if (!props.canManage || !props.kbId) return;
  shareLinksLoading.value = true;
  try {
    const resp = await listKbShareLinks(props.kbId);
    shareLinks.value = resp?.data || [];
  } catch (error: any) {
    MessagePlugin.error(error?.message || '加载分享链接失败');
  } finally {
    shareLinksLoading.value = false;
  }
};

const reloadAll = () => {
  createdInviteUrl.value = '';
  createdShareUrl.value = '';
  void Promise.all([loadInvitations(), loadShareLinks()]);
};

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

const handleCreateInvitation = async () => {
  const email = inviteEmail.value.trim().toLowerCase();
  if (!EMAIL_RE.test(email)) {
    MessagePlugin.warning('请输入有效的邮箱地址');
    return;
  }
  inviteSubmitting.value = true;
  try {
    const resp = await createKbInvitation(props.kbId, {
      email,
      role: inviteRole.value,
    });
    const data = resp?.data;
    createdInviteUrl.value = buildJoinUrl(data?.invite_path);
    if (!createdInviteUrl.value) {
      MessagePlugin.warning('邀请已生成，但未返回邀请链接');
    } else {
      MessagePlugin.success('邀请已生成');
    }
    inviteEmail.value = '';
    await loadInvitations();
  } catch (error: any) {
    MessagePlugin.error(error?.message || '生成邀请失败');
  } finally {
    inviteSubmitting.value = false;
  }
};

const handleRevokeInvitation = async (invitation: KbInvitation) => {
  if (!invitation?.id) return;
  revokingInvitationId.value = invitation.id;
  try {
    await revokeKbInvitation(props.kbId, invitation.id);
    invitation.status = 'revoked';
    MessagePlugin.success('邀请已撤销');
  } catch (error: any) {
    MessagePlugin.error(error?.message || '撤销邀请失败');
  } finally {
    revokingInvitationId.value = '';
  }
};

const handleCreateShareLink = async () => {
  shareSubmitting.value = true;
  try {
    const payload = shareExpiry.value > 0 ? { expires_in_days: shareExpiry.value } : {};
    const resp = await createKbShareLink(props.kbId, payload);
    createdShareUrl.value = buildJoinUrl(resp?.data?.path, resp?.data?.token);
    if (createdShareUrl.value) MessagePlugin.success('分享链接已生成');
    await loadShareLinks();
  } catch (error: any) {
    MessagePlugin.error(error?.message || '生成分享链接失败');
  } finally {
    shareSubmitting.value = false;
  }
};

const handleRevokeShareLink = async (link: KbShareLink) => {
  if (!link?.id) return;
  revokingLinkId.value = link.id;
  try {
    await revokeKbShareLink(props.kbId, link.id);
    link.revoked_at = new Date().toISOString();
    MessagePlugin.success('分享链接已撤销');
  } catch (error: any) {
    MessagePlugin.error(error?.message || '撤销分享链接失败');
  } finally {
    revokingLinkId.value = '';
  }
};

// 首次切到本标签页才拉数据，避免打开成员弹窗就打两串管理端请求。
watch(
  () => props.active,
  (active) => {
    if (active) reloadAll();
  },
  { immediate: true },
);
</script>

<template>
  <div class="kb-access">
    <template v-if="!canManage">
      <p class="kb-members-readonly">仅知识库管理员可以生成邀请与分享链接。</p>
    </template>

    <template v-else>
      <section class="kb-access-section">
        <div class="kb-members-section-title">邀请成员</div>
        <p class="kb-access-hint">生成邀请链接并发送给成员，对方打开后登录即可加入。</p>
        <div class="kb-access-form">
          <t-input
            v-model="inviteEmail"
            class="kb-access-email"
            placeholder="输入成员邮箱"
            :maxlength="255"
            clearable
            data-guide="kb-invite-email"
            @enter="handleCreateInvitation"
          />
          <t-select
            v-model="inviteRole"
            class="kb-access-role"
            :options="ROLE_OPTIONS"
            data-guide="kb-invite-role"
          />
          <t-button
            theme="primary"
            class="kb-access-submit"
            :loading="inviteSubmitting"
            :disabled="!inviteEmail.trim()"
            data-guide="kb-invite-submit"
            @click="handleCreateInvitation"
          >
            生成邀请
          </t-button>
        </div>

        <div v-if="createdInviteUrl" class="kb-access-link">
          <t-input :value="createdInviteUrl" readonly class="kb-access-link-input" />
          <t-button variant="outline" @click="copyLink(createdInviteUrl)">复制</t-button>
        </div>

        <t-loading :loading="invitationsLoading" size="small">
          <div v-if="!invitationsLoading && invitations.length === 0" class="kb-access-empty">
            暂无待接受的邀请
          </div>
          <div v-else class="kb-access-list">
            <div
              v-for="invitation in invitations"
              :key="invitation.id"
              class="kb-access-row"
              :class="{ 'kb-access-row--muted': invitation.status !== 'pending' }"
            >
              <div class="kb-access-main">
                <span class="kb-access-title">{{ invitation.email }}</span>
                <span class="kb-access-meta">
                  {{ roleLabel(invitation.role) }} · 过期时间 {{ formatLocalDateTime(invitation.expires_at) }}
                </span>
              </div>
              <div class="kb-access-actions">
                <t-tag v-if="invitation.status === 'revoked'" theme="default" size="small" variant="light">
                  已撤销
                </t-tag>
                <t-tag
                  v-else-if="invitation.status === 'accepted'"
                  theme="success"
                  size="small"
                  variant="light"
                >
                  已接受
                </t-tag>
                <t-tag
                  v-else-if="invitation.status === 'expired'"
                  theme="warning"
                  size="small"
                  variant="light"
                >
                  已过期
                </t-tag>
                <t-popconfirm
                  v-if="invitation.status === 'pending'"
                  content="撤销后该邀请链接立即失效，确定撤销？"
                  @confirm="handleRevokeInvitation(invitation)"
                >
                  <t-button
                    theme="danger"
                    variant="text"
                    size="small"
                    :disabled="revokingInvitationId === invitation.id"
                  >
                    撤销
                  </t-button>
                </t-popconfirm>
              </div>
            </div>
          </div>
        </t-loading>
      </section>

      <section class="kb-access-section kb-access-section--divided">
        <div class="kb-members-section-title">分享链接</div>
        <p class="kb-access-hint">任何拿到链接的人登录后都会以只读成员身份加入。</p>
        <div class="kb-access-form">
          <t-select
            v-model="shareExpiry"
            class="kb-access-expiry"
            :options="SHARE_EXPIRY_OPTIONS"
          />
          <t-button
            theme="primary"
            :loading="shareSubmitting"
            data-guide="kb-share-create"
            @click="handleCreateShareLink"
          >
            生成链接
          </t-button>
        </div>

        <div v-if="createdShareUrl" class="kb-access-link">
          <t-input :value="createdShareUrl" readonly class="kb-access-link-input" />
          <t-button variant="outline" @click="copyLink(createdShareUrl)">复制</t-button>
        </div>

        <t-loading :loading="shareLinksLoading" size="small">
          <div v-if="!shareLinksLoading && shareLinks.length === 0" class="kb-access-empty">
            暂无分享链接
          </div>
          <div v-else class="kb-access-list">
            <div
              v-for="link in shareLinks"
              :key="link.id"
              class="kb-access-row"
              :class="{ 'kb-access-row--muted': isRevoked(link) }"
            >
              <div class="kb-access-main">
                <span class="kb-access-title">
                  {{ link.expires_at ? `有效期至 ${formatLocalDateTime(link.expires_at)}` : '永久有效' }}
                </span>
                <span class="kb-access-meta">
                  创建于 {{ formatLocalDateTime(link.created_at) }} · 已使用 {{ link.use_count ?? 0 }} 次
                </span>
              </div>
              <div class="kb-access-actions">
                <t-tag v-if="isRevoked(link)" theme="default" size="small" variant="light">已撤销</t-tag>
                <template v-else>
                  <t-button
                    variant="text"
                    size="small"
                    :disabled="!buildJoinUrl(link.path, link.token)"
                    @click="copyLink(buildJoinUrl(link.path, link.token))"
                  >
                    复制
                  </t-button>
                  <t-popconfirm
                    content="撤销后该分享链接立即失效，确定撤销？"
                    @confirm="handleRevokeShareLink(link)"
                  >
                    <t-button
                      theme="danger"
                      variant="text"
                      size="small"
                      :disabled="revokingLinkId === link.id"
                    >
                      撤销
                    </t-button>
                  </t-popconfirm>
                </template>
              </div>
            </div>
          </div>
        </t-loading>
      </section>
    </template>
  </div>
</template>

<style scoped lang="less">
.kb-access {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding-top: 4px;
}

.kb-access-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.kb-access-section--divided {
  padding-top: 16px;
  border-top: 1px solid var(--td-component-stroke);
}

.kb-members-section-title {
  font-size: var(--app-text-sm);
  font-weight: 600;
  color: var(--td-text-color-secondary);
}

.kb-members-readonly {
  margin: 8px 0 0;
  padding: 10px 12px;
  border-radius: 8px;
  background: var(--td-bg-color-secondarycontainer, #f3f3f3);
  color: var(--td-text-color-secondary, #666);
  font-size: 13px;
}

.kb-access-hint {
  margin: 0;
  font-size: var(--app-text-xs);
  color: var(--td-text-color-placeholder);
  line-height: 20px;
}

.kb-access-form {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.kb-access-email {
  flex: 1 1 200px;
  min-width: 0;
}

.kb-access-role {
  width: 108px;
  flex: 0 0 auto;
}

.kb-access-expiry {
  width: 132px;
  flex: 0 0 auto;
}

.kb-access-submit {
  flex: 0 0 auto;
}

.kb-access-link {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px;
  border: 1px solid var(--td-component-stroke);
  border-radius: 8px;
  background: var(--td-bg-color-secondarycontainer);
}

.kb-access-link-input {
  flex: 1;
  min-width: 0;
}

.kb-access-list {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--td-component-stroke);
  border-radius: 8px;
  overflow: hidden;
}

.kb-access-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 12px;
  padding: 10px 12px;
  border-bottom: 1px solid var(--td-component-stroke);

  &:last-child {
    border-bottom: none;
  }
}

.kb-access-row--muted {
  opacity: 0.55;
}

.kb-access-main {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1 1 180px;
}

.kb-access-title {
  font-size: var(--app-text-base);
  font-weight: 500;
  color: var(--td-text-color-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.kb-access-meta {
  font-size: var(--app-text-xs);
  color: var(--td-text-color-placeholder);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.kb-access-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: 0 0 auto;
}

.kb-access-empty {
  padding: 24px 12px;
  border: 1px dashed var(--td-component-stroke);
  border-radius: 8px;
  text-align: center;
  font-size: var(--app-text-base);
  color: var(--td-text-color-placeholder);
}
</style>