import React, { useMemo, useState } from 'react';
import { Activity, Info, Layers } from 'lucide-react';
import { relayCandidateSelectionState } from '../screens/Accounts/dialogs/accountPoolRelayLogic';
import { familyQuotaBuckets, lowestQuota } from '../screens/Accounts/quotaBuckets';
import { resolveAccountTier, type ResolvedTier } from '../screens/Accounts/tierResolver';
import {
  calculatePoolQuotaSummaries,
  quotaColorVar,
  type PoolWindowQuota,
} from '../screens/Accounts/types';
import { buildTickerAttributions } from '../screens/Overview/tickerAttribution';
import { maskOverviewEmail, type TopologySession } from '../screens/Overview/types';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
  ActivityLog,
  AppConfig,
  ModelQuotaInfo,
} from '../types';
import { formatDuration, formatTokens } from '../utils/format';
import { readableModelName } from '../utils/modelDisplayName';
import {
  getTrayBentoCardStyle,
  resolvePoolStrategyDisplay,
  type TrayCopy,
  type TrayLanguage,
} from './trayTokens';

interface TrayDispatchViewProps {
  copy: TrayCopy;
  language: TrayLanguage;
  isDark: boolean;
  isPrivacy: boolean;
  relayEnabled: boolean;
  strategy: string;
  candidateMinPercent: number;
  excludedAccountIds: string[];
  hostActiveEmails: Record<string, string>;
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  activeSessions: TopologySession[];
  recentLogs: ActivityLog[];
  appConfig: AppConfig | null;
}

function normalizeExcludedSet(
  excludedIds: string[] | undefined,
  accounts: AccountInfo[]
): Set<string> {
  const byEmail = new Map(
    accounts.map((account) => [
      String(account.profile?.email || '').trim().toLowerCase(),
      account.id,
    ])
  );
  return new Set(
    (excludedIds || [])
      .map((raw) => String(raw || '').trim())
      .filter(Boolean)
      .map((id) => byEmail.get(id.toLowerCase()) || id)
  );
}

function formatSlotPercent(slot: ModelQuotaInfo): number {
  if (slot.isExhausted) return 0;
  if (typeof slot.remainingFraction === 'number' && Number.isFinite(slot.remainingFraction)) {
    const clamped = Math.max(0, Math.min(1, slot.remainingFraction));
    const pct = Math.round(clamped * 100);
    return pct === 0 && clamped > 0 ? 1 : pct;
  }
  if (typeof slot.percentage === 'number' && Number.isFinite(slot.percentage)) {
    return Math.round(Math.max(0, Math.min(100, slot.percentage)));
  }
  return 0;
}

function renderTierBadge(tier: ResolvedTier | null, isDark: boolean) {
  if (!tier) return null;
  if (tier === 'ULTRA') {
    return (
      <span
        className="px-1.5 py-[1px] rounded-full text-[10px] font-semibold leading-tight shrink-0 whitespace-nowrap"
        style={{
          background: 'color-mix(in srgb, #F59E0B 16%, transparent)',
          color: isDark ? '#FBBF24' : '#B45309',
        }}
      >
        Ultra
      </span>
    );
  }
  if (tier === 'PRO' || tier === 'ENTERPRISE') {
    return (
      <span
        className="px-1.5 py-[1px] rounded-full text-[10px] font-semibold leading-tight shrink-0 whitespace-nowrap"
        style={{
          background: 'color-mix(in srgb, var(--md-sys-color-primary) 14%, transparent)',
          color: 'var(--studio-text-accent)',
        }}
      >
        Pro
      </span>
    );
  }
  return (
    <span
      className="px-1.5 py-[1px] rounded-full text-[10px] font-medium leading-tight shrink-0 whitespace-nowrap"
      style={{
        background: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
        color: 'var(--studio-text-muted)',
      }}
    >
      Free
    </span>
  );
}

interface QuotaSummaryDisplay {
  text: string;
  tone: 'error' | 'warn' | 'muted' | 'normal';
}

