/**
 * Accounts 页面类型、枚举与纯函数计算层
 *
 * - `screens/AccountsViewTypes.kt`        —— 枚举与判定纯函数
 * - `presentation/PoolQuotaAggregator.kt`  —— 池配额聚合
 * - `components/AccountAnomalyDiagnosticMapper.kt` —— 异常诊断
 * - `utils/TimeFormatters.kt`              —— 时间格式化
 * - `presentation/ModelQuotaUiExt.kt`      —— 配额倒计时文案
 * - `components/AccountCardUiModel.kt`     —— 卡片 UI 模型
 */
import type { AccountProxyConfig, QuotaRefreshState } from '../../types/ipc';
export type { AccountProxyConfig };
import type { SchedulingGroup } from './modelCapabilities.ts';
import { ACCOUNT_POOL_STRATEGIES } from '../../utils/accountPoolStrategy.ts';
export type { AccountPoolRelayStrategy, ModelDispatchBaseStrategy } from '../../utils/accountPoolStrategy.ts';
import type { AccountPoolRelayStrategy, ModelDispatchBaseStrategy } from '../../utils/accountPoolStrategy.ts';
import { isQuotaTrulyFull } from '../../utils/quotaFormat.ts';
export {
  clampQuotaPercent2,
  formatQuotaPercent,
  isQuotaTrulyExhausted,
  isQuotaTrulyFull,
  isValidQuotaItem,
  resolveQuotaPercent,
  resolveRawQuotaPercent,
} from '../../utils/quotaFormat.ts';
import { isPaidTier } from './tierResolver.ts';
export { isPaidTier, resolveAccountTier } from './tierResolver.ts';
export type { ResolvedTier, TierEvidence } from './tierResolver.ts';
export * from './poolQuotaAggregator.ts';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
  ModelQuotaInfo,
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

export function modelTabFamilyKey(tab: AccountModelTab): 'gemini' | 'claude' {
  return tab === 'GEMINI' ? 'gemini' : 'claude';
}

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
export type AccountServingStrategy = AccountPoolRelayStrategy | 'MODEL_DISPATCH';

export interface AccountPoolRelayConfig {
  enabled: boolean;
  /** 模型优先账号独立开关（优先级高于 4 选 1 调度策略） */
  model_dispatch_enabled: boolean;
  strategy: AccountPoolRelayStrategy;
  excluded_account_ids: string[];
  candidate_min_percent: number;
  rate_limit_cooldown_seconds: number;
  /** @deprecated 历史兼容字段，配置保存与读取已统一由 model_dispatch_enabled + strategy 承载 */
  model_dispatch_fallback_strategy?: ModelDispatchBaseStrategy | string;
  /** 优先账号不可用或限流时，是否借用池内其他账号兜底（默认开启） */
  model_priority_fallback?: boolean;
  /** 按逻辑模型系列（如 claude-opus-4-6）配置优先使用的账号 ID 列表 */
  model_preferred_accounts?: Record<string, string[]>;
}

export const DEFAULT_CANDIDATE_MIN_PERCENT = 5;
export const PRESET_CANDIDATE_MIN_PERCENTS = [1, 3, 5, 10, 15, 20];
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
  has_usable_credential: boolean;
  lastErrorMessage?: string | null;
  proChannelTier: AccountProChannelTier;
  isPinned?: boolean;
}

export { maskEmail } from '../../utils/privacy.ts';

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
    if (isPaidTier(tier)) return 'COMMERCIAL_PAID';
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
    has_usable_credential: account.has_usable_credential === true,
    lastErrorMessage: account.last_error_message,
    proChannelTier,
    isPinned: account.is_pinned,
  };
}

/** 代理配置是否有效（1:1 对齐 AccountProxyConfig.isValid） */
export function isProxyValid(proxy?: AccountProxyConfig | null): boolean {
  return !!proxy && proxy.enabled === true && !!proxy.host && proxy.port > 0;
}

