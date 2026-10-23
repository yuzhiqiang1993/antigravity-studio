/**
 * Accounts 页面类型、枚举与纯函数计算层
 *
 * 1:1 对齐 CMP：
 * - `screens/AccountsViewTypes.kt`        —— 枚举与判定纯函数
 * - `presentation/AccountDisplaySorter.kt` —— 过滤与排序
 * - `presentation/PoolQuotaAggregator.kt`  —— 池配额聚合
 * - `components/AccountAnomalyDiagnosticMapper.kt` —— 异常诊断
 * - `utils/TimeFormatters.kt`              —— 时间格式化
 * - `presentation/ModelQuotaUiExt.kt`      —— 配额倒计时文案
 * - `components/AccountCardUiModel.kt`     —— 卡片 UI 模型
 */
import { ACCOUNT_POOL_STRATEGIES } from '../../utils/accountPoolStrategy.ts';
export type { AccountPoolRelayStrategy } from '../../utils/accountPoolStrategy.ts';
import type { AccountPoolRelayStrategy } from '../../utils/accountPoolStrategy.ts';
import { isPaidTier, resolveAccountTier } from './tierResolver.ts';
import { argonQuotaDisplay, isArgonQuota, standardQuotaGroups } from './argonQuota.ts';
export { resolveAccountTier } from './tierResolver.ts';
export type { ResolvedTier, TierEvidence } from './tierResolver.ts';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
  ModelQuotaInfo,
  QuotaGroup,
} from '../../types';

// ============================================================================
// 1. 枚举（1:1 对齐 AccountsViewTypes.kt）
// ============================================================================

/** 账号列表模型族视图 Tab */
export type AccountModelTab = 'GEMINI' | 'CLAUDE';

export const AccountModelTab = {
  GEMINI: 'GEMINI' as AccountModelTab,
  CLAUDE: 'CLAUDE' as AccountModelTab,
};

export function modelTabFamilyKey(tab: AccountModelTab): string {
  return tab === 'GEMINI' ? 'gemini' : 'claude';
}

/** 账号列表视图模式 */
export type AccountsViewMode = 'GRID' | 'LIST';

/** 账号列表排序维度 */
export type AccountsSortMode =
  | 'DEFAULT'
  | 'CLAUDE_PRIORITY'
  | 'GEMINI_FIVE_HOUR_QUOTA_DESC'
  | 'GEMINI_WEEKLY_QUOTA_DESC'
  | 'GEMINI_FIVE_HOUR_RESET_ASC'
  | 'GEMINI_WEEKLY_RESET_ASC'
  | 'CLAUDE_AVAILABILITY'
  | 'EMAIL_ASC';

/** 账号列表排序方向 */
export type AccountsSortDirection = 'ASC' | 'DESC';

export const SORT_MODE_DEFAULT_DIRECTION: Record<AccountsSortMode, AccountsSortDirection> = {
  DEFAULT: 'DESC',
  CLAUDE_PRIORITY: 'DESC',
  GEMINI_FIVE_HOUR_QUOTA_DESC: 'DESC',
  GEMINI_WEEKLY_QUOTA_DESC: 'DESC',
  GEMINI_FIVE_HOUR_RESET_ASC: 'ASC',
  GEMINI_WEEKLY_RESET_ASC: 'ASC',
  CLAUDE_AVAILABILITY: 'ASC',
  EMAIL_ASC: 'ASC',
};

export function oppositeDirection(direction: AccountsSortDirection): AccountsSortDirection {
  return direction === 'ASC' ? 'DESC' : 'ASC';
}

/** 官方调度策略展示顺序，与共享策略定义保持一致。 */
export const ALL_RELAY_STRATEGIES = ACCOUNT_POOL_STRATEGIES;

/** 账号池调度配置（1:1 对齐 AccountPoolRelayConfig） */
export interface AccountPoolRelayConfig {
  enabled: boolean;
  strategy: AccountPoolRelayStrategy;
  excluded_account_ids: string[];
  candidate_min_percent: number;
  rate_limit_cooldown_seconds: number;
}

export const DEFAULT_CANDIDATE_MIN_PERCENT = 5;
export const PRESET_CANDIDATE_MIN_PERCENTS = [3, 5, 10, 15, 20];
export const DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS = 60;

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

// ============================================================================
// 2. 卡片 UI 模型（1:1 对齐 AccountCardUiModel）
// ============================================================================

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
  lastErrorMessage?: string | null;
  proChannelTier: AccountProChannelTier;
  isPinned?: boolean;
}

export interface AccountProxyConfig {
  enabled: boolean;
  protocol: 'http' | 'socks5' | string;
  host: string;
  port: number;
  username?: string | null;
  password?: string | null;
}

/** 账号邮箱脱敏（1:1 对齐 AccountCardUiModel.maskedEmail） */
export function maskEmail(email: string): string {
  const parts = (email || '').split('@');
  if (parts.length !== 2) return email;
  const local = parts[0];
  const domain = parts[1];
  const visibleLength = Math.min(Math.max(Math.floor(local.length / 2), 2), 4);
  return local.slice(0, visibleLength) + '****@' + domain;
}

function normalizeTier(tier?: string | null): AccountTier {
  const t = String(tier || '').toUpperCase();
  if (t === 'ULTRA') return 'ULTRA';
  if (t === 'ENTERPRISE') return 'ENTERPRISE';
  if (t === 'PRO') return 'PRO';
  return 'FREE';
}

function normalizeStatus(status?: string | null): AccountStatus {
  const s = String(status || '').toUpperCase();
  if (s === 'ACTIVE') return 'ACTIVE';
  if (s === 'EXPIRED') return 'EXPIRED';
  if (s === 'ERROR') return 'ERROR';
  return 'STANDBY';
}

