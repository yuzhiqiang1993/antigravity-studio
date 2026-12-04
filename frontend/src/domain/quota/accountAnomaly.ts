/**
 * Accounts 卡片基础枚举、脱敏模型契约与账号异常分类诊断纯逻辑层
 */
import type { AccountProxyConfig } from '../../types/ipc';
import type { AccountInfo, AccountQuotaSnapshot } from '../../types';
import { isCredentialFailureMessage } from './credentialFailure.ts';

/** 模型可用性状态（1:1 对齐 ModelAvailabilityStatus / ClaudeStatus） */
export type ModelAvailabilityStatus = 'AVAILABLE' | 'RATE_LIMITED' | 'RESTRICTED' | 'UNTESTED';

/** 账号状态 */
export type AccountStatus = 'ACTIVE' | 'STANDBY' | 'EXPIRED' | 'ERROR';

/** 账号等级 */
export type AccountTier = 'FREE' | 'PRO' | 'ULTRA' | 'ENTERPRISE';

/** Pro 渠道层级 */
export type AccountProChannelTier =
  | 'FREE'
  | 'PROMO_EXPIRING'
  | 'PROMO_GEMINI_ONLY'
  | 'COMMERCIAL_PAID';

export interface AccountCardUiModel {
  id: string;
  email: string;
  name: string;
  avatarUrl?: string | null;
  tier: AccountTier;
  claudeStatus: ModelAvailabilityStatus;
  tags: string[];
  lastUpdated: number;
  weight: number;
  customNote?: string | null;
  proxyConfig?: AccountProxyConfig | null;
  geminiStatus: ModelAvailabilityStatus;
  status: AccountStatus;
  has_usable_credential: boolean;
  lastErrorMessage?: string | null;
  proChannelTier: AccountProChannelTier;
  isPinned?: boolean;
}

export { isCredentialFailureMessage };

/** 快照错误消息是否具有明确的 401 凭据失效特征 */
export function isSnapshotCredentialExpired(snapshot?: AccountQuotaSnapshot | null): boolean {
  return isCredentialFailureMessage(snapshot?.errorMessage);
}

/**
 * 判定账号当前是否处于需要重新登录的状态（与后端 quota.AccountNeedsReauth 口径一致）。
 * 供批量刷新跳过卡片转圈态与提示前置判断复用。
 */
export function isAccountNeedsReauth(
  account: Pick<AccountInfo, 'status' | 'last_error_message' | 'last_refreshed_at'>,
  snapshot?: AccountQuotaSnapshot | null,
): boolean {
  if (account.status === 'EXPIRED') return true;
  if (account.status === 'ERROR' && isCredentialFailureMessage(account.last_error_message)) {
    return true;
  }
  if (
    snapshot?.isError &&
    isSnapshotCredentialExpired(snapshot) &&
    (!account.last_refreshed_at || !snapshot.fetchedAt || account.last_refreshed_at <= snapshot.fetchedAt)
  ) {
    return true;
  }
  return false;
}

/** 快照错误消息是否属于网络超时/连接失败 */
export function isSnapshotNetworkError(snapshot?: AccountQuotaSnapshot | null): boolean {
  const msg = snapshot?.errorMessage;
  if (!msg) return false;
  const lower = msg.toLowerCase();
  return (
    lower.includes('timed out') ||
    lower.includes('timeout') ||
    lower.includes('connectexception') ||
    lower.includes('unknownhost') ||
    lower.includes('connection refused')
  );
}

export type AccountAnomalyKind =
  | 'suspended'
  | 'expired'
  | 'verification'
  | 'no_license'
  | 'region'
  | 'error';

export interface AccountAnomaly {
  kind: AccountAnomalyKind;
  badgeLabel: string;
  title: string;
  summary: string;
  rawError: string;
  suggestion: string;
  verificationUrl?: string | null;
}

const TOS_SUSPENSION_RE =
  /tos_violation|terms of service|violation of terms|service has been disabled|project_suspended|consumer_suspended|service_disabled|billing_disabled|account has been suspended|project has been suspended|account_disabled|account_banned/i;
const DEFAULT_APPEAL_URL = 'https://forms.gle/hGzM9MEUv2azZsrb9';
const DEFAULT_COUNTRY_ASSOCIATION_URL = 'https://policies.google.com/country-association-form';
const UNSUPPORTED_LOCATION_RE =
  /UNSUPPORTED_LOCATION|USER_LOCATION_NOT_SUPPORTED|LOCATION_NOT_SUPPORTED|user location is not supported|location is not supported|not (?:currently )?available in your location/i;