// 配额快照派生与分桶纯函数见 `./poolQuotaAggregator.ts`（通过顶部 `export *` 保持兼容导出）。

// ============================================================================
// 4. 账号视图角标与统计（1:1 对齐 AccountsViewTypes.kt）
// ============================================================================

/**
 * 判定账号是否具备 Claude 模型使用资格（1:1 对齐 isClaudeEligibleAccount）
 *
 * 快照权威排他原则：
 * 1. claudeStatus 明确 RESTRICTED → 直接判定无资格；
 * 2. 已有快照（非网络错误态）→ 快照为运行时权威数据，必须实际包含 Claude 模型或配额组；
 *    若快照中完全不包含 Claude 模型（如官方取消 Claude 下发），即使是商业付费账号也无资格；
 * 3. 无快照（冷启动离线态）→ 静态推测：PRO 且未携带 "jio" 标签。
 */
export function isClaudeEligibleAccount(
  account: AccountInfo,
  snapshot?: AccountQuotaSnapshot | null
): boolean {
  if (normalizeAvailability(account.claude_status) === 'RESTRICTED') return false;

  if (snapshot && !snapshot.isError) {
    const groups = snapshot.groups || [];
    const models = snapshot.models || [];
    const hasClaude =
      groups.some((g) => (g.family || '').toLowerCase() === 'claude') ||
      models.some((m) => {
        const fam = (m.family || '').toLowerCase();
        const id = (m.id || '').toLowerCase();
        return fam === 'claude' || id.includes('claude');
      });
    return hasClaude;
  }

  const tier = normalizeTier(account.profile?.tier);
  const tags = account.tags || [];
  return isPaidTier(tier) && !tags.some((t) => t.toLowerCase() === 'jio');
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
  const full = isQuotaTrulyFull(item);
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

// 异常诊断与池配额聚合纯逻辑已拆出至 `./poolQuotaAggregator.ts`（通过顶部 `export *` 保持兼容导出）。

// ============================================================================
// 10. 卡片状态与动作（1:1 对齐 AccountCardState / AccountCardActions）
// ============================================================================

export interface AccountOperationFeedback {
  id: number;
  message: string;
  kind?: 'SUCCESS' | 'WARNING' | 'ERROR' | null;
}

export interface AccountCardState {
  isRefreshing?: boolean;
  quotaRefreshState?: QuotaRefreshState;
  quotaRefreshFailed?: boolean;
  availabilityNowSeconds?: number;
  refreshFeedback?: AccountOperationFeedback | null;
  switchFeedback?: AccountOperationFeedback | null;
  isPrivacyMode?: boolean;
  isIdeActive?: boolean;
  isAppCliActive?: boolean;
  isAppActive?: boolean;
  activeSessions?: Record<string, unknown>[];
  relayByGroup?: Partial<Record<SchedulingGroup, {
    isServing: boolean;
    servingStrategies?: AccountServingStrategy[];
    suspendedBadgeLabel?: string;
    suspendedTooltip?: string;
  }>>;
  strategy?: AccountServingStrategy | null;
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
  preferredModels?: string[];
  modelTab: AccountModelTab;
}

export interface AccountCardActions {
  onSetActive: () => void;
  onRefresh: () => void;
  onCopyToken: () => void;
  onDelete: () => void;
  onTogglePin?: (() => void) | null;
  onCopyEmail?: () => void;
  onConfigureProxy?: (() => void) | null;
  onConfigureModelDispatch?: (() => void) | null;
  onNavigateToSession?: ((sessionId: string) => void) | null;
  onManageTags?: (() => void) | null;
  onWake?: (() => void) | null;
  onScreenClaude?: (() => void) | null;
  onDebugAPI?: (() => void) | null;
  onReauth?: (() => void) | null;
  onOpenExternalUrl?: ((url: string) => void) | null;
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
