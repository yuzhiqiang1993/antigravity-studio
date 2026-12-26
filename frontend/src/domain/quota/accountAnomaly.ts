/**
 * Accounts 卡片基础枚举、脱敏模型契约与账号异常分类诊断纯逻辑层
 */
import type { AccountProxyConfig } from '../../types/ipc';
import type { AccountInfo, AccountQuotaSnapshot, QuotaGroup } from '../../types';
import { isCredentialFailureMessage } from './credentialFailure.ts';
import type { ResolvedTier, UltraTier } from './tierResolver.ts';

/** 模型可用性状态（1:1 对齐 ModelAvailabilityStatus / ClaudeStatus） */
export type ModelAvailabilityStatus = 'AVAILABLE' | 'RATE_LIMITED' | 'RESTRICTED' | 'UNTESTED';

/** 账号状态 */
export type AccountStatus = 'ACTIVE' | 'STANDBY' | 'EXPIRED' | 'ERROR';

/** 账号等级 */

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
  tier: ResolvedTier;
  ultraTier?: UltraTier | null;
  claudeStatus: ModelAvailabilityStatus;
  tags: string[];
  lastUpdated: number;
  weight: number;
  customNote?: string | null;
  proxyConfig?: AccountProxyConfig | null;
  geminiStatus: ModelAvailabilityStatus;
  status: AccountStatus;
  has_usable_credential: boolean;
  needsAICodeReauth?: boolean;
  lastErrorMessage?: string | null;
  proChannelTier: AccountProChannelTier;
  isPinned?: boolean;
}

export { isCredentialFailureMessage };

/** 快照错误消息是否具有明确的 401 凭据失效特征 */
export function isSnapshotCredentialExpired(snapshot?: AccountQuotaSnapshot | null): boolean {
  return !isSnapshotSuspended(snapshot) && isCredentialFailureMessage(snapshot?.errorMessage);
}

