<script setup lang="ts">
/**
 * 「活动」标签页：知识库邀请 / 分享链接的审计流水。
 *
 * 后端放宽为库管理员可读；普通成员会拿到 403，这里只展示提示，不弹错误。
 */
import { ref, watch } from 'vue';
import { listKbActivity } from '@/api/kb-access';
import type { AuditLog } from '@/api/tenant/audit-log';
import { formatLocalDateTime } from '@/utils/datetime';

const props = defineProps<{
  kbId: string;
  active: boolean;
}>();

const PAGE_SIZE = 20;

const ACTION_LABELS: Record<string, string> = {
  'kb.invitation_sent': '发出邀请',
  'kb.invitation_accepted': '接受邀请',
  'kb.invitation_revoked': '撤销邀请',
  'kb.share_link_created': '创建分享链接',
  'kb.share_link_revoked': '撤销分享链接',
  'kb.share_link_used': '通过链接加入',
};

const ROLE_LABELS: Record<string, string> = {
  viewer: '只读',
  contributor: '可编辑',
  admin: '管理员',
};

const entries = ref<AuditLog[]>([]);
const nextCursor = ref<number | undefined>(undefined);
const hasMore = ref(false);
const loading = ref(false);
const forbidden = ref(false);
const loadError = ref('');
let loadedOnce = false;

const actionLabel = (action: string) => ACTION_LABELS[action] || action;

const actionTheme = (action: string) => {
  if (action.endsWith('_accepted') || action.endsWith('_used')) return 'success';
  if (action.endsWith('_revoked')) return 'warning';
  if (action.endsWith('_sent') || action.endsWith('_created')) return 'primary';
  return 'default';
};

const roleLabel = (role: unknown) =>
  typeof role === 'string' ? ROLE_LABELS[role] || role : '';

const detailsRecord = (details: AuditLog['details']): Record<string, unknown> => {
  if (!details) return {};
  if (typeof details === 'string') {
    try {
      const parsed = JSON.parse(details);
      return parsed && typeof parsed === 'object' ? (parsed as Record<string, unknown>) : {};
    } catch {
      return {};
    }
  }
  return details as Record<string, unknown>;
};

const detailSummary = (entry: AuditLog) => {
  const details = detailsRecord(entry.details);
  const email = typeof details.email === 'string' ? details.email : '';
  const role = roleLabel(details.role);
  const linkId =
    typeof details.link_id === 'string'
      ? details.link_id
      : typeof details.link_id === 'number'
        ? String(details.link_id)
        : '';

  switch (entry.action) {
    case 'kb.invitation_sent':
    case 'kb.invitation_accepted':
    case 'kb.invitation_revoked':
      return [email, role].filter(Boolean).join(' · ');
    case 'kb.share_link_created':
    case 'kb.share_link_revoked':
    case 'kb.share_link_used':
      return linkId ? `链接 ${linkId}` : '';
    default:
      return [email, linkId].filter(Boolean).join(' · ');
  }
};

const actorLabel = (entry: AuditLog) => entry.actor_name || entry.actor_user_id || '系统';

const loadPage = async (reset = false) => {
  if (loading.value || !props.kbId) return;
  loading.value = true;
  loadError.value = '';
  if (reset) forbidden.value = false;
  try {
    const resp = await listKbActivity(props.kbId, {
      limit: PAGE_SIZE,
      ...(reset || !nextCursor.value ? {} : { after_id: nextCursor.value }),
    });
    const rows = resp?.data || [];
    entries.value = reset ? rows : [...entries.value, ...rows];
    const cursor = Number(resp?.next_cursor || 0);
    nextCursor.value = cursor > 0 ? cursor : undefined;
    hasMore.value = cursor > 0;
  } catch (error: any) {
    const status = error?.status ?? error?.$httpStatus ?? error?.response?.status;
    if (status === 403) {
      forbidden.value = true;
      entries.value = [];
      hasMore.value = false;
    } else {
      loadError.value = error?.message || '加载活动记录失败';
    }
  } finally {
    loading.value = false;
  }
};

