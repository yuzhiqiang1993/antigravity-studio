/**
 * Accounts 号池配额聚合、配额快照派生与异常诊断纯逻辑层
 *
 * - `presentation/PoolQuotaAggregator.kt`            —— 池配额聚合
 * - `components/AccountAnomalyDiagnosticMapper.kt`   —— 异常诊断
 * - `AccountQuotaSnapshot.kt` 扩展属性               —— 配额快照派生与分桶
 */
import { isPaidTier, resolveAccountTier } from './tierResolver.ts';
import { isCredentialFailureMessage } from './credentialFailure.ts';
import { argonQuotaDisplay, isArgonQuota, standardQuotaGroups } from './argonQuota.ts';
import { familyQuotaBuckets, lowestQuota } from './quotaBuckets.ts';
import {
  clampQuotaPercent2,
  isQuotaTrulyExhausted,
  isQuotaTrulyFull,
  isValidQuotaItem,
  resolveRawQuotaPercent,
} from '../../utils/quotaFormat.ts';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
  ModelQuotaInfo,
  QuotaGroup,
} from '../../types';
import type { AccountCardUiModel, AccountProChannelTier } from './types.ts';

// ============================================================================
// 1. 配额快照派生与分桶（1:1 对齐 AccountQuotaSnapshot.kt 扩展属性）
// ============================================================================

export { isCredentialFailureMessage };