function buildAccountQuotaDisplay(
  acc: AccountInfo,
  quotaSnap: AccountQuotaSnapshot | undefined,
  copy: TrayCopy
): QuotaSummaryDisplay {
  const isClaudeRep =
    acc.gemini_status === 'RESTRICTED' && acc.claude_status !== 'RESTRICTED';
  const repFamily = isClaudeRep ? 'claude' : 'gemini';

  if (
    acc.has_usable_credential === false ||
    String(acc.status || '').trim().toUpperCase() === 'EXPIRED'
  ) {
    return { text: copy.dispatch.credentialExpired, tone: 'error' };
  }

  const isForbidden = Boolean(
    quotaSnap?.isForbidden ||
      (quotaSnap as { is_forbidden?: boolean } | undefined)?.is_forbidden
  );
  if (isForbidden) {
    return { text: copy.dispatch.forbidden403, tone: 'error' };
  }

  if (!quotaSnap) {
    return { text: copy.dispatch.pendingFetch, tone: 'muted' };
  }

  const groups = quotaSnap.groups ?? [];
  const fiveHour = lowestQuota(familyQuotaBuckets(groups, repFamily, '5h'));
  const weekly = lowestQuota(familyQuotaBuckets(groups, repFamily, 'weekly'));

  const parts: string[] = [];
  let minPct = 100;
  if (fiveHour) {
    const pct = formatSlotPercent(fiveHour);
    minPct = Math.min(minPct, pct);
    parts.push(`${copy.dispatch.fiveHourPrefix} ${pct}%`);
  }
  if (weekly) {
    const pct = formatSlotPercent(weekly);
    minPct = Math.min(minPct, pct);
    parts.push(`${copy.dispatch.weeklyPrefix} ${pct}%`);
  }

  if (parts.length === 0) {
    return {
      text: quotaSnap.isError ? copy.dispatch.fetchError : '—',
      tone: quotaSnap.isError ? 'warn' : 'muted',
    };
  }

  return {
    text: parts.join(' · '),
    tone: minPct <= 5 ? 'error' : minPct <= 15 ? 'warn' : 'normal',
  };
}

function compactSourceLabel(source: string): string {
  const s = source.trim();
  if (/antigravity for vs code/i.test(s)) return 'VS Code';
  if (/antigravity ide/i.test(s)) return 'IDE';
  if (/antigravity cli/i.test(s)) return 'CLI';
  if (/antigravity app/i.test(s)) return 'App';
  return s;
}

/**
 * 压缩单行调度说明：去掉第 2 行已展示的账号后缀与翻译腔冗余词，让小卡片一行看全。
 */
function compactDispatchReason(reason: string, accountDisplay: string): string {
  if (!reason) return '';
  let text = reason.trim();
  if (accountDisplay && accountDisplay !== '--') {
    const escaped = accountDisplay.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    text = text
      .replace(new RegExp(`[，,]?\\s*分配给\\s*${escaped}$`, 'i'), '')
      .replace(new RegExp(`\\s*·\\s*账号\\s*${escaped}$`, 'i'), '')
      .replace(new RegExp(`\\s*·\\s*Account\\s*${escaped}$`, 'i'), '')
      .replace(new RegExp(`[：:]\\s*${escaped}$`, 'i'), '')
      .replace(new RegExp(`\\s+to\\s+${escaped}$`, 'i'), '');
  }
  return text
    .replace(/^按周额度刷新时间$/, '按周重置时间选号')
    .replace(/^优先使用客户端登录账号$/, '使用当前登录账号')
    .replace(/^沿用当前绑定的账号$/, '沿用会话绑定账号')
    .replace(/^已为当前会话绑定账号$/, '新绑定会话账号')
    .replace(/^主账号暂不可用，切至备用账号$/, '主号不可用，已切备用号')
    .replace(/^遇到错误自动重试，改用备用账号$/, '重试并改用备用号')
    .replace(/^按负载均衡$/, '按权重轮流分配');
}

function formatCompactPoolPercent(rawPercent: number): string {
  if (!Number.isFinite(rawPercent) || rawPercent <= 0) return '0%';
  const clamped = Math.min(100, rawPercent);
  const rounded = Math.round(clamped);
  return `${rounded === 0 ? 1 : rounded}%`;
}

const PoolWindowValue: React.FC<{
  label: string;
  quota: PoolWindowQuota | null;
}> = ({ label, quota }) => {
  const pct = quota?.overallPercentage ?? 0;
  return (
    <span className="inline-flex items-center gap-1 whitespace-nowrap">
      <span className="text-[10.5px] font-medium text-[var(--studio-text-muted)]">
        {label}
      </span>
      <span
        className="font-mono text-[11px] font-semibold tabular-nums"
        style={{
          color:
            quota != null
              ? quotaColorVar(pct)
              : 'color-mix(in srgb, var(--studio-text-muted) 55%, transparent)',
        }}
      >
        {quota != null ? formatCompactPoolPercent(pct) : '--'}
      </span>
    </span>
  );
};