const refresh = () => {
  nextCursor.value = undefined;
  loadedOnce = true;
  void loadPage(true);
};

const loadMore = () => {
  void loadPage(false);
};

watch(
  () => props.active,
  (active) => {
    if (active && !loadedOnce) {
      loadedOnce = true;
      void loadPage(true);
    }
  },
  { immediate: true },
);
</script>

<template>
  <div class="kb-activity">
    <div v-if="forbidden" class="kb-members-readonly">
      仅知识库管理员可以查看活动记录。
    </div>

    <template v-else>
      <div class="kb-activity-toolbar">
        <span class="kb-activity-hint">按时间倒序展示邀请与分享链接的操作记录。</span>
        <t-button
          variant="text"
          size="small"
          :loading="loading && entries.length > 0"
          @click="refresh"
        >
          刷新
        </t-button>
      </div>

      <t-loading :loading="loading && entries.length === 0" size="small">
        <div v-if="loadError" class="kb-activity-error">
          <span>{{ loadError }}</span>
          <t-button variant="text" size="small" @click="refresh">重试</t-button>
        </div>

        <div v-else-if="!loading && entries.length === 0" class="kb-access-empty">
          暂无活动记录
        </div>

        <div v-else class="kb-activity-list">
          <div v-for="entry in entries" :key="entry.id" class="kb-activity-row">
            <div class="kb-activity-head">
              <t-tag :theme="actionTheme(entry.action)" variant="light" size="small">
                {{ actionLabel(entry.action) }}
              </t-tag>
              <span class="kb-activity-time">{{ formatLocalDateTime(entry.created_at) }}</span>
            </div>
            <div class="kb-activity-meta">
              操作者：{{ actorLabel(entry) }}
              <template v-if="detailSummary(entry)"> · {{ detailSummary(entry) }}</template>
            </div>
          </div>
        </div>
      </t-loading>

      <div v-if="entries.length > 0" class="kb-activity-footer">
        <t-button
          v-if="hasMore"
          variant="outline"
          size="small"
          :loading="loading"
          data-guide="kb-activity-more"
          @click="loadMore"
        >
          加载更多
        </t-button>
        <span v-else class="kb-activity-end">没有更多了</span>
      </div>
    </template>
  </div>
</template>

<style scoped lang="less">
.kb-activity {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding-top: 4px;
}

.kb-members-readonly {
  margin: 8px 0 0;
  padding: 10px 12px;
  border-radius: 8px;
  background: var(--td-bg-color-secondarycontainer, #f3f3f3);
  color: var(--td-text-color-secondary, #666);
  font-size: 13px;
}

.kb-activity-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.kb-activity-hint {
  font-size: var(--app-text-xs);
  color: var(--td-text-color-placeholder);
  line-height: 20px;
}

.kb-activity-list {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--td-component-stroke);
  border-radius: 8px;
  overflow: hidden;
}

.kb-activity-row {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px;
  border-bottom: 1px solid var(--td-component-stroke);

  &:last-child {
    border-bottom: none;
  }
}

.kb-activity-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.kb-activity-time {
  flex: 0 0 auto;
  font-size: var(--app-text-xs);
  color: var(--td-text-color-placeholder);
}

.kb-activity-meta {
  font-size: var(--app-text-xs);
  color: var(--td-text-color-secondary);
  line-height: 18px;
  word-break: break-all;
}

.kb-activity-error {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px;
  border: 1px solid var(--td-error-color-3, #ffd6d6);
  border-radius: 8px;
  background: var(--td-error-color-1, #fff0f0);
  color: var(--td-error-color, #d54941);
  font-size: var(--app-text-base);
}

.kb-activity-footer {
  display: flex;
  justify-content: center;
  padding: 4px 0 8px;
}

.kb-activity-end {
  font-size: var(--app-text-xs);
  color: var(--td-text-color-placeholder);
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