/** 快照错误消息是否具有明确的 401 凭据失效特征 */
export function isSnapshotCredentialExpired(snapshot?: AccountQuotaSnapshot | null): boolean {
  return isCredentialFailureMessage(snapshot?.errorMessage);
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

/** 渠道层级（快照权威优先，1:1 对齐 AccountQuotaSnapshot.effectiveProChannelTier） */
export function effectiveProChannelTier(
  snapshot?: AccountQuotaSnapshot | null
): AccountProChannelTier | null {
  if (!snapshot) return null;
  const raw = String((snapshot as unknown as { proChannelTier?: string }).proChannelTier || '')
    .toUpperCase();
  if (raw === 'PROMO_GEMINI_ONLY') return 'PROMO_GEMINI_ONLY';
  if (raw === 'COMMERCIAL_PAID' || raw === 'PROMO_EXPIRING') return 'COMMERCIAL_PAID';
  // 快照未携带渠道层级时，用付费计划证据兜底（paidTier 才是订阅判据）。
  if (!isPaidTier(resolveAccountTier(snapshot))) return 'FREE';
  const groups = snapshot.groups || [];
  if (groups.length > 0 && !groups.some((g) => (g.family || '').toLowerCase() === 'claude')) {
    return 'PROMO_GEMINI_ONLY';
  }
  return 'COMMERCIAL_PAID';
}

/**
 * 卡片与评分共用的普通模型族分组来源，不合成或改写额度窗口。
 * 普通 gemini / claude 按窗口优先使用 groups；缺失时仅从 models 补真实窗口。
 * Argon 独立池由 argonQuotaDisplay 展示，不参与普通模型族指标。
 */
export function normalizedDisplayGroups(
  snapshot?: AccountQuotaSnapshot | null
): QuotaGroup[] {
  if (!snapshot) return [];
  const groups = snapshot.groups || [];
  const result = standardQuotaGroups(groups);
  const models = (snapshot.models || []).filter((model) => !model.disabled && !isArgonQuota(model));
  const matchesFamily = (m: ModelQuotaInfo, family: string) =>
    (m.family || '').toLowerCase() === family ||
    (!m.family && (m.id || '').toLowerCase().includes(family));

  const fallbackModels = (family: string) => models.filter((model) =>
    matchesFamily(model, family) && (groups.length === 0 ||
      ((model.window === '5h' || model.window === 'weekly') &&
        familyQuotaBuckets(result, family, model.window).length === 0)));

  const geminiModels = fallbackModels('gemini');
  if (geminiModels.length > 0) {
    result.push({
      family: 'gemini',
      label: 'Gemini',
      displayName: 'Gemini',
      buckets: geminiModels,
    } as QuotaGroup);
  }

  const claudeModels = fallbackModels('claude');
  if (claudeModels.length > 0) {
    result.push({
      family: 'claude',
      label: 'Claude',
      displayName: 'Claude',
      buckets: claudeModels,
    } as QuotaGroup);
  }

  return result;
}

// ============================================================================
// 2. 异常诊断（1:1 对齐 AccountAnomalyDiagnosticMapper.kt）
// ============================================================================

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

const VALIDATION_FIELD_RE = /"?(?:validation_?url|appeal_?url)"?\s*:\s*"(https?:\/\/[^"]+)"/i;
const ACCOUNTS_URL_RE = /https?:\/\/accounts\.google\.com\/[^\s"'<>]+/i;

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
      if (lower === 'validation_url' || lower === 'validationurl' || lower === 'verify_url' || lower === 'appeal_url' || lower === 'appealurl') {
        const url = typeof value === 'string' ? value.trim() : '';
        if (url.startsWith('http')) {
          return url.replace(/\\u0026/g, '&').replace(/\\\//g, '/');
        }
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
 * 1. JSON AST 递归搜索 validation_url / validationUrl / verify_url；
 * 2. 遍历 details[].links 提取非帮助文档外链；
 * 3. 正则提取 validation_url 键值；
 * 4. 兜底提取 accounts.google.com 挑战链接并清洗尾部符号。
 */
export function extractVerificationUrl(rawError: string): string | null {
  if (!rawError || rawError.trim() === '') return null;
  try {
    const root = JSON.parse(rawError.trim());
    const fromJson = findValidationUrlInJson(root);
    if (fromJson) return fromJson;

    const errorObj =
      root && typeof root === 'object' && (root as Record<string, unknown>).error
        ? ((root as Record<string, unknown>).error as Record<string, unknown>)
        : (root as Record<string, unknown>);
    const details = errorObj?.details;
    if (Array.isArray(details)) {
      for (const detail of details) {
        const links = (detail as Record<string, unknown>)?.links;
        if (!Array.isArray(links)) continue;
        for (const link of links) {
          const linkObj = link as Record<string, unknown>;
          const url = typeof linkObj?.url === 'string' ? String(linkObj.url).trim() : '';
          const desc = typeof linkObj?.description === 'string' ? String(linkObj.description) : '';
          if (
            url.startsWith('http') &&
            !url.toLowerCase().includes('support.google.com') &&
            desc.toLowerCase() !== 'learn more'
          ) {
            return url.replace(/\\u0026/g, '&').replace(/\\\//g, '/');
          }
        }
      }
    }
  } catch {
    // JSON 解析失败，继续走正则兜底
  }

  const fieldMatch = rawError.match(VALIDATION_FIELD_RE);
  if (fieldMatch && fieldMatch[1]) {
    return fieldMatch[1].replace(/\\u0026/g, '&').replace(/\\\//g, '/');
  }

  const accountsMatch = rawError.match(ACCOUNTS_URL_RE);
  if (accountsMatch) {
    return accountsMatch[0]
      .replace(/\\u0026/g, '&')
      .replace(/\\\//g, '/')
      .replace(/[,}\]".);>]+$/, '');
  }

  return null;
}

/**
 * 综合诊断账号异常分类
 *
 * 优先级：需重新登录 (401/EXPIRED) > 已封禁 (ToS/服务停用) > 403 地区/无许可/安全验证 > 同步失败
 */
export function resolveAccountAnomaly(
  account: AccountCardUiModel,
  snapshot: AccountQuotaSnapshot | null | undefined,
  s: Record<string, string>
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
    return resolveForbiddenAnomaly(snapshot, s);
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

function resolveForbiddenAnomaly(
  snapshot: AccountQuotaSnapshot,
  s: Record<string, string>
): AccountAnomaly {
  const specificError =
    snapshot.errorMessage && snapshot.errorMessage.trim() !== ''
      ? snapshot.errorMessage
      : 'HTTP 403 Forbidden';

  const ineligibleReason = String(snapshot.ineligibleReason || '').toUpperCase();
  if (ineligibleReason === 'UNSUPPORTED_LOCATION') {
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

  if (/SUBSCRIPTION_REQUIRED|does not have a valid license/i.test(specificError)) {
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

  return {
    kind: 'verification',
    badgeLabel: s.accountsBadgeRestricted,
    title: s.accountsAnomalyRestrictedTitle,
    summary: s.accountsAnomalyRestrictedSummary,
    rawError: specificError,
    suggestion: s.accountsAnomalyRestrictedSuggestion,
    verificationUrl: extractVerificationUrl(specificError),
  };
}

// ============================================================================
// 3. 池配额聚合（1:1 对齐 PoolQuotaAggregator）
// ============================================================================

export interface PoolWindowQuota {
  remainingSum: number;
  validAccounts: number;
  exhaustedAccounts: number;
  overallPercentage: number;
}

export interface PoolFamilyQuotaSummary {
  family: string;
  label: string;
  fiveHour: PoolWindowQuota | null;
  weekly: PoolWindowQuota | null;
  effectiveCapacity: PoolWindowQuota | null;
  sharedAccounts?: number;
}

function summarizeWindow(
  remainingSum: number,
  validAccounts: number,
  exhaustedAccounts: number,
  fullAccounts: number
): PoolWindowQuota | null {
  if (validAccounts <= 0) return null;
  return {
    remainingSum: Math.round(remainingSum * 100) / 100,
    validAccounts,
    exhaustedAccounts,
    overallPercentage: clampQuotaPercent2(remainingSum / validAccounts, {
      trulyFull: fullAccounts === validAccounts,
      trulyExhausted: exhaustedAccounts === validAccounts,
    }),
  };
}

/** 单模型族池配额聚合 */
export function aggregateFamilyQuota(
  family: string,
  label: string,
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>
): PoolFamilyQuotaSummary | null {
  let fiveHourRemainingSum = 0;
  let fiveHourValidAccounts = 0;
  let fiveHourExhaustedAccounts = 0;
  let fiveHourFullAccounts = 0;

  let weeklyRemainingSum = 0;
  let weeklyValidAccounts = 0;
  let weeklyExhaustedAccounts = 0;
  let weeklyFullAccounts = 0;

  let effectiveRemainingSum = 0;
  let effectiveValidAccounts = 0;
  let effectiveExhaustedAccounts = 0;
  let effectiveFullAccounts = 0;

  const targetFamily = family.toLowerCase();

  for (const acc of accounts) {
    const snapshot = quotas[acc.id];
    if (!snapshot || snapshot.isForbidden || snapshot.isError) continue;

    const groups = snapshot.groups || [];
    let fiveHourBucket: ModelQuotaInfo | null = null;
    let weeklyBucket: ModelQuotaInfo | null = null;

    if (groups.length > 0) {
      const stdGroups = standardQuotaGroups(groups);
      fiveHourBucket = lowestQuota(familyQuotaBuckets(stdGroups, targetFamily, '5h'));
      weeklyBucket = lowestQuota(familyQuotaBuckets(stdGroups, targetFamily, 'weekly'));
    } else {
      const familyModels = (snapshot.models || []).filter(
        (m) =>
          !m.disabled &&
          !isArgonQuota(m) &&
          ((m.family || '').toLowerCase() === targetFamily ||
            m.id.toLowerCase().includes(targetFamily))
      );
      fiveHourBucket = lowestQuota(familyModels.filter((b) => b.window === '5h'));
      weeklyBucket = lowestQuota(familyModels.filter((b) => b.window === 'weekly'));
    }

    const hasValidFiveHour = isValidQuotaItem(fiveHourBucket);
    const hasValidWeekly = isValidQuotaItem(weeklyBucket);

    if (hasValidFiveHour) {
      fiveHourRemainingSum += resolveRawQuotaPercent(fiveHourBucket);
      fiveHourValidAccounts += 1;
      if (isQuotaTrulyExhausted(fiveHourBucket)) fiveHourExhaustedAccounts += 1;
      if (isQuotaTrulyFull(fiveHourBucket)) fiveHourFullAccounts += 1;
    }

    if (hasValidWeekly) {
      weeklyRemainingSum += resolveRawQuotaPercent(weeklyBucket);
      weeklyValidAccounts += 1;
      if (isQuotaTrulyExhausted(weeklyBucket)) weeklyExhaustedAccounts += 1;
      if (isQuotaTrulyFull(weeklyBucket)) weeklyFullAccounts += 1;
    }

    // 有效可调度 5 小时容量：周额度耗尽的账号贡献为 0
    if (hasValidFiveHour || hasValidWeekly) {
      const isWeeklyExhausted = hasValidWeekly && isQuotaTrulyExhausted(weeklyBucket);
      const rawFiveHourPct = hasValidFiveHour ? resolveRawQuotaPercent(fiveHourBucket) : 100;
      const effectiveContribution = isWeeklyExhausted ? 0 : rawFiveHourPct;
      const isEffectiveExhausted =
        isWeeklyExhausted || (hasValidFiveHour && isQuotaTrulyExhausted(fiveHourBucket));
      const isEffectiveFull =
        !isEffectiveExhausted && (!hasValidFiveHour || isQuotaTrulyFull(fiveHourBucket));

      effectiveRemainingSum += effectiveContribution;
      effectiveValidAccounts += 1;
      if (isEffectiveExhausted) effectiveExhaustedAccounts += 1;
      if (isEffectiveFull) effectiveFullAccounts += 1;
    }
  }

  const summary: PoolFamilyQuotaSummary = {
    family,
    label,
    fiveHour: summarizeWindow(
      fiveHourRemainingSum,
      fiveHourValidAccounts,
      fiveHourExhaustedAccounts,
      fiveHourFullAccounts
    ),
    weekly: summarizeWindow(
      weeklyRemainingSum,
      weeklyValidAccounts,
      weeklyExhaustedAccounts,
      weeklyFullAccounts
    ),
    effectiveCapacity: summarizeWindow(
      effectiveRemainingSum,
      effectiveValidAccounts,
      effectiveExhaustedAccounts,
      effectiveFullAccounts
    ),
  };

  if (!summary.fiveHour && !summary.weekly && !summary.effectiveCapacity) return null;
  return summary;
}

function aggregateArgonQuota(
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>
): PoolFamilyQuotaSummary | null {
  let remainingSum = 0;
  let validAccounts = 0;
  let exhaustedAccounts = 0;
  let fullAccounts = 0;
  let sharedAccounts = 0;
  for (const account of accounts) {
    const display = argonQuotaDisplay(quotas[account.id]);
    if (display?.state === 'shared') {
      sharedAccounts += 1;
      continue;
    }
    const weekly = display?.state === 'independent' ? display.weekly : undefined;
    if (!isValidQuotaItem(weekly)) continue;
    remainingSum += resolveRawQuotaPercent(weekly);
    validAccounts += 1;
    if (isQuotaTrulyExhausted(weekly)) exhaustedAccounts += 1;
    if (isQuotaTrulyFull(weekly)) fullAccounts += 1;
  }
  if (validAccounts === 0 && sharedAccounts === 0) return null;
  return {
    family: 'gemini-argon', label: 'Argon',
    fiveHour: null, weekly: summarizeWindow(remainingSum, validAccounts, exhaustedAccounts, fullAccounts),
    effectiveCapacity: null, sharedAccounts,
  };
}

/** 全池配额聚合（1:1 对齐 PoolQuotaAggregator.calculate） */
export function calculatePoolQuotaSummaries(
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
  excludedAccountIds: Set<string>
): PoolFamilyQuotaSummary[] {
  const members = accounts.filter((acc) =>
    isAccountPoolMember(acc, quotas[acc.id], excludedAccountIds)
  );
  const result: PoolFamilyQuotaSummary[] = [];
  const gemini = aggregateFamilyQuota('gemini', 'Gemini', members, quotas);
  if (gemini) result.push(gemini);
  const claude = aggregateFamilyQuota('claude', 'Claude', members, quotas);
  if (claude) result.push(claude);
  const argon = aggregateArgonQuota(members, quotas);
  if (argon) result.push(argon);
  return result;
}

/** 账号池成员判定（1:1 对齐 AccountPoolMembership.isMember） */
export function isAccountPoolMember(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | null | undefined,
  excludedAccountIds: Set<string>
): boolean {
  if (excludedAccountIds.has(account.id)) return false;
  const status = String(account.status || '').toUpperCase();
  if (status === 'EXPIRED' || status === 'ERROR') return false;
  if (!snapshot) return true;
  return !snapshot.isForbidden && !snapshot.isError;
}
