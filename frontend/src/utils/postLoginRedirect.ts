/**
 * 登录后回跳：把 `?next=` 规范成站内路径并暂存，登录成功或 OIDC 回调后消费。
 *
 * `next` 可能来自加入页（`/c-knowledge/join/<token>`），带着部署 base；
 * vue-router 的路径本身不含 base，所以跳转前必须剥掉，否则 base 会拼两次。
 */
import { appBasePath } from '@/utils/basePath';

const POST_LOGIN_NEXT_KEY = 'weknora_post_login_next';

/** 规范化站内路径；非法 / 站外 / 登录页自身返回空串。 */
export function normalizePostLoginPath(raw: unknown): string {
  const value = Array.isArray(raw) ? raw[0] : raw;
  if (typeof value !== 'string') return '';
  const trimmed = value.trim();
  if (!trimmed.startsWith('/') || trimmed.startsWith('//')) return '';

  const base = appBasePath();
  let path = trimmed;
  if (base && (path === base || path.startsWith(`${base}/`))) {
    path = path.slice(base.length) || '/';
  }
  if (!path.startsWith('/') || path.startsWith('//')) return '';
  // 登录页自身不参与回跳，避免循环。
  if (path === '/login' || path.startsWith('/login?') || path.startsWith('/login/')) return '';
  return path;
}

/** 记录登录后回跳目标（`?next=` 或 OIDC 前的暂存）。 */
export function rememberPostLoginNext(raw: unknown): string {
  const path = normalizePostLoginPath(raw);
  if (!path) return '';
  try {
    sessionStorage.setItem(POST_LOGIN_NEXT_KEY, path);
  } catch {
    /* 隐私模式不可写时忽略，退化为默认落点 */
  }
  return path;
}

/** 读取但不清除，用于渲染提示等场景。 */
export function peekPostLoginNext(): string {
  try {
    return normalizePostLoginPath(sessionStorage.getItem(POST_LOGIN_NEXT_KEY));
  } catch {
    return '';
  }
}

/** 取出并清除，保证只消费一次。 */
export function consumePostLoginNext(): string {
  const path = peekPostLoginNext();
  try {
    sessionStorage.removeItem(POST_LOGIN_NEXT_KEY);
  } catch {
    /* ignore */
  }
  return path;
}

/** 当前地址（含部署 base）折叠成 `?next=` 可用的站内路径。 */
export function currentLocationAsNext(): string {
  return normalizePostLoginPath(`${window.location.pathname}${window.location.search}`);
}