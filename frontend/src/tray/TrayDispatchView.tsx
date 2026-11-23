import React, { useMemo, useState } from 'react';
import { Activity, Info, Layers } from 'lucide-react';
import { relayCandidateSelectionState } from '../domain/quota/accountPoolRelayLogic';
import { resolveAccountTier } from '../domain/quota/tierResolver';
import { calculatePoolQuotaSummaries } from '../domain/quota/types';
import { buildTickerAttributions } from '../domain/topology/tickerAttribution';
import { maskOverviewEmail, type TopologySession } from '../domain/topology/types';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
  ActivityLog,
  AppConfig,
} from '../types';
import {
  getTrayBentoCardStyle,
  getTrayLedgerContainerStyle,
  resolvePoolStrategyDisplay,
  type TrayCopy,
  type TrayLanguage,
} from './trayTokens';
import {
  buildAccountQuotaDisplay,
  normalizeExcludedSet,
  PoolWindowValue,
  renderTierBadge,
  TrayDispatchRowItem,
} from './trayDispatchHelpers';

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

function usePoolQuota({ accounts, quotas, excludedAccountIds }: TrayDispatchViewProps) {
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
  const hasPoolQuotaData = Boolean(
    geminiPool?.fiveHour ||
      geminiPool?.effectiveCapacity ||
      geminiPool?.weekly ||
      argonWeekly ||
      claudePool?.fiveHour ||
      claudePool?.effectiveCapacity ||
      claudePool?.weekly
  );
  return { poolAccountCount, geminiPool, argonWeekly, claudePool, hasPoolQuotaData };
}