/** 展示与选模按当前快照标识过期，刷新准入另行核对凭据的更新时间。 */
export function hasExpiredCredential(status: string, snapshot?: AccountQuotaSnapshot | null): boolean {
  return status === 'EXPIRED' || isSnapshotCredentialExpired(snapshot);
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
  if (account.status === 'ERROR' && !isSuspensionMessage(account.last_error_message) && isCredentialFailureMessage(account.last_error_message)) {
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

export function accountAnomalyTone(kind?: AccountAnomalyKind): 'error' | 'warning' {
  return kind === 'suspended' || kind === 'no_license' || kind === 'region' ? 'error' : 'warning';
}

export interface AccountAnomalyLink {
  label: string;
  url: string;
}

export interface AccountAnomaly {
  kind: AccountAnomalyKind;
  badgeLabel: string;
  title: string;
  summary: string;
  rawError: string;
  suggestion: string;
  reasonCode?: string | null;
  verificationUrl?: string | null;
  directVerifyUrl?: string | null;
  checkLinks?: readonly AccountAnomalyLink[];
}

export function deriveCardAnomalyState(
  account: AccountCardUiModel,
  snapshot: AccountQuotaSnapshot | null | undefined,
  anomaly: AccountAnomaly | null,
  groups: QuotaGroup[],
) {
  const kind = anomaly?.kind;
  const anomalyTone = accountAnomalyTone(kind);
  return {
    isAuthFailed: kind === 'expired' || hasExpiredCredential(account.status, snapshot),
    isRestricted: snapshot?.isForbidden === true,
    isSuspended: kind === 'suspended',
    isAnomaly: anomaly != null,
    anomalyTone,
    showAnomalyPanel: anomaly != null && (kind === 'expired' || anomalyTone === 'error' || groups.length === 0),
  };
}

const TOS_SUSPENSION_RE =
  /tos_violation|terms of service|violation of terms|service has been disabled|project_suspended|consumer_suspended|service_disabled|billing_disabled|account has been suspended|project has been suspended|account_disabled|account_banned/i;
const DEFAULT_APPEAL_URL = 'https://forms.gle/hGzM9MEUv2azZsrb9';
export const DEFAULT_COUNTRY_ASSOCIATION_URL = 'https://policies.google.com/country-association-form';
export const DEFAULT_COUNTRY_TERMS_URL = 'https://policies.google.com/terms';
export const DEFAULT_PAYMENT_PROFILE_URL = 'https://payments.google.com/gp/w/home/settings';
export const DEFAULT_AGE_VERIFICATION_URL = 'https://myaccount.google.com/age-verification';
const UNSUPPORTED_LOCATION_RE =
  /UNSUPPORTED_LOCATION|USER_LOCATION_NOT_SUPPORTED|LOCATION_NOT_SUPPORTED|user location is not supported|location is not supported|not (?:currently )?available in your location/i;
const NO_LICENSE_REASON_CODES: ReadonlySet<string> = new Set([
  'SUBSCRIPTION_REQUIRED', 'AGE_VERIFICATION_REQUIRED', 'UNDER_AGE',
  'WORKSPACE_ADMIN_DISABLED', 'ENTERPRISE_NOT_SUPPORTED',
  'INELIGIBLE_ACCOUNT', 'ACCOUNT_NOT_ELIGIBLE', 'CONSUMER_TERMS_NOT_ACCEPTED',
]);
const AGE_VERIFICATION_RE = /AGE_VERIFICATION_REQUIRED|UNDER_AGE|age verification/i;
const REASON_CODE_RE = /^[A-Z0-9_]{3,64}$/;
const VALIDATION_FIELD_RE = /"?(?:validation_?url|verify_?url|verification_?url)"?\s*:\s*"(https?:\/\/[^"]+)"/i;
const APPEAL_FIELD_RE = /"?appeal_?url"?\s*:\s*"(https?:\/\/[^"]+)"/i;
const VALIDATION_URL_KEYS: ReadonlySet<string> = new Set([
  'validation_url', 'validationurl', 'verify_url', 'verifyurl', 'verification_url', 'verificationurl',
]);
const APPEAL_URL_KEYS: ReadonlySet<string> = new Set(['appeal_url', 'appealurl']);
const ACCOUNTS_URL_RE = /https?:\/\/(?:accounts\.google\.com|g\.co\/verify)\/[^\s"'<>]+/i;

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

function findUrlInJson(node: unknown, keys: ReadonlySet<string>): string | null {
  if (node == null) return null;
  if (Array.isArray(node)) {
    for (const child of node) {
      const found = findUrlInJson(child, keys);
      if (found) return found;
    }
    return null;
  }
  if (typeof node === 'object') {
    const obj = node as Record<string, unknown>;
    for (const [key, value] of Object.entries(obj)) {
      if (keys.has(key.toLowerCase())) {
        const url = normalizeVerificationUrl(typeof value === 'string' ? value : null);
        if (url) return url;
      }
    }
    for (const child of Object.values(obj)) {
      const found = findUrlInJson(child, keys);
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
    const fromJson = findUrlInJson(root, VALIDATION_URL_KEYS);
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

/** 从封禁报错报文中提取官方申诉 URL（仅匹配 appeal_url / appealUrl）。 */
export function extractAppealUrl(rawError: string): string | null {
  if (!rawError || rawError.trim() === '') return null;
  const root = tryParseJsonObject(rawError);
  if (root && typeof root === 'object') {
    const fromJson = findUrlInJson(root, APPEAL_URL_KEYS);
    if (fromJson) return fromJson;
  }

  const fieldMatch = rawError.match(APPEAL_FIELD_RE);
  if (fieldMatch && fieldMatch[1]) {
    const url = normalizeVerificationUrl(fieldMatch[1]);
    if (url) return url;
  }

  return null;
}

function extractAnomalyReasonCode(
  snapshot: AccountQuotaSnapshot | null | undefined,
  rawError: string,
): string | null {
  const fromSnap = String(snapshot?.ineligibleReason || '').trim().toUpperCase();
  if (REASON_CODE_RE.test(fromSnap)) return fromSnap;
  const root = tryParseJsonObject(rawError);
  if (root && typeof root === 'object') {
    const rootObj = root as Record<string, unknown>;
    const errObj = rootObj.error && typeof rootObj.error === 'object'
      ? (rootObj.error as Record<string, unknown>)
      : rootObj;
    const details = errObj.details;
    if (Array.isArray(details)) {
      for (const item of details) {
        const reason = typeof (item as Record<string, unknown>)?.reason === 'string'
          ? String((item as Record<string, unknown>).reason).trim().toUpperCase()
          : '';
        if (REASON_CODE_RE.test(reason)) return reason;
      }
    }
  }
  return null;
}

function resolveForbiddenAnomaly(
  snapshot: AccountQuotaSnapshot,
  s: Record<string, string>,
): AccountAnomaly {
  const specificError =
    snapshot.errorMessage && snapshot.errorMessage.trim() !== ''
      ? snapshot.errorMessage
      : 'HTTP 403 Forbidden';
  const reasonCode = extractAnomalyReasonCode(snapshot, specificError);
  const ineligibleReason = reasonCode || String(snapshot.ineligibleReason || '').toUpperCase();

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
      reasonCode: reasonCode || 'UNSUPPORTED_LOCATION',
      verificationUrl: DEFAULT_COUNTRY_ASSOCIATION_URL,
      checkLinks: [
        { label: s.accountsAnomalyCheckTermsRegion, url: DEFAULT_COUNTRY_TERMS_URL },
        { label: s.accountsAnomalyCheckPaymentRegion, url: DEFAULT_PAYMENT_PROFILE_URL },
      ],
    };
  }

  if (
    NO_LICENSE_REASON_CODES.has(ineligibleReason) ||
    /SUBSCRIPTION_REQUIRED|does not have a valid license|AGE_VERIFICATION_REQUIRED|WORKSPACE_ADMIN_DISABLED|ENTERPRISE_NOT_SUPPORTED/i.test(specificError)
  ) {
    const needsAgeCheck = AGE_VERIFICATION_RE.test(ineligibleReason) || AGE_VERIFICATION_RE.test(specificError);
    return {
      kind: 'no_license',
      badgeLabel: s.accountsBadgeNoLicense,
      title: s.accountsAnomalyNoLicenseTitle,
      summary: s.accountsAnomalyNoLicenseSummary,
      rawError: specificError,
      suggestion: s.accountsAnomalyNoLicenseSuggestion,
      reasonCode,
      checkLinks: needsAgeCheck
        ? [{ label: s.accountsAnomalyAgeVerifyAction, url: DEFAULT_AGE_VERIFICATION_URL }]
        : undefined,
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
      reasonCode,
    };
  }

  // Keep verificationUrl null so cards stay on Refresh and never leak legacy appeal URLs;
  // expose the current snapshot's own verification link separately as an optional browser shortcut.
  const directVerifyUrl =
    normalizeVerificationUrl(snapshot.validationUrl) ||
    extractVerificationUrl(snapshot.errorMessage || '');

  return {
    kind: 'verification',
    badgeLabel: s.accountsBadgeRestricted,
    title: s.accountsAnomalyRestrictedTitle,
    summary: s.accountsAnomalyRestrictedSummary,
    rawError: specificError,
    suggestion: s.accountsAnomalyRestrictedSuggestion,
    reasonCode,
    verificationUrl: null,
    directVerifyUrl,
  };
}

function isSuspensionMessage(msg?: string | null): boolean {
  return typeof msg === 'string' && msg.trim() !== '' && TOS_SUSPENSION_RE.test(msg);
}

/** 与后台批量刷新保持一致。已确认封禁的账号只能单独复核，旧版无错误原文的禁止快照也保留保护。 */
export function needsSuspensionRecheck(account: AccountInfo, snapshot?: AccountQuotaSnapshot | null): boolean {
  const alreadyRestricted = snapshot?.isForbidden === true && (
    isSnapshotSuspended(snapshot) ||
    (snapshot.errorMessage == null && !snapshot.ineligibleReason?.trim() && !snapshot.validationUrl?.trim())
  );
  return isSuspensionMessage(account.last_error_message) || alreadyRestricted;
}

export function skipBatchQuotaRefresh(account: AccountInfo, snapshot?: AccountQuotaSnapshot | null): boolean {
  return isAccountNeedsReauth(account, snapshot) || needsSuspensionRecheck(account, snapshot);
}

function isSnapshotSuspended(snapshot?: AccountQuotaSnapshot | null): boolean {
  if (!snapshot || (snapshot.isForbidden !== true && snapshot.isError !== true)) {
    return false;
  }
  return isSuspensionMessage(snapshot.errorMessage) || isSuspensionMessage(snapshot.ineligibleReason);
}

function hasExplicitNonSuspensionForbidden(snapshot?: AccountQuotaSnapshot | null): boolean {
  if (!snapshot || snapshot.isForbidden !== true || isSnapshotSuspended(snapshot) || isSnapshotNetworkError(snapshot)) {
    return false;
  }
  if (snapshot.ineligibleReason?.trim() || snapshot.validationUrl?.trim()) {
    return true;
  }
  const msg = typeof snapshot.errorMessage === 'string' ? snapshot.errorMessage.trim() : '';
  return msg !== '' && !/^HTTP\s+403(?:\s+Forbidden)?$/i.test(msg);
}

function buildSuspendedAnomaly(
  rawError: string,
  s: Record<string, string>,
  snapshot?: AccountQuotaSnapshot | null,
): AccountAnomaly {
  return {
    kind: 'suspended',
    badgeLabel: s.accountsBadgeSuspendedAccount,
    title: s.accountsAnomalySuspendedTitle,
    summary: s.accountsAnomalySuspendedSummary,
    rawError,
    suggestion: s.accountsAnomalySuspendedSuggestion,
    reasonCode: extractAnomalyReasonCode(snapshot, rawError),
    verificationUrl: extractAppealUrl(rawError) || DEFAULT_APPEAL_URL,
  };
}

/**
 * 综合诊断账号异常分类
 *
 * 优先级：需重新登录 (401/EXPIRED) > 最新快照已封禁 > 最新快照明确非封禁 403 (地区/无许可/安全验证) > 账号历史封禁 > 其余 403 > 同步失败
 */
export function resolveAccountAnomaly(
  account: AccountCardUiModel,
  snapshot: AccountQuotaSnapshot | null | undefined,
  s: Record<string, string>,
): AccountAnomaly | null {
  const accountError = account.lastErrorMessage?.trim() ? account.lastErrorMessage : '';
  const snapshotError = snapshot?.errorMessage?.trim() ? snapshot.errorMessage : '';
  const combinedError = [accountError, snapshotError].filter(Boolean).join('\n');

  // 1. 登录失效（401 / EXPIRED / ERROR 携带凭据失效原因）
  const expiredErrorStatus = account.status === 'ERROR' &&
    !isSuspensionMessage(accountError) && isCredentialFailureMessage(accountError);
  if (expiredErrorStatus || hasExpiredCredential(account.status, snapshot)) {
    const errorMsg =
      (isCredentialFailureMessage(snapshotError) ? snapshotError : '') ||
      (isCredentialFailureMessage(accountError) ? accountError : '') ||
      snapshotError ||
      accountError ||
      'HTTP 401 Unauthorized';
    return {
      kind: 'expired',
      badgeLabel: s.accountsBadgeExpired,
      title: s.accountsAnomalyExpiredTitle,
      summary: s.accountsAnomalyExpiredSummary,
      rawError: errorMsg,
      suggestion: s.accountsAnomalyExpiredSuggestion,
    };
  }

  // 2. 最新快照明确为服务条款封禁 / 停用
  if (isSnapshotSuspended(snapshot)) {
    const rawError = snapshotError || accountError || combinedError;
    return buildSuspendedAnomaly(rawError, s, snapshot);
  }

  // 3. 最新快照明确为非封禁 403（如 VALIDATION_REQUIRED / 地区不支持 / 无许可），按最新真实拦截展示
  if (hasExplicitNonSuspensionForbidden(snapshot) && snapshot) {
    return resolveForbiddenAnomaly(snapshot, s);
  }

  // 4. 账号历史封禁记录（无快照、网络报错或空/裸 403 时沿用历史封禁原文）
  if (
    (account.status === 'ERROR' || snapshot?.isForbidden === true || snapshot?.isError === true) &&
    isSuspensionMessage(accountError)
  ) {
    return buildSuspendedAnomaly(accountError, s);
  }

  // 5. 其余 Google 403（裸 403 或网络误报兜底）
  if (snapshot?.isForbidden) {
    return resolveForbiddenAnomaly(snapshot, s);
  }

  // 6. 通用同步失败 / 网络异常
  if (snapshot?.isError || account.status === 'ERROR') {
    const errorMsg = snapshotError || accountError || s.commonFetchFailed;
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
