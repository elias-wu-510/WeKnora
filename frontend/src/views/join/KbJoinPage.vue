<script setup lang="ts">
/**
 * 知识库加入落地页（公开路由 `/join/:token`）。
 *
 * 打开即匿名预览；已登录则自动接受邀请并进入知识库，未登录引导去登录，
 * 登录后通过 `?next=` 回到本页继续接受。
 */
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { MessagePlugin } from 'tdesign-vue-next';
import { acceptKbJoin, previewKbJoin, type KbJoinPreview } from '@/api/kb-access';
import { useAuthStore } from '@/stores/auth';
import { withAppBase } from '@/utils/basePath';
import { currentLocationAsNext } from '@/utils/postLoginRedirect';
import { formatLocalDateTime } from '@/utils/datetime';
import { CK_HOME_PATH } from '@/utils/ckConsole';

type JoinPhase = 'loading' | 'ready' | 'accepting' | 'accepted' | 'invalid' | 'error';

const ROUTE_KB_LIST = '/platform/knowledge-bases';
const ROLE_LABELS: Record<string, string> = {
  viewer: '只读成员',
  contributor: '可编辑成员',
  admin: '管理员',
};

const route = useRoute();
const router = useRouter();
const authStore = useAuthStore();

const phase = ref<JoinPhase>('loading');
const preview = ref<KbJoinPreview | null>(null);
const errorTitle = ref('链接不可用');
const errorMessage = ref('');
const errorStatus = ref(0);
let redirectTimer: ReturnType<typeof setTimeout> | null = null;
let acceptedKbId = '';

const token = computed(() => String(route.params.token || '').trim());
const isLoggedIn = computed(() => authStore.isLoggedIn);
const roleLabel = computed(() => {
  const role = preview.value?.role;
  return role ? ROLE_LABELS[role] || role : '成员';
});

const goLogin = () => {
  const next = currentLocationAsNext() || route.fullPath;
  window.location.href = `${withAppBase('/login')}?next=${encodeURIComponent(next)}`;
};

const goHome = () => {
  router.replace(CK_HOME_PATH);
};

const goKb = (kbId: string) => {
  const id = kbId || preview.value?.kb_id || '';
  if (!id) {
    router.replace(ROUTE_KB_LIST);
    return;
  }
  router.replace(`${ROUTE_KB_LIST}/${encodeURIComponent(id)}`);
};

const markInvalid = (message: string) => {
  phase.value = 'invalid';
  errorTitle.value = '链接已失效或被撤销';
  errorMessage.value = message || '该邀请链接已失效，请联系知识库管理员重新发送。';
};

const accept = async () => {
  if (!token.value) {
    markInvalid('缺少邀请凭证，请确认链接是否完整。');
    return;
  }
  phase.value = 'accepting';
  errorMessage.value = '';
  try {
    const resp = await acceptKbJoin(token.value);
    acceptedKbId = resp?.data?.kb_id || preview.value?.kb_id || '';
    phase.value = 'accepted';
    MessagePlugin.success('已加入知识库');
    redirectTimer = setTimeout(() => goKb(acceptedKbId), 1500);
  } catch (error: any) {
    const status = error?.status ?? error?.$httpStatus ?? error?.response?.status ?? 0;
    const rawMessage = String(error?.message || '');
    if (status === 404 || status === 410) {
      markInvalid('请联系知识库管理员重新发送邀请，或生成新的分享链接。');
      return;
    }
    errorStatus.value = status;
    phase.value = 'error';
    if (status === 403 && /email/i.test(rawMessage)) {
      errorTitle.value = '账号不匹配';
      errorMessage.value = '当前登录账号与邀请邮箱不一致，请使用被邀请的邮箱登录后重试。';
    } else if (status === 403) {
      errorTitle.value = '无法加入';
      errorMessage.value = '你没有加入该知识库的权限，请联系知识库管理员。';
    } else {
      errorTitle.value = '加入失败';
      errorMessage.value = rawMessage || '网络异常，请稍后重试。';
    }
  }
};

const load = async () => {
  if (!token.value) {
    markInvalid('缺少邀请凭证，请确认链接是否完整。');
    return;
  }
  phase.value = 'loading';
  try {
    preview.value = await previewKbJoin(token.value);
    if (isLoggedIn.value) {
      await accept();
    } else {
      phase.value = 'ready';
    }
  } catch (error: any) {
    const status = error?.status ?? 0;
    if (status === 404 || status === 410) {
      markInvalid(status === 410 ? '请联系知识库管理员重新发送邀请，或生成新的分享链接。' : '请确认链接是否完整，或联系知识库管理员。');
      return;
    }
    errorStatus.value = status;
    phase.value = 'error';
    errorTitle.value = '加载失败';
    errorMessage.value = error?.message || '网络异常，请稍后重试。';
  }
};

onMounted(load);

onBeforeUnmount(() => {
  if (redirectTimer) {
    clearTimeout(redirectTimer);
    redirectTimer = null;
  }
});
</script>