function PoolQuotaRows({ copy, geminiPool, argonWeekly, claudePool }: ReturnType<typeof usePoolQuota> & { copy: TrayCopy }) {
  return (
    <div className="space-y-1 pt-0.5">
      {/* Gemini (+ Argon) 行 */}
      {(geminiPool || argonWeekly) && (
        <div className="flex items-center justify-between gap-2 min-w-0 text-[11.5px]">
          <span className="inline-flex items-center gap-1.5 shrink-0 font-semibold text-[var(--studio-text-primary)]">
            <span
              className="w-1.5 h-1.5 rounded-full shrink-0"
              style={{ backgroundColor: 'var(--studio-brand-gemini, #4338CA)' }}
            />
            <span>Gemini</span>
          </span>
          <div className="flex items-center gap-3 shrink-0">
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
          className={`flex items-center justify-between gap-2 min-w-0 text-[11.5px] ${
            geminiPool || argonWeekly
              ? 'pt-1 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_32%,transparent)]'
              : ''
          }`}
        >
          <span className="inline-flex items-center gap-1.5 shrink-0 font-semibold text-[var(--studio-text-primary)]">
            <span
              className="w-1.5 h-1.5 rounded-full shrink-0"
              style={{ backgroundColor: 'var(--studio-brand-claude, #C2410C)' }}
            />
            <span>Claude</span>
          </span>
          <div className="flex items-center gap-3 shrink-0">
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
  );
}

function HostQuotaRow({ copy, isDark, isPrivacy, accounts, quotas, hostActiveEmails }: TrayDispatchViewProps) {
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
  const hostQuotaColorStyle: React.CSSProperties =
    hostQuotaDisplay?.tone === 'error'
      ? { color: 'var(--studio-text-error)' }
      : hostQuotaDisplay?.tone === 'warn'
        ? { color: 'var(--studio-text-warning)' }
        : hostQuotaDisplay?.tone === 'muted'
          ? { color: 'var(--studio-text-muted)' }
          : { color: 'var(--studio-text-secondary)' };
  return (
    <div className="flex items-center justify-between gap-1.5 pt-0.5">
      <div className="flex items-center gap-1.5 min-w-0">
        <span
          className="w-1.5 h-1.5 rounded-full shrink-0"
          style={{
            backgroundColor: hostAccount
              ? 'var(--studio-badge-active-dot, var(--studio-text-accent))'
              : 'var(--studio-text-muted)',
          }}
        />
        <span className="text-[11.5px] font-semibold text-[var(--studio-text-primary)] truncate">
          {hostAccount
            ? maskEmailIfNeeded(hostAccount.profile?.email || hostAccount.id)
            : copy.dispatch.noHostAccount}
        </span>
      </div>

      <div className="flex items-center gap-1.5 shrink-0">
        {renderTierBadge(hostTier, {
          snapshot: hostAccount ? quotas[hostAccount.id] : undefined,
          fallbackTier: hostAccount?.profile?.tier,
          isDark,
        })}
        {hostQuotaDisplay && (
          <span
            className="text-[11px] font-medium tabular-nums whitespace-nowrap shrink-0"
            style={hostQuotaColorStyle}
          >
            {hostQuotaDisplay.text}
          </span>
        )}
      </div>
    </div>
  );
}

function SchedulingCard(props: TrayDispatchViewProps) {
  const { copy, isDark, language, strategy, candidateMinPercent, relayEnabled } = props;
  const [showStrategyNote, setShowStrategyNote] = useState<boolean>(false);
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

  const pool = usePoolQuota(props);
  const { poolAccountCount, hasPoolQuotaData } = pool;
  return (
    <div className="rounded-[12px] px-3 py-2 shrink-0 space-y-1.5 transition-colors" style={bentoStyle}>
      {/* 第 1 行：策略与规模楣栏 */}
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 min-w-0">
          <Layers
            size={12.5}
            strokeWidth={2}
            style={{ color: 'var(--studio-text-accent)' }}
            className="shrink-0"
          />
          <span className="text-[12px] font-semibold text-[var(--studio-text-primary)] whitespace-nowrap">
            {copy.dispatch.schedulingTitle}
          </span>
          {relayEnabled && (
            <span className="text-[11px] font-medium text-[var(--studio-text-secondary)] tabular-nums whitespace-nowrap">
              · {copy.dispatch.poolCountLabel(poolAccountCount)}
            </span>
          )}
        </div>

        <div className="flex items-center gap-1.5 shrink-0">
          {relayEnabled ? (
            <>
              <span className="text-[11px] font-medium text-[var(--studio-text-secondary)] tabular-nums whitespace-nowrap">
                {copy.dispatch.thresholdBadge(effectiveMinPercent)}
              </span>
              <button
                type="button"
                title={`${strategyDisplay.summary}（${copy.dispatch.strategyNoteToggle}）`}
                onClick={() => setShowStrategyNote((v) => !v)}
                className="inline-flex items-center gap-0.5 px-2 py-0.5 rounded-full text-[11px] font-semibold whitespace-nowrap cursor-pointer transition-colors"
                style={{
                  background:
                    'color-mix(in srgb, var(--md-sys-color-primary) 14%, transparent)',
                  color: 'var(--studio-text-accent)',
                }}
              >
                <span>{strategyDisplay.label}</span>
                <Info size={11} strokeWidth={2} className="opacity-75" />
              </button>
            </>
          ) : (
            <span
              className="px-2 py-0.5 rounded-full text-[11px] font-medium whitespace-nowrap"
              style={{
                background:
                  'color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
                color: 'var(--studio-text-secondary)',
              }}
            >
              {copy.dispatch.disabledBadge}
            </span>
          )}
        </div>
      </div>

      {/* 开启调度时展示各模型池平均余量；关闭调度或无池数据时展示宿主登录账号 */}
      {relayEnabled && hasPoolQuotaData ? (
        <PoolQuotaRows {...pool} copy={copy} />
      ) : (
        <HostQuotaRow {...props} />
      )}

      {/* 仅在用户主动点击时展开当前策略标准说明 */}
      {showStrategyNote && (
        <div
          className="text-[11px] leading-relaxed text-[var(--studio-text-secondary)] pt-1 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_32%,transparent)]"
        >
          {relayEnabled ? strategyDisplay.summary : copy.dispatch.disabledSummary}
        </div>
      )}
    </div>
  );
}

function DispatchFilter({ copy, filterMode, setFilterMode, count, errorCount }: {
  copy: TrayCopy; filterMode: 'all' | 'error'; setFilterMode: (mode: 'all' | 'error') => void;
  count: number; errorCount: number;
}) {
  const errorFilterDisabled = errorCount === 0 && filterMode !== 'error';
  return (
    <div className="flex items-center justify-between gap-2 shrink-0 pt-0.5">
      <div className="flex items-center gap-1.5 min-w-0">
        <Activity
          size={13}
          strokeWidth={2.1}
          style={{ color: 'var(--studio-text-accent)' }}
          className="shrink-0"
        />
        <span className="text-[12px] font-semibold text-[var(--studio-text-primary)] whitespace-nowrap">
          {copy.dispatch.recentLogsTitle}
        </span>
      </div>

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
          className={`px-2 py-0.5 rounded-[6px] text-[11px] font-medium tabular-nums transition-colors cursor-pointer ${
            filterMode === 'all'
              ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] font-semibold shadow-2xs'
              : 'text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)]'
          }`}
        >
          {copy.dispatch.filterAll(count)}
        </button>
        <button
          type="button"
          disabled={errorFilterDisabled}
          onClick={() => {
            if (errorFilterDisabled) return;
            setFilterMode(filterMode === 'error' ? 'all' : 'error');
          }}
          className={`px-2 py-0.5 rounded-[6px] text-[11px] font-medium tabular-nums transition-colors ${
            errorFilterDisabled
              ? 'opacity-45 cursor-not-allowed text-[var(--studio-text-muted)]'
              : filterMode === 'error'
                ? 'bg-[color-mix(in_srgb,var(--md-sys-color-error)_16%,var(--md-sys-color-surface))] text-[var(--md-sys-color-error)] font-semibold shadow-2xs cursor-pointer'
                : 'text-[var(--md-sys-color-error)] hover:opacity-85 cursor-pointer'
          }`}
        >
          {copy.dispatch.filterErrors(errorCount)}
        </button>
      </div>
    </div>
  );
}

export const TrayDispatchView: React.FC<TrayDispatchViewProps> = (props) => {
  const { copy, isDark, language, isPrivacy, accounts, quotas, activeSessions, recentLogs, appConfig } = props;
  const [filterMode, setFilterMode] = useState<'all' | 'error'>('all');
  const [expandedId, setExpandedId] = useState<string | null>(null);
  const ledgerStyle = useMemo(() => getTrayLedgerContainerStyle(isDark), [isDark]);

  const resolveDispatchTierBadge = (dispatch: { official: boolean; accountId?: string; accountRaw?: string }) => {
    if (!dispatch.official) return null;
    const rawEmail = dispatch.accountRaw?.trim().toLowerCase();
    const matched =
      (dispatch.accountId ? accounts.find((a) => a.id === dispatch.accountId) : undefined) ??
      (rawEmail ? accounts.find((a) => a.profile?.email?.trim().toLowerCase() === rawEmail) : undefined);
    if (!matched) return null;
    const snap = quotas[matched.id];
    if (!snap && !matched.profile?.tier) return null;
    return renderTierBadge(resolveAccountTier(snap), {
      snapshot: snap,
      fallbackTier: matched.profile?.tier,
      isDark,
      size: 'xs',
    });
  };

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
  return (
    <div className="px-3.5 flex-1 min-h-0 flex flex-col gap-2 pb-2">
      {/* 1. 只读：账号池调度状态态势卡 */}
      <SchedulingCard {...props} />

      {/* 2. 最近调度记录栏头（对齐日志模块：0 异常时置灰禁用） */}
      <DispatchFilter {...{ copy, filterMode, setFilterMode, errorCount }} count={allDispatches.length} />

      {/* 3. 单一规整账本容器（内部 divide-y 极细分割，点击单行原地抽拉归因票据） */}
      {displayDispatches.length === 0 ? (
        <div
          className="flex-1 min-h-0 flex items-center justify-center text-center px-4 rounded-[12px]"
          style={ledgerStyle}
        >
          <span className="text-[11.5px] text-[var(--studio-text-secondary)] leading-relaxed">
            {filterMode === 'error'
              ? copy.dispatch.emptyErrorLogs
              : copy.dispatch.emptyLogs}
          </span>
        </div>
      ) : (
        <div
          className="min-h-0 max-h-full rounded-[12px] overflow-hidden flex flex-col"
          style={ledgerStyle}
        >
          <div className="min-h-0 overflow-y-auto pb-1 divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)] select-text">
            {displayDispatches.map((dispatch) => (
              <TrayDispatchRowItem
                key={dispatch.id}
                dispatch={dispatch}
                isExpanded={expandedId === dispatch.id}
                isDark={isDark}
                copy={copy}
                appConfig={appConfig}
                accountTierBadge={resolveDispatchTierBadge(dispatch)}
                onToggle={() => setExpandedId(expandedId === dispatch.id ? null : dispatch.id)}
              />
            ))}
          </div>
        </div>
      )}
    </div>
  );
};