export const TrayDispatchView: React.FC<TrayDispatchViewProps> = ({
  copy,
  language,
  isDark,
  isPrivacy,
  relayEnabled,
  strategy,
  candidateMinPercent,
  excludedAccountIds,
  hostActiveEmails,
  accounts,
  quotas,
  activeSessions,
  recentLogs,
  appConfig,
}) => {
  const [filterMode, setFilterMode] = useState<'all' | 'error'>('all');
  const [showStrategyNote, setShowStrategyNote] = useState<boolean>(false);
  const [expandedId, setExpandedId] = useState<string | null>(null);
  const bentoStyle = useMemo(() => getTrayBentoCardStyle(isDark), [isDark]);

  // 严格复用项目权威策略枚举与标签映射（大写 RESET_FIRST / FAILOVER_RELAY / STICKY_SESSION / ROUND_ROBIN）
  const strategyDisplay = useMemo(
    () => resolvePoolStrategyDisplay(strategy, language),
    [strategy, language]
  );

  const effectiveMinPercent =
    Number.isFinite(candidateMinPercent) && candidateMinPercent >= 1
      ? Math.round(candidateMinPercent)
      : 5;

  const excludedSet = useMemo(
    () => normalizeExcludedSet(excludedAccountIds, accounts),
    [excludedAccountIds, accounts]
  );

  // 100% 复用 AccountPoolDashboard 同源池成员计数与池平均剩余额度聚合
  const poolAccountCount = useMemo(
    () => relayCandidateSelectionState(accounts, quotas, excludedSet).selectedCount,
    [accounts, quotas, excludedSet]
  );

  const poolSummaries = useMemo(
    () => calculatePoolQuotaSummaries(accounts, quotas, excludedSet),
    [accounts, quotas, excludedSet]
  );

  const geminiPool = useMemo(
    () => poolSummaries.find((s) => s.family === 'gemini') ?? null,
    [poolSummaries]
  );
  const argonWeekly = useMemo(
    () => poolSummaries.find((s) => s.family === 'gemini-argon')?.weekly ?? null,
    [poolSummaries]
  );
  const claudePool = useMemo(
    () => poolSummaries.find((s) => s.family === 'claude') ?? null,
    [poolSummaries]
  );

  const maskEmailIfNeeded = (email: string): string =>
    isPrivacy ? maskOverviewEmail(email) : email;

  // 解析客户端当前真实登录的宿主账号（优先匹配真实宿主邮箱，兜底 is_active）
  const hostAccount = useMemo(() => {
    const preferredEmails = [
      hostActiveEmails.ide,
      hostActiveEmails.app,
      hostActiveEmails.vscode,
      hostActiveEmails.cli,
      hostActiveEmails.app_cli,
    ]
      .map((e) => String(e || '').trim().toLowerCase())
      .filter(Boolean);

    for (const email of preferredEmails) {
      const matched = accounts.find(
        (acc) => String(acc.profile?.email || '').trim().toLowerCase() === email
      );
      if (matched) return matched;
    }

    const explicit = accounts.find((acc) => acc.is_active);
    if (explicit) return explicit;
    return accounts.length === 1 ? accounts[0] : null;
  }, [accounts, hostActiveEmails]);

  const hostQuotaDisplay = useMemo(() => {
    if (!hostAccount) return null;
    return buildAccountQuotaDisplay(hostAccount, quotas[hostAccount.id], copy);
  }, [hostAccount, quotas, copy]);

  const hostTier = useMemo(() => {
    if (!hostAccount) return null;
    return resolveAccountTier(quotas[hostAccount.id]);
  }, [hostAccount, quotas]);

  // 复用 Overview 权威调度归因构建器（融合在途会话与最近已完成日志，按时间倒序）
  const allDispatches = useMemo(() => {
    const items = buildTickerAttributions(activeSessions, recentLogs, language, isPrivacy);
    return [...items].reverse().slice(0, 20);
  }, [activeSessions, recentLogs, language, isPrivacy]);

  const errorCount = useMemo(
    () => allDispatches.filter((d) => d.statusTone === 'error').length,
    [allDispatches]
  );

  const displayDispatches = useMemo(() => {
    if (filterMode === 'error') {
      return allDispatches.filter((d) => d.statusTone === 'error');
    }
    return allDispatches;
  }, [allDispatches, filterMode]);

  const hostQuotaColorStyle: React.CSSProperties =
    hostQuotaDisplay?.tone === 'error'
      ? { color: 'var(--md-sys-color-error)' }
      : hostQuotaDisplay?.tone === 'warn'
        ? { color: isDark ? '#FBBF24' : '#B45309' }
        : hostQuotaDisplay?.tone === 'muted'
          ? { color: 'var(--studio-text-muted)' }
          : { color: 'var(--studio-text-secondary)' };

  const hasPoolQuotaData = Boolean(
    geminiPool?.fiveHour ||
      geminiPool?.effectiveCapacity ||
      geminiPool?.weekly ||
      argonWeekly ||
      claudePool?.fiveHour ||
      claudePool?.effectiveCapacity ||
      claudePool?.weekly
  );

  return (
    <div className="px-3.5 flex-1 min-h-0 flex flex-col gap-2 pb-2">
      {/* 1. 只读：账号池调度状态微仪表（高密度单层 Bento） */}
      <div className="rounded-[13px] px-3 py-2 shrink-0 space-y-1.5 transition-colors" style={bentoStyle}>
        {/* 第 1 行：元信息条 */}
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-1.5 min-w-0">
            <Layers
              size={12.5}
              strokeWidth={2}
              style={{ color: 'var(--md-sys-color-primary)' }}
              className="shrink-0 opacity-85"
            />
            <span className="text-[12px] font-semibold text-[var(--studio-text-primary)] whitespace-nowrap">
              {copy.dispatch.schedulingTitle}
            </span>
            {relayEnabled && (
              <span className="text-[11px] font-medium text-[var(--studio-text-muted)] tabular-nums whitespace-nowrap">
                · {copy.dispatch.poolCountLabel(poolAccountCount)}
              </span>
            )}
          </div>

          <div className="flex items-center gap-1.5 shrink-0">
            {relayEnabled ? (
              <>
                <span
                  className="px-1.5 py-0.5 rounded-md text-[10px] font-medium tabular-nums whitespace-nowrap"
                  style={{
                    background:
                      'color-mix(in srgb, var(--md-sys-color-surface-container-highest) 60%, transparent)',
                    border:
                      '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
                    color: 'var(--studio-text-secondary)',
                  }}
                >
                  {copy.dispatch.thresholdBadge(effectiveMinPercent)}
                </span>
                <button
                  type="button"
                  title={`${strategyDisplay.summary}（${copy.dispatch.strategyNoteToggle}）`}
                  onClick={() => setShowStrategyNote((v) => !v)}
                  className="inline-flex items-center gap-0.5 px-2 py-0.5 rounded-full text-[10.5px] font-semibold whitespace-nowrap cursor-pointer transition-colors"
                  style={{
                    background:
                      'color-mix(in srgb, var(--md-sys-color-primary) 14%, transparent)',
                    color: 'var(--studio-text-accent)',
                  }}
                >
                  <span>{strategyDisplay.label}</span>
                  <Info size={11} strokeWidth={2} className="opacity-70" />
                </button>
              </>
            ) : (
              <span
                className="px-2 py-0.5 rounded-full text-[10.5px] font-medium whitespace-nowrap"
                style={{
                  background:
                    'color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
                  color: 'var(--studio-text-muted)',
                }}
              >
                {copy.dispatch.disabledBadge}
              </span>
            )}
          </div>
        </div>

        {/* 开启调度时展示各模型池平均余量；关闭调度或无池数据时展示宿主登录账号 */}
        {relayEnabled && hasPoolQuotaData ? (
          <div className="space-y-1 pt-0.5">
            {/* Gemini (+ Argon) 行 */}
            {(geminiPool || argonWeekly) && (
              <div className="flex items-center justify-between gap-2 min-w-0 text-[11px]">
                <span className="inline-flex items-center gap-1.5 shrink-0 font-medium text-[var(--studio-text-primary)]">
                  <span
                    className="w-1.5 h-1.5 rounded-full shrink-0"
                    style={{ backgroundColor: 'var(--studio-brand-gemini, #4338CA)' }}
                  />
                  <span>Gemini</span>
                </span>
                <div className="flex items-center gap-2.5 shrink-0">
                  <PoolWindowValue
                    label={copy.dispatch.fiveHourPrefix}
                    quota={geminiPool?.fiveHour ?? geminiPool?.effectiveCapacity ?? null}
                  />
                  <PoolWindowValue
                    label={copy.dispatch.weeklyPrefix}
                    quota={geminiPool?.weekly ?? null}
                  />
                  {argonWeekly && (
                    <PoolWindowValue
                      label={copy.dispatch.argonPrefix}
                      quota={argonWeekly}
                    />
                  )}
                </div>
              </div>
            )}

            {/* Claude 行 */}
            {claudePool && (
              <div
                className={`flex items-center justify-between gap-2 min-w-0 text-[11px] ${
                  geminiPool || argonWeekly
                    ? 'pt-0.5 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_30%,transparent)]'
                    : ''
                }`}
              >
                <span className="inline-flex items-center gap-1.5 shrink-0 font-medium text-[var(--studio-text-primary)]">
                  <span
                    className="w-1.5 h-1.5 rounded-full shrink-0"
                    style={{ backgroundColor: 'var(--studio-brand-claude, #C2410C)' }}
                  />
                  <span>Claude</span>
                </span>
                <div className="flex items-center gap-2.5 shrink-0">
                  <PoolWindowValue
                    label={copy.dispatch.fiveHourPrefix}
                    quota={claudePool.fiveHour ?? claudePool.effectiveCapacity ?? null}
                  />
                  <PoolWindowValue
                    label={copy.dispatch.weeklyPrefix}
                    quota={claudePool.weekly ?? null}
                  />
                </div>
              </div>
            )}
          </div>
        ) : (
          <div className="flex items-center justify-between gap-1.5 pt-0.5">
            <div className="flex items-center gap-1.5 min-w-0">
              <span
                className="w-1.5 h-1.5 rounded-full shrink-0"
                style={{
                  backgroundColor: hostAccount
                    ? 'var(--md-sys-color-primary)'
                    : 'var(--studio-text-muted)',
                }}
              />
              <span className="text-[11.5px] font-semibold text-[var(--studio-text-primary)] truncate">
                {hostAccount
                  ? maskEmailIfNeeded(hostAccount.profile?.email || hostAccount.id)
                  : copy.dispatch.noHostAccount}
              </span>
              {renderTierBadge(hostTier, isDark)}
            </div>

            {hostQuotaDisplay && (
              <span
                className="text-[10.5px] font-medium tabular-nums whitespace-nowrap shrink-0"
                style={hostQuotaColorStyle}
              >
                {hostQuotaDisplay.text}
              </span>
            )}
          </div>
        )}

        {/* 仅在用户主动点击或悬停时展开当前策略标准说明 */}
        {showStrategyNote && (
          <div
            className="text-[10.5px] leading-relaxed text-[var(--studio-text-muted)] pt-1 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_30%,transparent)]"
          >
            {relayEnabled ? strategyDisplay.summary : copy.dispatch.disabledSummary}
          </div>
        )}
      </div>

      {/* 2. 最近调度记录列表工具栏（去外框嵌套，通栏展示） */}
      <div className="flex items-center justify-between gap-2 shrink-0 pt-0.5">
        <div className="flex items-center gap-1.5 min-w-0">
          <Activity
            size={13}
            strokeWidth={2.1}
            style={{ color: 'var(--md-sys-color-primary)' }}
            className="shrink-0"
          />
          <span className="text-[12px] font-semibold text-[var(--studio-text-primary)] whitespace-nowrap">
            {copy.dispatch.recentLogsTitle}
          </span>
        </div>

          {/* 只读视图筛选胶囊（全部 / 异常） */}
          <div
            className="inline-flex items-center gap-0.5 p-0.5 rounded-lg"
            style={{
              background:
                'color-mix(in srgb, var(--md-sys-color-surface-container-highest) 55%, transparent)',
              border:
                '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
            }}
          >
            <button
              type="button"
              onClick={() => setFilterMode('all')}
              className={`px-2 py-0.5 rounded-[6px] text-[10.5px] font-medium tabular-nums transition-colors cursor-pointer ${
                filterMode === 'all'
                  ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] font-semibold shadow-2xs'
                  : 'text-[var(--studio-text-muted)] hover:text-[var(--studio-text-secondary)]'
              }`}
            >
              {copy.dispatch.filterAll(allDispatches.length)}
            </button>
            <button
              type="button"
              onClick={() => setFilterMode(filterMode === 'error' ? 'all' : 'error')}
              className={`px-2 py-0.5 rounded-[6px] text-[10.5px] font-medium tabular-nums transition-colors cursor-pointer ${
                filterMode === 'error'
                  ? 'bg-[color-mix(in_srgb,var(--md-sys-color-error)_16%,var(--md-sys-color-surface))] text-[var(--md-sys-color-error)] font-semibold shadow-2xs'
                  : errorCount > 0
                    ? 'text-[var(--md-sys-color-error)] hover:opacity-85'
                    : 'text-[var(--studio-text-muted)] hover:text-[var(--studio-text-secondary)]'
              }`}
            >
              {copy.dispatch.filterErrors(errorCount)}
            </button>
          </div>
      </div>

      {/* 3. 最近调度记录滚动流（空间扩大 48%，单条卡片支持点击原地展开） */}
      {displayDispatches.length === 0 ? (
        <div className="flex-1 min-h-0 flex items-center justify-center text-center px-4 rounded-[13px]" style={bentoStyle}>
          <span className="text-[11.5px] text-[var(--studio-text-muted)] leading-relaxed">
            {filterMode === 'error'
              ? copy.dispatch.emptyErrorLogs
              : copy.dispatch.emptyLogs}
          </span>
        </div>
      ) : (
        <div className="flex-1 min-h-0 overflow-y-auto space-y-1.5 pr-0.5 select-text">
          {displayDispatches.map((dispatch) => {
            const isExpanded = expandedId === dispatch.id;
            const accountDisplay = dispatch.official
              ? dispatch.account
              : dispatch.provider || '--';
            const modelDisplay = readableModelName(
              dispatch.requestedModel || dispatch.runtimeModel,
              dispatch.official && dispatch.requestedModel
                ? dispatch.requestedModel
                : dispatch.displayModel,
              appConfig
            );
            const rowUpstreamModel = (
              dispatch.responseModel ||
              dispatch.upstreamModel ||
              ''
            )
              .replace(/^models\//i, '')
              .trim();
            const isUpstreamDifferent = Boolean(
              rowUpstreamModel &&
                rowUpstreamModel.toLowerCase() !==
                  modelDisplay.replace(/^models\//i, '').toLowerCase()
            );
            const hasDifferentHost = Boolean(
              dispatch.hostAccount &&
                dispatch.account &&
                dispatch.hostAccount !== dispatch.account
            );

            const rawStrategyText = dispatch.official
              ? dispatch.strategyLabel
              : copy.dispatch.thirdPartyService;
            const showStrategyBadge = Boolean(
              rawStrategyText &&
                rawStrategyText !== copy.dispatch.strategyUnrecorded &&
                rawStrategyText !== '策略未记录' &&
                rawStrategyText !== 'Strategy not recorded'
            );

            const dotColor = dispatch.isPending
              ? 'var(--md-sys-color-primary)'
              : dispatch.statusTone === 'error'
                ? 'var(--md-sys-color-error)'
                : dispatch.statusTone === 'success'
                  ? '#10B981'
                  : 'var(--studio-text-muted)';

            const baseReason = compactDispatchReason(dispatch.reason, accountDisplay);
            const reqPrefix = copy.isEn ? `Req ${modelDisplay}` : `请求 ${modelDisplay}`;
            const conciseReason = isUpstreamDifferent
              ? `${reqPrefix}${baseReason ? ` · ${baseReason}` : ''}`
              : baseReason;

            // 当存在模型别名改写、跨账号切换、报错或非平凡故障重试时，默认展示第 3 行提示
            const hasSpecialEvent = Boolean(
              isUpstreamDifferent ||
                hasDifferentHost ||
                dispatch.statusTone === 'error' ||
                /切至备用|重试|保底|冷却|恢复/i.test(dispatch.reason)
            );

            return (
              <div
                key={dispatch.id}
                onClick={() => setExpandedId(isExpanded ? null : dispatch.id)}
                className="rounded-[10px] px-2.5 py-1.5 transition-all cursor-pointer group"
                style={{
                  background: dispatch.isPending
                    ? 'color-mix(in srgb, var(--md-sys-color-primary) 9%, var(--md-sys-color-surface))'
                    : isDark
                      ? 'color-mix(in srgb, var(--md-sys-color-surface-container-highest) 55%, transparent)'
                      : 'color-mix(in srgb, var(--md-sys-color-surface) 84%, transparent)',
                  border: isExpanded
                    ? '1px solid color-mix(in srgb, var(--md-sys-color-primary) 55%, transparent)'
                    : dispatch.isPending
                      ? '1px solid color-mix(in srgb, var(--md-sys-color-primary) 32%, transparent)'
                      : dispatch.statusTone === 'error'
                        ? '1px solid color-mix(in srgb, var(--md-sys-color-error) 28%, transparent)'
                        : '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 38%, transparent)',
                }}
              >
                {/* 第 1 行：状态点 + 模型名 (+ 子代理) | 耗时/状态 + 时间 */}
                <div className="flex items-center justify-between gap-2 min-w-0">
                  <div className="flex items-center gap-1.5 min-w-0">
                    <span
                      className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                        dispatch.isPending ? 'animate-pulse' : ''
                      }`}
                      style={{ backgroundColor: dotColor }}
                    />
                    <span
                      className={`font-mono text-[12px] font-semibold truncate ${
                        isUpstreamDifferent
                          ? 'text-[var(--studio-text-accent)]'
                          : 'text-[var(--studio-text-primary)]'
                      }`}
                    >
                      {isUpstreamDifferent ? rowUpstreamModel : modelDisplay}
                    </span>
                    {dispatch.isSubagent && (
                      <span
                        className="px-1.5 py-[0.5px] rounded text-[9.5px] font-semibold shrink-0 whitespace-nowrap"
                        style={{
                          background:
                            'color-mix(in srgb, var(--md-sys-color-secondary) 14%, transparent)',
                          color: 'var(--md-sys-color-secondary)',
                        }}
                      >
                        {copy.dispatch.subagentBadge}
                      </span>
                    )}
                  </div>

                  <div className="flex items-center gap-1.5 shrink-0 font-mono text-[11px] tabular-nums">
                    {dispatch.isPending ? (
                      <span
                        className="font-semibold"
                        style={{ color: 'var(--studio-text-accent)' }}
                      >
                        {copy.dispatch.inFlightStatus}
                      </span>
                    ) : dispatch.statusTone === 'error' ? (
                      <span
                        className="font-semibold"
                        style={{ color: 'var(--md-sys-color-error)' }}
                      >
                        {dispatch.statusText} · {formatDuration(dispatch.durationMs)}
                      </span>
                    ) : (
                      <span className="font-semibold text-[var(--studio-text-primary)]">
                        {formatDuration(dispatch.durationMs)}
                      </span>
                    )}
                    <span className="text-[10.5px] text-[var(--studio-text-muted)]">
                      {dispatch.timeStr}
                    </span>
                  </div>
                </div>

                {/* 第 2 行：来源工具 + 策略胶囊 + 调度账号 | Token 与缓存命中 */}
                <div className="flex items-center justify-between gap-2 text-[11px] min-w-0 mt-0.5">
                  <div className="flex items-center gap-1.5 min-w-0">
                    <span
                      className="px-1.5 py-[0.5px] rounded text-[10px] font-medium shrink-0 whitespace-nowrap"
                      style={{
                        background:
                          'color-mix(in srgb, var(--md-sys-color-surface-variant) 70%, transparent)',
                        color: 'var(--studio-text-secondary)',
                      }}
                    >
                      {compactSourceLabel(dispatch.source)}
                    </span>

                    {showStrategyBadge && (
                      <span
                        className="px-1.5 py-[0.5px] rounded text-[9.5px] font-semibold shrink-0 whitespace-nowrap"
                        style={{
                          background:
                            'color-mix(in srgb, var(--md-sys-color-primary) 13%, transparent)',
                          color: 'var(--studio-text-accent)',
                        }}
                      >
                        {rawStrategyText}
                      </span>
                    )}

                    <span className="text-[11px] font-medium text-[var(--studio-text-secondary)] truncate">
                      {accountDisplay}
                    </span>
                  </div>

                  {((dispatch.contextTokens != null && dispatch.contextTokens > 0) ||
                    (dispatch.totalTokens != null && dispatch.totalTokens > 0)) && (
                    <div className="flex items-center gap-1 shrink-0 font-mono text-[10.5px] tabular-nums whitespace-nowrap">
                      <span className="text-[var(--studio-text-secondary)] font-medium">
                        {dispatch.contextTokens != null && dispatch.contextTokens > 0
                          ? `Ctx ${formatTokens(dispatch.contextTokens)}`
                          : formatTokens(dispatch.totalTokens!)}
                      </span>
                      {dispatch.tokensPerSecond != null && dispatch.tokensPerSecond > 0 && (
                        <span className="text-[var(--studio-text-secondary)]">
                          · {Math.round(dispatch.tokensPerSecond)} tok/s
                        </span>
                      )}
                      {dispatch.cacheHitPercent != null && dispatch.cacheHitPercent > 0 && (
                        <span
                          className="font-semibold"
                          style={{ color: 'var(--md-sys-color-tertiary, #0D9488)' }}
                        >
                          · {copy.dispatch.cacheBadge(Math.round(dispatch.cacheHitPercent))}
                        </span>
                      )}
                    </div>
                  )}
                </div>

                {/* 第 3 行：非平凡事件/改写/切号/异常时在折叠态简要提示 */}
                {!isExpanded && hasSpecialEvent && conciseReason && (
                  <div className="text-[10.5px] leading-tight text-[var(--studio-text-muted)] truncate mt-1">
                    {conciseReason}
                  </div>
                )}

                {/* 展开详情抽屉（点击原地展开全量决策信息） */}
                {isExpanded && (
                  <div
                    className="mt-1.5 pt-1.5 border-t space-y-1 text-[10.5px] leading-tight select-text"
                    style={{
                      borderColor:
                        'color-mix(in srgb, var(--md-sys-color-outline-variant) 35%, transparent)',
                    }}
                  >
                    {/* 宿主与调度全路径 */}
                    {dispatch.hostAccount && (
                      <div className="flex items-center gap-1.5 truncate">
                        <span className="text-[var(--studio-text-muted)] shrink-0">
                          {copy.dispatch.detailHost}:
                        </span>
                        <span className="text-[var(--studio-text-secondary)] font-mono truncate">
                          {dispatch.hostAccount}
                        </span>
                        {hasDifferentHost && (
                          <>
                            <span className="text-[var(--studio-text-muted)] shrink-0">➔</span>
                            <span className="text-[var(--studio-text-accent)] font-mono font-medium truncate">
                              {dispatch.account}
                            </span>
                          </>
                        )}
                      </div>
                    )}

                    {/* 模型映射全路径 */}
                    {isUpstreamDifferent && (
                      <div className="flex items-center gap-1.5 truncate">
                        <span className="text-[var(--studio-text-muted)] shrink-0">
                          {copy.dispatch.detailRequested}:
                        </span>
                        <span className="text-[var(--studio-text-secondary)] font-mono truncate">
                          {dispatch.requestedModel || modelDisplay}
                        </span>
                        <span className="text-[var(--studio-text-muted)] shrink-0">➔</span>
                        <span className="text-[var(--studio-text-accent)] font-mono font-medium truncate">
                          {rowUpstreamModel}
                        </span>
                      </div>
                    )}

                    {/* 决策全量说明 */}
                    {dispatch.reason && (
                      <div className="text-[var(--studio-text-primary)]">
                        {dispatch.reason}
                        {dispatch.reasonDetail && (
                          <span className="text-[var(--studio-text-muted)] ml-1">
                            ({dispatch.reasonDetail})
                          </span>
                        )}
                      </div>
                    )}

                    {/* 上下文与生成速率指标明细 */}
                    {((dispatch.contextTokens != null && dispatch.contextTokens > 0) ||
                      (dispatch.outputTokens != null && dispatch.outputTokens > 0) ||
                      (dispatch.firstTokenMs != null && dispatch.firstTokenMs > 0) ||
                      (dispatch.tokensPerSecond != null && dispatch.tokensPerSecond > 0)) && (
                      <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 font-mono text-[10px] tabular-nums text-[var(--studio-text-secondary)]">
                        {dispatch.contextTokens != null && dispatch.contextTokens > 0 && (
                          <span>Ctx {formatTokens(dispatch.contextTokens)}</span>
                        )}
                        {dispatch.outputTokens != null && dispatch.outputTokens > 0 && (
                          <span>Out {formatTokens(dispatch.outputTokens)}</span>
                        )}
                        {dispatch.totalTokens != null && dispatch.totalTokens > 0 && (
                          <span>Total {formatTokens(dispatch.totalTokens)}</span>
                        )}
                        {dispatch.firstTokenMs != null && dispatch.firstTokenMs > 0 && (
                          <span>TTFT {formatDuration(dispatch.firstTokenMs)}</span>
                        )}
                        {dispatch.tokensPerSecond != null && dispatch.tokensPerSecond > 0 && (
                          <span>{Math.round(dispatch.tokensPerSecond)} tok/s</span>
                        )}
                      </div>
                    )}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