<template>
  <main class="kb-join">
    <section class="kb-join-card">
      <div class="kb-join-mark" aria-hidden="true">
        <t-icon name="link" size="26px" />
      </div>

      <template v-if="phase === 'loading' || phase === 'accepting'">
        <h1>正在打开知识库邀请</h1>
        <p class="kb-join-desc">
          {{ phase === 'accepting' ? '正在为你加入知识库…' : '正在校验链接，请稍候…' }}
        </p>
        <div class="kb-join-loading" aria-live="polite">
          <t-loading size="small" />
        </div>
      </template>

      <template v-else-if="phase === 'accepted'">
        <h1>已加入「{{ preview?.kb_name || '知识库' }}」</h1>
        <p class="kb-join-desc">正在进入知识库，请稍候…</p>
        <div class="kb-join-loading" aria-live="polite">
          <t-loading size="small" />
        </div>
      </template>

      <template v-else-if="phase === 'ready' && preview">
        <p v-if="preview.tenant_name" class="kb-join-tenant">{{ preview.tenant_name }}</p>
        <h1>{{ preview.kb_name }}</h1>
        <p v-if="preview.kb_description" class="kb-join-desc">{{ preview.kb_description }}</p>

        <div class="kb-join-meta">
          <span class="kb-join-role">将以「{{ roleLabel }}」身份加入</span>
          <span v-if="preview.expires_at" class="kb-join-expiry">
            链接有效期至 {{ formatLocalDateTime(preview.expires_at) }}
          </span>
        </div>

        <t-button theme="primary" size="large" block class="kb-join-action" @click="goLogin">
          使用 SAI 登录
        </t-button>
        <p class="kb-join-hint">登录后将自动加入该知识库。</p>
      </template>

      <template v-else-if="phase === 'error' && preview">
        <h1>{{ errorTitle === '加载失败' ? '暂时无法加入' : errorTitle }}</h1>
        <p class="kb-join-tenant">{{ preview.kb_name }}</p>
        <p class="kb-join-desc kb-join-desc--error">{{ errorMessage }}</p>
        <div class="kb-join-actions">
          <t-button
            v-if="isLoggedIn && errorStatus !== 403"
            theme="primary"
            size="large"
            @click="accept"
          >
            重试
          </t-button>
          <t-button v-else-if="!isLoggedIn" theme="primary" size="large" @click="goLogin">
            使用 SAI 登录
          </t-button>
          <t-button theme="default" variant="outline" size="large" @click="goHome">
            返回首页
          </t-button>
        </div>
      </template>

      <template v-else>
        <h1>{{ errorTitle }}</h1>
        <p class="kb-join-desc kb-join-desc--error">{{ errorMessage }}</p>
        <div class="kb-join-actions">
          <t-button v-if="phase === 'error'" theme="primary" size="large" @click="load">
            重试
          </t-button>
          <t-button theme="default" variant="outline" size="large" @click="goHome">
            返回首页
          </t-button>
        </div>
      </template>
    </section>
    <p class="kb-join-brand">SAI · C-Knowledge</p>
  </main>
</template>

<style scoped lang="less">
.kb-join {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 18px;
  padding: 36px 20px;
  background:
    radial-gradient(
      circle at 20% 8%,
      color-mix(in srgb, var(--td-brand-color) 12%, transparent),
      transparent 40%
    ),
    var(--td-bg-color-page);
  box-sizing: border-box;
}

.kb-join-card {
  width: min(560px, 100%);
  padding: 40px;
  border: 1px solid var(--td-component-stroke);
  border-radius: 20px;
  background: var(--td-bg-color-container);
  box-shadow: var(--td-shadow-2);
  text-align: center;
  box-sizing: border-box;
}

.kb-join-mark {
  width: 60px;
  height: 60px;
  margin: 0 auto 20px;
  display: grid;
  place-items: center;
  border-radius: 18px;
  color: var(--td-brand-color);
  background: var(--td-brand-color-light);
}

h1 {
  margin: 0;
  color: var(--td-text-color-primary);
  font-size: 24px;
  line-height: 1.35;
  word-break: break-word;
}

.kb-join-tenant {
  margin: 0 0 8px;
  font-size: var(--app-text-sm);
  color: var(--td-text-color-placeholder);
  word-break: break-all;
}

.kb-join-desc {
  margin: 12px 0 0;
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-base);
  line-height: 1.7;
  white-space: pre-wrap;
  word-break: break-word;
}

.kb-join-desc--error {
  color: var(--td-error-color, #d54941);
}

.kb-join-meta {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  margin: 20px 0 24px;
}

.kb-join-role {
  display: inline-flex;
  align-items: center;
  padding: 4px 12px;
  border-radius: 999px;
  background: var(--td-brand-color-light);
  color: var(--td-brand-color);
  font-size: var(--app-text-sm);
  font-weight: 500;
}

.kb-join-expiry {
  font-size: var(--app-text-xs);
  color: var(--td-text-color-placeholder);
}

.kb-join-action {
  margin-top: 4px;
}

.kb-join-hint {
  margin: 12px 0 0;
  font-size: var(--app-text-xs);
  color: var(--td-text-color-placeholder);
}

.kb-join-loading {
  display: flex;
  justify-content: center;
  margin-top: 24px;
}

.kb-join-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 10px;
  margin-top: 24px;
}

.kb-join-brand {
  margin: 0;
  font-size: var(--app-text-xs);
  color: var(--td-text-color-placeholder);
}

@media (max-width: 480px) {
  .kb-join {
    padding: 24px 14px;
  }

  .kb-join-card {
    padding: 28px 20px;
    border-radius: 16px;
  }

  h1 {
    font-size: 20px;
  }
}
</style>