function normalizeAvailability(status?: string | null): ModelAvailabilityStatus {
  const s = String(status || '').toUpperCase();
  if (s === 'AVAILABLE') return 'AVAILABLE';
  if (s === 'RATE_LIMITED') return 'RATE_LIMITED';
  if (s === 'RESTRICTED') return 'RESTRICTED';
  return 'UNTESTED';
}

/** 将核心领域 AccountInfo 映射为表现层脱敏的 AccountCardUiModel */
export function toUiModel(account: AccountInfo): AccountCardUiModel {
  const email = account.profile?.email || '';
  const tier = normalizeTier(account.profile?.tier);
  const status = normalizeStatus(account.status);
  const claudeStatus = normalizeAvailability(account.claude_status);
  const tags = account.tags || [];

  const proChannelTier: AccountProChannelTier = (() => {
    if (status === 'EXPIRED') return 'FREE';
    if (
      tier === 'PRO' &&
      (claudeStatus === 'RESTRICTED' || tags.some((t) => t.toLowerCase() === 'jio'))
    ) {
      return 'PROMO_GEMINI_ONLY';
    }
    if (tier === 'PRO') return 'COMMERCIAL_PAID';
    return 'FREE';
  })();

  return {
    id: account.id,
    email,
    name: (account.profile?.name || '').trim() || email.split('@')[0] || email,
    avatarUrl: account.profile?.avatarUrl,
    tier,
    claudeStatus,
    tags,
    lastUpdated: account.last_refreshed_at || 0,
    weight: account.sort_order || 0,
    customNote: account.custom_note,
    proxyConfig: account.proxy_config as AccountProxyConfig | null | undefined,
    geminiStatus: normalizeAvailability(account.gemini_status),
    status,
    lastErrorMessage: account.last_error_message,
    proChannelTier,
    isPinned: account.is_pinned,
  };
}

/** 代理配置是否有效（1:1 对齐 AccountProxyConfig.isValid） */
export function isProxyValid(proxy?: AccountProxyConfig | null): boolean {
  return !!proxy && proxy.enabled === true && !!proxy.host && proxy.port > 0;
}

// ============================================================================
// 3. 配额快照派生（1:1 对齐 AccountQuotaSnapshot.kt 扩展属性）
// ============================================================================