const VALIDATION_FIELD_RE = /"?(?:validation_?url|verify_?url|verification_?url|appeal_?url)"?\s*:\s*"(https?:\/\/[^"]+)"/i;
const ACCOUNTS_URL_RE = /https?:\/\/accounts\.google\.com\/[^\s"'<>]+/i;

function normalizeVerificationUrl(raw?: string | null): string | null {
  if (typeof raw !== 'string') return null;
  const cleaned = raw
    .trim()
    .replace(/\\u0026/g, '&')
    .replace(/\\\//g, '/');
  if (!/^https?:\/\/\S+$/i.test(cleaned)) {
    return null;
  }
  return cleaned;
}

function tryParseJsonObject(raw: string): unknown {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  try {
    return JSON.parse(trimmed);
  } catch {
    const firstBrace = trimmed.indexOf('{');
    const lastBrace = trimmed.lastIndexOf('}');
    if (firstBrace >= 0 && lastBrace > firstBrace) {
      try {
        return JSON.parse(trimmed.slice(firstBrace, lastBrace + 1));
      } catch {
        return null;
      }
    }
    return null;
  }
}

function findValidationUrlInJson(node: unknown): string | null {
  if (node == null) return null;
  if (Array.isArray(node)) {
    for (const child of node) {
      const found = findValidationUrlInJson(child);
      if (found) return found;
    }
    return null;
  }
  if (typeof node === 'object') {
    const obj = node as Record<string, unknown>;
    for (const [key, value] of Object.entries(obj)) {
      const lower = key.toLowerCase();
      if (
        lower === 'validation_url' ||
        lower === 'validationurl' ||
        lower === 'verify_url' ||
        lower === 'verifyurl' ||
        lower === 'verification_url' ||
        lower === 'verificationurl' ||
        lower === 'appeal_url' ||
        lower === 'appealurl'
      ) {
        const url = normalizeVerificationUrl(typeof value === 'string' ? value : null);
        if (url) return url;
      }
    }
    for (const child of Object.values(obj)) {
      const found = findValidationUrlInJson(child);
      if (found) return found;
    }
  }
  return null;
}

/**
 * 从原始报错报文中智能提取安全验证挑战 URL：
 * 1. JSON AST 递归搜索 validation_url / validationUrl / verify_url / verificationUrl；
 * 2. 遍历 details[].links 提取非帮助文档外链；
 * 3. 正则提取 validation_url 键值；
 * 4. 兜底提取 accounts.google.com 挑战链接并清洗尾部符号。
 */
export function extractVerificationUrl(rawError: string): string | null {
  if (!rawError || rawError.trim() === '') return null;
  const root = tryParseJsonObject(rawError);
  if (root && typeof root === 'object') {
    const fromJson = findValidationUrlInJson(root);
    if (fromJson) return fromJson;

    const rootObj = root as Record<string, unknown>;
    const errorObj = rootObj.error && typeof rootObj.error === 'object'
      ? (rootObj.error as Record<string, unknown>)
      : rootObj;
    const details = errorObj?.details;
    if (Array.isArray(details)) {
      for (const detail of details) {
        const links = (detail as Record<string, unknown>)?.links;
        if (!Array.isArray(links)) continue;
        for (const link of links) {
          const linkObj = link as Record<string, unknown>;
          const url = normalizeVerificationUrl(typeof linkObj?.url === 'string' ? linkObj.url : null);
          const desc = typeof linkObj?.description === 'string' ? linkObj.description : '';
          if (
            url &&
            !url.toLowerCase().includes('support.google.com') &&
            desc.toLowerCase() !== 'learn more'
          ) {
            return url;
          }
        }
      }
    }
  }

  const fieldMatch = rawError.match(VALIDATION_FIELD_RE);
  if (fieldMatch && fieldMatch[1]) {
    const url = normalizeVerificationUrl(fieldMatch[1]);
    if (url) return url;
  }

  const accountsMatch = rawError.match(ACCOUNTS_URL_RE);
  if (accountsMatch) {
    const url = normalizeVerificationUrl(accountsMatch[0].replace(/[,}\]".);>]+$/, ''));
    if (url) return url;
  }

  return null;
}

function resolveForbiddenAnomaly(
  snapshot: AccountQuotaSnapshot,
  s: Record<string, string>,
  fallbackError?: string,
): AccountAnomaly {
  const specificError =
    snapshot.errorMessage && snapshot.errorMessage.trim() !== ''
      ? snapshot.errorMessage
      : 'HTTP 403 Forbidden';

  const ineligibleReason = String(snapshot.ineligibleReason || '').toUpperCase();
  if (
    ineligibleReason === 'UNSUPPORTED_LOCATION' ||
    ineligibleReason === 'USER_LOCATION_NOT_SUPPORTED' ||
    ineligibleReason === 'LOCATION_NOT_SUPPORTED' ||
    UNSUPPORTED_LOCATION_RE.test(specificError)
  ) {
    return {
      kind: 'region',
      badgeLabel: s.accountsBadgeRegionUnsupported,
      title: s.accountsAnomalyRegionTitle,
      summary: s.accountsAnomalyRegionSummary,
      rawError: specificError,
      suggestion: s.accountsAnomalyRegionSuggestion,
      verificationUrl: DEFAULT_COUNTRY_ASSOCIATION_URL,
    };
  }

  if (
    ineligibleReason === 'SUBSCRIPTION_REQUIRED' ||
    /SUBSCRIPTION_REQUIRED|does not have a valid license/i.test(specificError)
  ) {
    return {
      kind: 'no_license',
      badgeLabel: s.accountsBadgeNoLicense,
      title: s.accountsAnomalyNoLicenseTitle,
      summary: s.accountsAnomalyNoLicenseSummary,
      rawError: specificError,
      suggestion: s.accountsAnomalyNoLicenseSuggestion,
    };
  }

  if (isSnapshotNetworkError(snapshot)) {
    return {
      kind: 'error',
      badgeLabel: s.accountsBadgeError,
      title: s.accountsAnomalyErrorTitle,
      summary: s.accountsAnomalyErrorSummary,
      rawError: specificError,
      suggestion: s.accountsAnomalyErrorSuggestion,
    };
  }

  const verificationUrl =
    normalizeVerificationUrl(snapshot.validationUrl) ||
    extractVerificationUrl(specificError) ||
    extractVerificationUrl(fallbackError || '');
  const suggestion = verificationUrl
    ? s.accountsAnomalyRestrictedSuggestion
    : s.accountsAnomalyRestrictedNoUrlSuggestion || s.accountsAnomalyRestrictedSuggestion;

  return {
    kind: 'verification',
    badgeLabel: s.accountsBadgeRestricted,
    title: s.accountsAnomalyRestrictedTitle,
    summary: s.accountsAnomalyRestrictedSummary,
    rawError: specificError,
    suggestion,
    verificationUrl,
  };
}

/**
 * 综合诊断账号异常分类
 *
 * 优先级：需重新登录 (401/EXPIRED) > 已封禁 (ToS/服务停用) > 403 地区/无许可/安全验证 > 同步失败
 */
export function resolveAccountAnomaly(
  account: AccountCardUiModel,
  snapshot: AccountQuotaSnapshot | null | undefined,
  s: Record<string, string>,
): AccountAnomaly | null {
  const combinedError = [account.lastErrorMessage, snapshot?.errorMessage]
    .filter((msg): msg is string => typeof msg === 'string' && msg.trim() !== '')
    .join('\n');

  // 1. 登录失效（401 / EXPIRED / ERROR 携带凭据失效原因）
  const expiredErrorStatus =
    account.status === 'ERROR' && isCredentialFailureMessage(combinedError);
  if (account.status === 'EXPIRED' || expiredErrorStatus || isSnapshotCredentialExpired(snapshot)) {
    const errorMsg = snapshot?.errorMessage || account.lastErrorMessage || 'HTTP 401 Unauthorized';
    return {
      kind: 'expired',
      badgeLabel: s.accountsBadgeExpired,
      title: s.accountsAnomalyExpiredTitle,
      summary: s.accountsAnomalyExpiredSummary,
      rawError: errorMsg,
      suggestion: s.accountsAnomalyExpiredSuggestion,
    };
  }

  // 2. 违反服务条款 / 服务已被 Google 停用（无论来自 ERROR 状态还是 403 快照）
  const isSuspended =
    (account.status === 'ERROR' || snapshot?.isForbidden === true || snapshot?.isError === true) &&
    TOS_SUSPENSION_RE.test(combinedError);
  if (isSuspended) {
    const rawError = snapshot?.errorMessage || account.lastErrorMessage || combinedError;
    return {
      kind: 'suspended',
      badgeLabel: s.accountsBadgeSuspendedAccount,
      title: s.accountsAnomalySuspendedTitle,
      summary: s.accountsAnomalySuspendedSummary,
      rawError,
      suggestion: s.accountsAnomalySuspendedSuggestion,
      verificationUrl: extractVerificationUrl(rawError) || DEFAULT_APPEAL_URL,
    };
  }

  // 3. Google 403：区分地区不支持、无可用许可、网络误报与安全验证
  if (snapshot?.isForbidden) {
    return resolveForbiddenAnomaly(snapshot, s, account.lastErrorMessage || '');
  }

  // 4. 通用同步失败 / 网络异常
  if (snapshot?.isError || account.status === 'ERROR') {
    const errorMsg = snapshot?.errorMessage || account.lastErrorMessage || s.commonFetchFailed;
    return {
      kind: 'error',
      badgeLabel: s.accountsBadgeError,
      title: s.accountsAnomalyErrorTitle,
      summary: s.accountsAnomalyErrorSummary,
      rawError: errorMsg,
      suggestion: s.accountsAnomalyErrorSuggestion,
    };
  }

  return null;
}