/** 快照错误消息是否具有明确的 401 凭据失效特征 */
export function isSnapshotCredentialExpired(snapshot?: AccountQuotaSnapshot | null): boolean {
  const msg = snapshot?.errorMessage;
  if (!msg) return false;
  const lower = msg.toLowerCase();
  return (
    lower.includes('401') ||
    lower.includes('unauthorized') ||
    lower.includes('invalid_grant') ||
    lower.includes('token expired') ||
    msg.includes('Token 已失效') ||
    lower.includes('token revoked')
  );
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

/** 账号凭据是否已失效 */
export function isCredentialExpired(
  account: AccountInfo,
  snapshot?: AccountQuotaSnapshot | null
): boolean {
  return normalizeStatus(account.status) === 'EXPIRED' || isSnapshotCredentialExpired(snapshot);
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
 * 归一化展示分组（1:1 对齐 AccountQuotaSnapshot.normalizedDisplayGroups）：
 * 优先使用 groups；否则按 models 推导普通 gemini / claude 分组。
 * Argon 独立池由 argonQuotaDisplay 展示，不参与普通模型族指标。
 */
export function normalizedDisplayGroups(
  snapshot?: AccountQuotaSnapshot | null
): QuotaGroup[] {
  if (!snapshot) return [];
  const groups = snapshot.groups || [];
  if (groups.length > 0) return standardQuotaGroups(groups);

  const models = (snapshot.models || []).filter((model) => !model.disabled && !isArgonQuota(model));
  if (models.length === 0) return [];

  const result: QuotaGroup[] = [];
  const isGemini = (m: ModelQuotaInfo) =>
    m.family === 'gemini' || m.id.includes('gemini');
  const isClaude = (m: ModelQuotaInfo) =>
    m.family === 'claude' || m.id.includes('claude') || m.id.includes('gpt');

  const geminiModels = models.filter(isGemini);
  if (geminiModels.length > 0) {
    const fiveHour =
      geminiModels.find((m) => m.window === '5h') || geminiModels[0];
    const weekly =
      geminiModels.find((m) => m.window === 'weekly') || {
        ...fiveHour,
        id: 'gemini-weekly',
        displayName: '周额度',
        window: 'weekly',
      };
    result.push({
      family: 'gemini',
      label: 'Gemini',
      displayName: 'Gemini',
      buckets: [fiveHour, weekly],
    } as QuotaGroup);
  }

  const claudeModels = models.filter(isClaude);
  if (claudeModels.length > 0) {
    const fiveHour =
      claudeModels.find((m) => m.window === '5h') || claudeModels[0];
    const weekly =
      claudeModels.find((m) => m.window === 'weekly') || {
        ...fiveHour,
        id: 'claude-weekly',
        displayName: '周额度',
        window: 'weekly',
      };
    result.push({
      family: 'claude',
      label: 'Claude',
      displayName: 'Claude',
      buckets: [fiveHour, weekly],
    } as QuotaGroup);
  }

  return result;
}

// ============================================================================
// 4. 账号视图角标与统计（1:1 对齐 AccountsViewTypes.kt）
// ============================================================================

/** 计算账号视图角标文案：存在搜索/标签过滤时显示 "匹配数/总数" */
export function calculateAccountsBadge(
  totalCount: number,
  displayCount: number,
  searchQuery: string,
  selectedTag?: string | null
): string {
  return searchQuery.trim() !== '' || selectedTag != null
    ? `${displayCount}/${totalCount}`
    : `${totalCount}`;
}

/** 统计凭据已失效的账号数量 */
export function calculateExpiredAccountsCount(
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>
): number {
  return accounts.filter((acc) => isCredentialExpired(acc, quotas[acc.id])).length;
}

/**
 * 判定账号是否具备 Claude 模型使用资格（1:1 对齐 isClaudeEligibleAccount）
 *
 * 快照权威排他原则：
 * 1. claudeStatus 明确 RESTRICTED → 直接判定无资格；
 * 2. 已有快照 → 快照为运行时权威数据，绝不回退静态推测；
 * 3. 无快照（冷启动离线态）→ 静态推测：PRO 且未携带 "jio" 标签。
 */
export function isClaudeEligibleAccount(
  account: AccountInfo,
  snapshot?: AccountQuotaSnapshot | null
): boolean {
  if (normalizeAvailability(account.claude_status) === 'RESTRICTED') return false;

  if (snapshot) {
    const channelTier = effectiveProChannelTier(snapshot);
    const groups = snapshot.groups || [];
    const models = snapshot.models || [];
    const hasQuota =
      groups.some((g) => (g.family || '').toLowerCase() === 'claude') ||
      models.some((m) => (m.family || '').toLowerCase() === 'claude');
    const hasClaudeAccess =
      channelTier === 'COMMERCIAL_PAID' || channelTier === 'PROMO_EXPIRING';
    return hasClaudeAccess || hasQuota;
  }

  const tier = normalizeTier(account.profile?.tier);
  const tags = account.tags || [];
  return tier === 'PRO' && !tags.some((t) => t.toLowerCase() === 'jio');
}

// ============================================================================
// 5. 时间与倒计时格式化（1:1 对齐 TimeFormatters.kt / ModelQuotaUiExt.kt）
// ============================================================================

function pad2(n: number): string {
  return n >= 0 && n <= 9 ? `0${n}` : String(n);
}

/** 格式化账号卡片上次更新时间 (yyyy/MM/dd HH:mm) */
export function formatAccountCardDate(timestampMs: number): string {
  if (!timestampMs || timestampMs <= 0) return '--';
  const d = new Date(timestampMs);
  if (Number.isNaN(d.getTime())) return '--';
  return `${d.getFullYear()}/${pad2(d.getMonth() + 1)}/${pad2(d.getDate())} ${pad2(
    d.getHours()
  )}:${pad2(d.getMinutes())}`;
}

/** 格式化配额重置时间 (MM/dd HH:mm) */
export function formatQuotaResetTime(resetEpochSeconds?: number | null): string | null {
  if (!resetEpochSeconds || resetEpochSeconds <= 0) return null;
  const d = new Date(resetEpochSeconds * 1000);
  if (Number.isNaN(d.getTime())) return null;
  return `${pad2(d.getMonth() + 1)}/${pad2(d.getDate())} ${pad2(d.getHours())}:${pad2(
    d.getMinutes()
  )}`;
}

/** 紧凑倒计时：天/小时/分钟（1:1 对齐 formattedCountdown） */
export function formattedCountdown(
  item: ModelQuotaInfo,
  s: Record<string, string>,
  nowEpochSeconds: number = Math.floor(Date.now() / 1000)
): string | null {
  const reset = item.resetTimeEpochSeconds;
  if (!reset || reset <= nowEpochSeconds) return null;
  const seconds = reset - nowEpochSeconds;
  const totalMinutes = Math.floor(seconds / 60);
  const hours = Math.floor(totalMinutes / 60);
  const minutes = totalMinutes % 60;
  const days = Math.floor(hours / 24);
  const remHours = hours % 24;

  const t = (key: string, params?: Record<string, string | number>): string => {
    let str = s[key] || key;
    if (params) {
      Object.entries(params).forEach(([k, v]) => {
        str = str.split(`{{${k}}}`).join(String(v));
        str = str.split(`$${k}`).join(String(v));
      });
    }
    return str;
  };

  if (days > 0) {
    return remHours > 0
      ? t('formatCountdownDaysHours', { days, hours: remHours })
      : t('formatCountdownDays', { days });
  }
  if (hours > 0) {
    return minutes > 0
      ? t('formatCountdownHoursMinutes', { hours, minutes })
      : t('formatCountdownHours', { hours });
  }
  if (minutes > 0) return t('formatCountdownMinutes', { minutes });
  return t('formatCountdownLessThanMinute');
}

/**
 * 配额行重置描述（1:1 对齐 resetDisplayText）
 * 返回 [描述文案, 精确时间点或 null]
 */
export function resetDisplayText(
  item: ModelQuotaInfo,
  s: Record<string, string>,
  nowEpochSeconds: number = Math.floor(Date.now() / 1000)
): [string, string | null] {
  const full = (item.percentage ?? 0) >= 100;
  const reset = item.resetTimeEpochSeconds;
  if (!reset || (full && reset <= nowEpochSeconds)) {
    return [full ? s.accountsQuotaFull : s.accountsQuotaResetSoon, null];
  }
  const date = formatQuotaResetTime(reset);
  if (!date) {
    return [full ? s.accountsQuotaFull : s.accountsQuotaResetSoon, null];
  }
  const countdown = formattedCountdown(item, s, nowEpochSeconds);
  const description = countdown
    ? `${countdown}${s.accountsQuotaResetInSuffix}`
    : s.accountsQuotaResetSoon;
  return [description, date];
}

/** 配额色（1:1 对齐 StudioThemeColors.quotaColor：>=70 健康 / >=30 警告 / 其余危急） */
export function quotaColorVar(percentage: number): string {
  if (percentage >= 70) return 'var(--studio-status-success)';
  if (percentage >= 30) return 'var(--studio-status-warning)';
  return 'var(--studio-status-error)';
}

// ============================================================================
// 6. 异常诊断（1:1 对齐 AccountAnomalyDiagnosticMapper.kt）
// ============================================================================

export interface AccountAnomaly {
  badgeLabel: string;
  title: string;
  rawError: string;
  suggestion: string;
  verificationUrl?: string | null;
}

const VALIDATION_FIELD_RE = /"?validation_?url"?\s*:\s*"(https?:\/\/[^"]+)"/i;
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
      if (lower === 'validation_url' || lower === 'validationurl' || lower === 'verify_url') {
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
 * 综合诊断账号异常分类（1:1 对齐 resolveAccountAnomaly）
 *
 * 优先级：凭据失效 > 403 风控（网络异常降级）> 通用异常
 */
export function resolveAccountAnomaly(
  account: AccountCardUiModel,
  snapshot: AccountQuotaSnapshot | null | undefined,
  s: Record<string, string>
): AccountAnomaly | null {
  // 1. 凭据失效（401 / EXPIRED）——最高优先级
  if (account.status === 'EXPIRED' || isSnapshotCredentialExpired(snapshot)) {
    const errorMsg =
      snapshot?.errorMessage || account.lastErrorMessage || 'HTTP 401 Unauthorized';
    return {
      badgeLabel: s.accountsBadgeExpired,
      title: s.accountsAnomalyExpiredTitle,
      rawError: errorMsg,
      suggestion: s.accountsAnomalyExpiredSuggestion,
    };
  }

  // 2. Google 403：优先区分「无可用层级许可 / 地区不支持」与真正的安全验证挑战
  if (snapshot?.isForbidden) {
    const specificError =
      snapshot.errorMessage && snapshot.errorMessage.trim() !== ''
        ? snapshot.errorMessage
        : 'HTTP 403 Forbidden';

    const ineligibleReason = String(snapshot.ineligibleReason || '').toUpperCase();
    const licenseRejected = /SUBSCRIPTION_REQUIRED|does not have a valid license/i.test(specificError);
    if (ineligibleReason === 'UNSUPPORTED_LOCATION' || licenseRejected) {
      const isRegion = ineligibleReason === 'UNSUPPORTED_LOCATION';
      return {
        badgeLabel: s.accountsBadgeNoLicense,
        title: isRegion ? s.accountsAnomalyRegionTitle : s.accountsAnomalyNoLicenseTitle,
        rawError: specificError,
        suggestion: isRegion
          ? s.accountsAnomalyRegionSuggestion
          : s.accountsAnomalyNoLicenseSuggestion,
      };
    }

    if (isSnapshotNetworkError(snapshot)) {
      return {
        badgeLabel: s.accountsBadgeError,
        title: s.accountsAnomalyErrorTitle,
        rawError: specificError,
        suggestion: s.accountsAnomalyErrorSuggestion,
      };
    }

    return {
      badgeLabel: s.accountsBadgeRestricted,
      title: s.accountsAnomalyRestrictedTitle,
      rawError: specificError,
      suggestion: s.accountsAnomalyRestrictedSuggestion,
      verificationUrl: extractVerificationUrl(specificError),
    };
  }

  // 3. 通用配额拉取错误 / 网络异常
  if (snapshot?.isError || account.status === 'ERROR') {
    const errorMsg = snapshot?.errorMessage || account.lastErrorMessage || s.commonFetchFailed;
    return {
      badgeLabel: s.accountsBadgeError,
      title: s.accountsAnomalyErrorTitle,
      rawError: errorMsg,
      suggestion: s.accountsAnomalyErrorSuggestion,
    };
  }

  return null;
}

// ============================================================================
// 7. 池配额聚合（1:1 对齐 PoolQuotaAggregator）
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
  exhaustedAccounts: number
): PoolWindowQuota | null {
  if (validAccounts <= 0) return null;
  return {
    remainingSum,
    validAccounts,
    exhaustedAccounts,
    overallPercentage: Math.round(remainingSum / validAccounts),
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

  let weeklyRemainingSum = 0;
  let weeklyValidAccounts = 0;
  let weeklyExhaustedAccounts = 0;

  let effectiveRemainingSum = 0;
  let effectiveValidAccounts = 0;
  let effectiveExhaustedAccounts = 0;

  for (const acc of accounts) {
    const snapshot = quotas[acc.id];
    if (!snapshot || snapshot.isForbidden || snapshot.isError) continue;

    const groups = snapshot.groups || [];
    const buckets =
      groups.length > 0
        ? standardQuotaGroups(groups).find((g) => (g.family || '').toLowerCase() === family.toLowerCase())?.buckets ||
          []
        : (snapshot.models || []).filter(
            (m) =>
              !m.disabled && !isArgonQuota(m) &&
              ((m.family || '').toLowerCase() === family.toLowerCase() ||
                m.id.toLowerCase().includes(family.toLowerCase()))
          );

    const fiveHourBucket = buckets.find((b) => b.window === '5h');
    const weeklyBucket = buckets.find((b) => b.window === 'weekly');

    if (fiveHourBucket) {
      const pct = Math.min(Math.max(fiveHourBucket.percentage ?? 0, 0), 100);
      fiveHourRemainingSum += pct;
      fiveHourValidAccounts += 1;
      if (pct <= 0 || fiveHourBucket.isExhausted) fiveHourExhaustedAccounts += 1;
    }

    if (weeklyBucket) {
      const pct = Math.min(Math.max(weeklyBucket.percentage ?? 0, 0), 100);
      weeklyRemainingSum += pct;
      weeklyValidAccounts += 1;
      if (pct <= 0 || weeklyBucket.isExhausted) weeklyExhaustedAccounts += 1;
    }

    // 有效可调度 5 小时容量：周额度耗尽的账号贡献为 0
    if (fiveHourBucket || weeklyBucket) {
      const isWeeklyExhausted =
        !!weeklyBucket && ((weeklyBucket.percentage ?? 0) <= 0 || weeklyBucket.isExhausted);
      const rawFiveHourPct = fiveHourBucket
        ? Math.min(Math.max(fiveHourBucket.percentage ?? 0, 0), 100)
        : 100;
      const effectiveContribution = isWeeklyExhausted ? 0 : rawFiveHourPct;

      effectiveRemainingSum += effectiveContribution;
      effectiveValidAccounts += 1;
      if (
        effectiveContribution <= 0 ||
        isWeeklyExhausted ||
        (fiveHourBucket != null && fiveHourBucket.isExhausted)
      ) {
        effectiveExhaustedAccounts += 1;
      }
    }
  }

  const summary: PoolFamilyQuotaSummary = {
    family,
    label,
    fiveHour: summarizeWindow(fiveHourRemainingSum, fiveHourValidAccounts, fiveHourExhaustedAccounts),
    weekly: summarizeWindow(weeklyRemainingSum, weeklyValidAccounts, weeklyExhaustedAccounts),
    effectiveCapacity: summarizeWindow(
      effectiveRemainingSum,
      effectiveValidAccounts,
      effectiveExhaustedAccounts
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
  let sharedAccounts = 0;
  for (const account of accounts) {
    const display = argonQuotaDisplay(quotas[account.id]);
    if (display?.state === 'shared') {
      sharedAccounts += 1;
      continue;
    }
    const weekly = display?.state === 'independent' ? display.weekly : undefined;
    if (!weekly || !Number.isFinite(weekly.percentage)) continue;
    const percent = weekly.isExhausted ? 0 : Math.min(Math.max(weekly.percentage, 0), 100);
    remainingSum += percent;
    validAccounts += 1;
    if (percent <= 0) exhaustedAccounts += 1;
  }
  if (validAccounts === 0 && sharedAccounts === 0) return null;
  return {
    family: 'gemini-argon', label: 'Gemini 4 Argon',
    fiveHour: null, weekly: summarizeWindow(remainingSum, validAccounts, exhaustedAccounts),
    effectiveCapacity: null, sharedAccounts,
  };
}

/** 全池配额聚合（1:1 对齐 PoolQuotaAggregator.calculate） */
export function calculatePoolQuotaSummaries(
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
  excludedAccountIds: Set<string>
): PoolFamilyQuotaSummary[] {
  const members = accounts.filter((acc) => !excludedAccountIds.has(acc.id));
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
  const status = normalizeStatus(account.status);
  if (status === 'EXPIRED' || status === 'ERROR') return false;
  if (!snapshot) return true;
  return !snapshot.isForbidden && !snapshot.isError;
}

// ============================================================================
// 8. 排序与过滤（1:1 对齐 AccountDisplaySorter.calculateDisplayAccounts）
// ============================================================================

export interface DisplayAccountsInput {
  accounts: AccountInfo[];
  searchQuery: string;
  sortMode: AccountsSortMode;
  direction: AccountsSortDirection;
  quotas: Record<string, AccountQuotaSnapshot>;
  selectedTag?: string | null;
  targetFamily: string;
  /** 接力候选顺序（顶栏看板下发的 topRelayAccounts 顺序） */
  topRelayAccounts?: AccountInfo[];
  /** 池成员 ID 集合 */
  poolAccountIds?: Set<string>;
  /** 当前 Tab 正在服务的账号 ID 集合 */
  servingAccountIds?: Set<string>;
  /** 接力策略启用状态 */
  isRelayEnabled?: boolean;
  /** 当前策略 */
  strategy?: AccountPoolRelayStrategy | null;
  /** 会话绑定数量（STICKY_SESSION） */
  boundAccountCounts?: Record<string, number>;
  /** 固定活跃账号置顶 */
  pinActive?: boolean;
  /** 活跃账号 ID 集合（pinActive 时生效） */
  currentlyActiveAccountIds?: Set<string>;
  /** 活跃账号开始时间（pinActive 时生效，用于组内排序） */
  activeAccountStartTimes?: Record<string, number>;
  /** 接力候选阈值（百分比） */
  candidateMinPercent?: number;
  /** 宿主账号 ID */
  hostAccountId?: string | null;
}

interface SortingQuota {
  percentage: number;
  remainingFraction: number;
  resetTimeEpochSeconds: number | null;
}

function sortingQuota(
  snapshot: AccountQuotaSnapshot | null | undefined,
  sortMode: AccountsSortMode,
  targetFamily: string
): SortingQuota | null {
  if (!snapshot) return null;
  const groups = normalizedDisplayGroups(snapshot);
  const group = groups.find((g) => (g.family || '').toLowerCase() === targetFamily.toLowerCase());
  const buckets = group?.buckets || [];
  const isFiveHour =
    sortMode === 'GEMINI_FIVE_HOUR_QUOTA_DESC' || sortMode === 'GEMINI_FIVE_HOUR_RESET_ASC';
  const bucket =
    buckets.find((b) => (isFiveHour ? b.window === '5h' : b.window === 'weekly')) || buckets[0];
  if (!bucket) return null;
  return {
    percentage: bucket.percentage ?? 0,
    remainingFraction: bucket.remainingFraction ?? 0,
    resetTimeEpochSeconds: bucket.resetTimeEpochSeconds ?? null,
  };
}

/** 周重置顺位优先分（越小越先重置，优先顺位越高） */
function weeklyResetPriorityScore(
  snapshot: AccountQuotaSnapshot | null | undefined,
  family: string
): number {
  if (!snapshot) return Number.MAX_SAFE_INTEGER;
  const groups = normalizedDisplayGroups(snapshot);
  const group = groups.find((g) => (g.family || '').toLowerCase() === family.toLowerCase());
  const weekly = group?.buckets?.find((b) => b.window === 'weekly');
  if (!weekly) return Number.MAX_SAFE_INTEGER;
  const reset = weekly.resetTimeEpochSeconds;
  if (!reset || reset <= 0) return Number.MAX_SAFE_INTEGER;
  return reset;
}

/** 是否具备展示顺位资格（1:1 对齐 isEligibleForDisplayPriority） */
function isEligibleForDisplayPriority(
  snapshot: AccountQuotaSnapshot | null | undefined,
  family: string,
  thresholdPercent: number
): boolean {
  if (!snapshot || snapshot.isForbidden || snapshot.isError) return false;
  const groups = normalizedDisplayGroups(snapshot);
  const group = groups.find((g) => (g.family || '').toLowerCase() === family.toLowerCase());
  const buckets = group?.buckets || [];
  const fiveHour = buckets.find((b) => b.window === '5h');
  const weekly = buckets.find((b) => b.window === 'weekly');
  if (!weekly) return false;
  const weeklyPct = weekly.percentage ?? 0;
  if (weeklyPct <= 0 || weekly.isExhausted) return false;
  if (!weekly.resetTimeEpochSeconds || weekly.resetTimeEpochSeconds <= 0) return false;
  if (fiveHour && (fiveHour.percentage ?? 0) <= thresholdPercent) return false;
  return true;
}

/**
 * 计算最终展示账号列表（过滤 + 多级排序）
 *
 * 排序分层（与 CMP 一致）：
 * 1. 活跃账号分层置顶（pinActive）；
 * 2. 接力策略相关分层（宿主账号 / 正在服务 / 池成员）；
 * 3. 字段排序（配额 / 重置时间 / 可用性 / 邮箱）。
 */
export function calculateDisplayAccounts(input: DisplayAccountsInput): AccountInfo[] {
  const {
    accounts,
    searchQuery,
    sortMode,
    direction,
    quotas,
    selectedTag,
    targetFamily,
    servingAccountIds = new Set<string>(),
    isRelayEnabled = false,
    strategy = null,
    boundAccountCounts = {},
    pinActive = false,
    currentlyActiveAccountIds = new Set<string>(),
    activeAccountStartTimes = {},
    candidateMinPercent = DEFAULT_CANDIDATE_MIN_PERCENT,
    poolAccountIds = new Set<string>(),
    topRelayAccounts = [],
    hostAccountId = null,
  } = input;

  // ---- 过滤 ----
  const query = searchQuery.trim().toLowerCase();
  let list = accounts.filter((acc) => {
    const email = (acc.profile?.email || '').toLowerCase();
    const name = (acc.profile?.name || '').toLowerCase();
    const note = (acc.custom_note || '').toLowerCase();
    const tags = (acc.tags || []).map((t) => t.toLowerCase());

    if (selectedTag && !tags.includes(selectedTag.toLowerCase())) return false;
    if (query === '') return true;
    return (
      email.includes(query) ||
      name.includes(query) ||
      note.includes(query) ||
      tags.some((t) => t.includes(query))
    );
  });

  const isClaudeTab = targetFamily === 'claude';
  const effectiveFamily = isClaudeTab
    ? 'claude'
    : sortMode === 'CLAUDE_PRIORITY'
      ? 'claude'
      : 'gemini';

  const values: Record<string, SortingQuota | null> = {};
  list.forEach((acc) => {
    values[acc.id] = sortingQuota(quotas[acc.id], sortMode, effectiveFamily);
  });

  const utilityFamily = isClaudeTab
    ? 'claude'
    : sortMode === 'CLAUDE_PRIORITY'
      ? 'claude'
      : sortMode === 'DEFAULT'
        ? 'gemini'
        : targetFamily;

  const usableForPriority: Record<string, boolean> = {};
  list.forEach((acc) => {
    usableForPriority[acc.id] = isEligibleForDisplayPriority(
      quotas[acc.id],
      utilityFamily,
      candidateMinPercent
    );
  });

  const isDefaultRoutingMode =
    isClaudeTab || sortMode === 'DEFAULT' || sortMode === 'CLAUDE_PRIORITY';

  const priorityScore = (acc: AccountInfo): number =>
    weeklyResetPriorityScore(quotas[acc.id], utilityFamily);

  // ---- 字段比较器 ----
  const fieldCompare = (a: AccountInfo, b: AccountInfo): number => {
    if (isDefaultRoutingMode) {
      const ua = usableForPriority[a.id] === true;
      const ub = usableForPriority[b.id] === true;
      if (!ua || !ub) return 0;
      // 周重置更早的合格账号排前（外层默认降序后体现）
      return priorityScore(b) - priorityScore(a);
    }
    if (
      sortMode === 'GEMINI_FIVE_HOUR_RESET_ASC' ||
      sortMode === 'GEMINI_WEEKLY_RESET_ASC'
    ) {
      const va = values[a.id]?.resetTimeEpochSeconds ?? Number.MAX_SAFE_INTEGER;
      const vb = values[b.id]?.resetTimeEpochSeconds ?? Number.MAX_SAFE_INTEGER;
      return va - vb;
    }
    if (
      sortMode === 'GEMINI_FIVE_HOUR_QUOTA_DESC' ||
      sortMode === 'GEMINI_WEEKLY_QUOTA_DESC'
    ) {
      const va = values[a.id]?.remainingFraction ?? -1;
      const vb = values[b.id]?.remainingFraction ?? -1;
      return va - vb;
    }
    if (sortMode === 'CLAUDE_AVAILABILITY') {
      const rank = (status?: string | null): number => {
        const st = normalizeAvailability(status);
        if (st === 'AVAILABLE') return 0;
        if (st === 'RATE_LIMITED') return 1;
        if (st === 'UNTESTED') return 2;
        return 3;
      };
      return rank(a.claude_status) - rank(b.claude_status);
    }
    return (a.profile?.email || '').toLowerCase() < (b.profile?.email || '').toLowerCase() ? -1 : 1;
  };

  const usesQuota = sortMode !== 'CLAUDE_AVAILABILITY' && sortMode !== 'EMAIL_ASC';

  const tierKey = (acc: AccountInfo): number => {
    // 1. 活跃账号分层置顶
    if (pinActive && currentlyActiveAccountIds.has(acc.id)) return 0;
    // 2. 接力策略相关分层
    if (isRelayEnabled) {
      if (strategy === 'FAILOVER_RELAY' || strategy === 'RESET_FIRST') {
        if (hostAccountId && acc.id === hostAccountId) return 1;
        if (servingAccountIds.has(acc.id)) return 2;
      } else if (strategy === 'STICKY_SESSION') {
        if (servingAccountIds.has(acc.id) && (boundAccountCounts[acc.id] ?? 0) > 0) return 1;
      } else if (strategy === 'ROUND_ROBIN') {
        if (servingAccountIds.has(acc.id) && poolAccountIds.has(acc.id)) return 1;
      }
    }
    return 9;
  };

  const unknownKey = (acc: AccountInfo): number => {
    if (!usesQuota) return 0;
    if (isDefaultRoutingMode) return usableForPriority[acc.id] === true ? 0 : 1;
    return values[acc.id] == null ? 1 : 0;
  };

  list = list.slice().sort((a, b) => {
    const ta = tierKey(a);
    const tb = tierKey(b);
    if (ta !== tb) return ta - tb;

    const ua = unknownKey(a);
    const ub = unknownKey(b);
    if (ua !== ub) return ua - ub;

    const cmp = fieldCompare(a, b);
    if (cmp !== 0) {
      return direction === 'ASC' ? cmp : -cmp;
    }
    return 0;
  });

  // 活跃账号组内按开始时间升序（更早开始者优先）
  if (pinActive && currentlyActiveAccountIds.size > 0) {
    list = list.slice().sort((a, b) => {
      const ta = tierKey(a);
      const tb = tierKey(b);
      if (ta !== tb) return ta - tb;
      if (ta === 0) {
        const sa = activeAccountStartTimes[a.id] ?? Number.MAX_SAFE_INTEGER;
        const sb = activeAccountStartTimes[b.id] ?? Number.MAX_SAFE_INTEGER;
        return sa - sb;
      }
      return 0;
    });
  }

  // 接力候选置顶（与 CMP 的 topRelayAccounts 顺序保持一致）
  if (isRelayEnabled && topRelayAccounts.length > 0) {
    const rankMap = new Map<string, number>();
    topRelayAccounts.forEach((acc, idx) => rankMap.set(acc.id, idx));
    list = list.slice().sort((a, b) => {
      const ra = rankMap.has(a.id) ? rankMap.get(a.id)! : Number.MAX_SAFE_INTEGER;
      const rb = rankMap.has(b.id) ? rankMap.get(b.id)! : Number.MAX_SAFE_INTEGER;
      if (ra !== rb) return ra - rb;
      return 0;
    });
  }

  return list;
}

// ============================================================================
// 9. 活跃服务账号状态解析（1:1 对齐 resolveActiveServingAccounts）
// ============================================================================

export interface ActiveServingAccountState {
  isGeminiActive: boolean;
  isClaudeActive: boolean;
  modelFamily: string;
}

export function resolveActiveServingAccounts(
  executionStates: Record<string, { status?: string; account_id?: string | null; model_family?: string | null }>,
  sessionServingAccounts: Record<string, string>
): Record<string, ActiveServingAccountState> {
  const grouped: Record<string, { modelFamily?: string | null }[]> = {};
  Object.values(executionStates).forEach((state) => {
    const status = String(state.status || '').toUpperCase();
    if (status !== 'WORKING' || !state.account_id) return;
    const key = state.account_id;
    if (!grouped[key]) grouped[key] = [];
    grouped[key].push({ modelFamily: state.model_family });
  });

  const result: Record<string, ActiveServingAccountState> = {};
  Object.entries(grouped).forEach(([accountId, states]) => {
    let gemini = false;
    let claude = false;
    for (const state of states) {
      const fam = (state.modelFamily || '').toLowerCase().trim();
      if (fam.includes('gemini')) gemini = true;
      if (fam.includes('claude')) claude = true;
    }
    if (!gemini || !claude) {
      Object.entries(sessionServingAccounts)
        .filter(([, accId]) => accId === accountId)
        .forEach(([key]) => {
          const family = key.split(':').pop()?.toLowerCase() || '';
          if (family.includes('gemini')) gemini = true;
          if (family.includes('claude')) claude = true;
        });
    }
    if (!gemini && !claude) gemini = true;

    const family =
      gemini && claude
        ? 'mixed'
        : claude && !gemini
          ? 'claude'
          : gemini && !claude
            ? 'gemini'
            : states
                .map((st) => (st.modelFamily || '').toLowerCase().trim())
                .find((f) => f !== '') || 'gemini';

    result[accountId] = { isGeminiActive: gemini, isClaudeActive: claude, modelFamily: family };
  });

  return result;
}

// ============================================================================
// 10. 卡片状态与动作（1:1 对齐 AccountCardState / AccountCardActions）
// ============================================================================

export type AccountOperation = 'REFRESH' | 'SWITCH';

export interface AccountOperationFeedback {
  id: number;
  message: string;
  kind?: 'SUCCESS' | 'WARNING' | 'ERROR' | null;
}

export interface AccountCardState {
  isRefreshing?: boolean;
  quotaRefreshFailed?: boolean;
  availabilityNowSeconds?: number;
  refreshFeedback?: AccountOperationFeedback | null;
  switchFeedback?: AccountOperationFeedback | null;
  isPrivacyMode?: boolean;
  isIdeActive?: boolean;
  isAppCliActive?: boolean;
  isAppActive?: boolean;
  isRelayServing?: boolean;
  isHostSuspended?: boolean;
  suspendedBadgeLabel?: string | null;
  suspendedTooltip?: string | null;
  strategy?: AccountPoolRelayStrategy | null;
  boundSessionCount?: number;
  boundSessions?: [string, string][];
  isInPool?: boolean;
  isActivelyServing?: boolean;
  servingModelFamily?: string | null;
  isGeminiActive?: boolean;
  isArgonActive?: boolean;
  isClaudeActive?: boolean;
  isSwitching?: boolean;
  isDebugMode?: boolean;
  isPinned?: boolean;
  modelTab: AccountModelTab;
}

export interface AccountCardActions {
  onSetActive: () => void;
  onRefresh: () => void;
  onCopyToken: () => void;
  onDelete: () => void;
  onTogglePin?: (() => void) | null;
  onCopyEmail?: () => void;
  onResetToHost?: (() => void) | null;
  onConfigureProxy?: (() => void) | null;
  onNavigateToSession?: ((sessionId: string) => void) | null;
  onManageTags?: (() => void) | null;
  onWake?: (() => void) | null;
  onScreenClaude?: (() => void) | null;
  onDebugAPI?: (() => void) | null;
}

/** 卡片状态派生：有效 Gemini / Claude 活跃与双模型服务判定 */
export function effectiveGeminiActive(state: AccountCardState): boolean {
  if (state.isGeminiActive !== undefined) return state.isGeminiActive;
  const isActivelyServing = state.isActivelyServing === true;
  const family = state.servingModelFamily;
  return isActivelyServing && state.isClaudeActive !== true &&
    (family == null || family === 'gemini' || family === 'mixed');
}

export function effectiveClaudeActive(state: AccountCardState): boolean {
  if (state.isClaudeActive !== undefined) return state.isClaudeActive;
  const isActivelyServing = state.isActivelyServing === true;
  const family = state.servingModelFamily;
  return isActivelyServing && state.isGeminiActive !== true &&
    ((family?.includes('claude') ?? false) || family === 'mixed');
}

export function isDualModelServing(state: AccountCardState): boolean {
  return (
    (effectiveGeminiActive(state) && effectiveClaudeActive(state)) ||
    (state.isActivelyServing === true && state.servingModelFamily === 'mixed')
  );
}

export function effectiveArgonActive(state: AccountCardState): boolean {
  if (state.isArgonActive !== undefined) return state.isArgonActive;
  return state.isActivelyServing === true && state.servingModelFamily === 'gemini-argon';
}

/** 同组并发只算一条，普通 Gemini 与 Argon 同时工作才显示双线。 */
export function accountMarqueeBeamCount(state: AccountCardState): 0 | 1 | 2 {
  if (state.isActivelyServing !== true) return 0;
  if (state.modelTab === 'CLAUDE') return effectiveClaudeActive(state) ? 1 : 0;
  return (Number(effectiveGeminiActive(state)) + Number(effectiveArgonActive(state))) as 0 | 1 | 2;
}

/** 判断账号在当前选中模型 Tab 视角下是否正在活跃服务 */
export function isServingInCurrentTab(state: AccountCardState): boolean {
  return accountMarqueeBeamCount(state) > 0;
}

// ============================================================================
// 11. 排序菜单文案（1:1 对齐 AccountsSortMenu.kt）
// ============================================================================

export function directionLabel(
  direction: AccountsSortDirection,
  s: Record<string, string>
): string {
  return direction === 'ASC' ? s.accountsDirectionAsc : s.accountsDirectionDesc;
}

export function sortFieldLabel(
  mode: AccountsSortMode,
  s: Record<string, string>
): string {
  switch (mode) {
    case 'DEFAULT':
      return s.accountsSortByDefault;
    case 'CLAUDE_PRIORITY':
      return s.accountsSortByClaudePriority;
    case 'GEMINI_FIVE_HOUR_QUOTA_DESC':
      return s.accountsGeminiWindowFieldQuotaFiveHour;
    case 'GEMINI_WEEKLY_QUOTA_DESC':
      return s.accountsGeminiWindowFieldQuotaWeekly;
    case 'GEMINI_FIVE_HOUR_RESET_ASC':
      return s.accountsGeminiWindowFieldResetFiveHour;
    case 'GEMINI_WEEKLY_RESET_ASC':
      return s.accountsGeminiWindowFieldResetWeekly;
    case 'CLAUDE_AVAILABILITY':
      return s.accountsSortByClaudeAvailability;
    case 'EMAIL_ASC':
      return s.accountsSortFieldEmail;
    default:
      return s.accountsSortByDefault;
  }
}

export function sortTabAwareFieldLabel(
  mode: AccountsSortMode,
  s: Record<string, string>
): string {
  switch (mode) {
    case 'DEFAULT':
    case 'CLAUDE_PRIORITY':
      return s.accountsSortRoutingOrder;
    case 'GEMINI_FIVE_HOUR_QUOTA_DESC':
      return s.accountsSortFiveHourQuota;
    case 'GEMINI_WEEKLY_QUOTA_DESC':
      return s.accountsSortWeeklyQuota;
    case 'GEMINI_FIVE_HOUR_RESET_ASC':
      return s.accountsSortFiveHourReset;
    case 'GEMINI_WEEKLY_RESET_ASC':
      return s.accountsSortWeeklyReset;
    case 'CLAUDE_AVAILABILITY':
      return s.accountsSortByClaudeAvailability;
    case 'EMAIL_ASC':
      return s.accountsSortFieldEmail;
    default:
      return s.accountsSortRoutingOrder;
  }
}

export function sortTabAwareChipLabel(
  mode: AccountsSortMode,
  direction: AccountsSortDirection,
  s: Record<string, string>
): string {
  const field = sortTabAwareFieldLabel(mode, s);
  const isDefaultOrder = mode === 'DEFAULT' || mode === 'CLAUDE_PRIORITY';
  if (isDefaultOrder && direction === SORT_MODE_DEFAULT_DIRECTION[mode]) return field;
  return `${field} · ${directionLabel(direction, s)}`;
}

/** 当前 Tab 是否存在非默认展示偏好 */
export function hasDisplayPreference(
  mode: AccountsSortMode,
  direction: AccountsSortDirection,
  modelTab: AccountModelTab
): boolean {
  if (modelTab === 'CLAUDE') {
    return mode !== 'CLAUDE_PRIORITY' || direction !== SORT_MODE_DEFAULT_DIRECTION.CLAUDE_PRIORITY;
  }
  return mode !== 'DEFAULT' || direction !== SORT_MODE_DEFAULT_DIRECTION.DEFAULT;
}
