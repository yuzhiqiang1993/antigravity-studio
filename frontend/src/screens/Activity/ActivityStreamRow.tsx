import React, { useMemo } from 'react';
import {
  Activity,
  AppWindow,
  Bolt,
  Bot,
  Braces,
  Clock,
  Code2,
  Cpu,
  Folder,
  GitBranch,
  Link2,
  MessageSquare,
  Minimize2,
  Monitor,
  RefreshCw,
  Terminal,
  Zap,
} from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { StudioTooltip } from '../../components/StudioTooltip';
import { ContextUsageIndicator } from '../../components/ContextUsageIndicator';
import {
  formatContextTokensUpper,
  resolveContextUsage,
} from '../../utils/contextBreakdown';
import { EndpointBadge } from './EndpointBadge';
import { activityDuration, activityTokenLabel } from './activityRow';
import {
  type ActivityStreamLabels,
  type ActivityStreamRowItem,
  extractActionTarget,
  buildStreamRowFromActivityLog,
  buildStreamRowFromTickerDispatch,
} from './streamRowBuilders';

export {
  type ActivityStreamLabels,
  type ActivityStreamRowItem,
  extractActionTarget,
  buildStreamRowFromActivityLog,
  buildStreamRowFromTickerDispatch,
};

/** 客户端来源徽章图标 */
export function clientSourceIcon(kind: string): LucideIcon {
  switch (kind) {
    case 'vscode':
      return Braces;
    case 'jetbrains':
    case 'ide':
      return Code2;
    case 'zed':
      return Zap;
    case 'xcode':
      return Monitor;
    case 'app':
      return AppWindow;
    case 'cli':
      return Terminal;
    default:
      return Code2;
  }
}

/** 路由策略徽章图标 */
export function strategyIcon(strategy?: string | null, isRelayed?: boolean | null): LucideIcon {
  const raw = (strategy || '').trim().toUpperCase();
  const normalized = raw === 'SWRR' ? 'ROUND_ROBIN' : raw;
  switch (normalized) {
    case 'RESET_FIRST':
      return Clock;
    case 'ROUND_ROBIN':
      return RefreshCw;
    case 'STICKY_SESSION':
      return Link2;
    case 'FAILOVER_RELAY':
      return Bolt;
    case 'MODEL_DISPATCH':
      return GitBranch;
    default:
      return isRelayed ? Bolt : Activity;
  }
}

/** 搜索命中高亮 */
export function highlightMatch(text: string, keyword: string): React.ReactNode {
  const kw = keyword.trim();
  if (!kw || !text) return text;
  const idx = text.toLowerCase().indexOf(kw.toLowerCase());
  if (idx < 0) return text;
  return (
    <>
      {text.slice(0, idx)}
      <mark className="rounded px-0.5 bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)]">
        {text.slice(idx, idx + kw.length)}
      </mark>
      {text.slice(idx + kw.length)}
    </>
  );
}

function compactDuration(ms: number): string {
  return activityDuration(ms).replace(' s', 's').replace(' ms', 'ms');
}

export interface ActivityStreamRowProps {
  item: ActivityStreamRowItem;
  en: boolean;
  isSelected?: boolean;
  clickable?: boolean;
  searchTerm?: string;
  copiedSessionId?: string | null;
  ariaLabel?: string;
  labels?: ActivityStreamLabels;
  /** 聚落时间线模式（组内单行）或独立卡片模式（无会话的系统任务等） */
  variant?: 'clustered' | 'standalone';
  hasTimelineSpine?: boolean;
  isFirstInCluster?: boolean;
  isLastInCluster?: boolean;
  accountChanged?: boolean;
  modelChanged?: boolean;
  onClick?: () => void;
  onCopySessionId?: (sessionId: string, e: React.MouseEvent) => void;
}

/**
 * 会话聚落时间线单行视图（配合 ActivityClusterList 消除重复上下文，突出动作、首字/耗时与环形上下文）。
 * 同时支持 standalone 独立行模式，供无会话系统请求或单行调用场景复用。
 */
const ActivityStreamRowComponent: React.FC<ActivityStreamRowProps> = ({
  item,
  en,
  isSelected = false,
  clickable = true,
  searchTerm = '',
  ariaLabel,
  variant = 'standalone',
  hasTimelineSpine = false,
  isFirstInCluster = false,
  isLastInCluster = false,
  accountChanged = false,
  modelChanged = false,
  onClick,
}) => {
  const ClientIcon = clientSourceIcon(item.clientKind);
  const StrategyIcon = strategyIcon(item.strategyLabel ? item.routingStrategy : null, item.isRelayed);
  const highlight = (text: string) => highlightMatch(text, searchTerm);

  const isPending = item.statusTone === 'pending';
  const isError = item.statusTone === 'error';
  const isCancelled = item.statusTone === 'cancelled';

  const firstTokenMs = item.firstTokenMs ?? null;
  const hasFirstToken = firstTokenMs != null && firstTokenMs > 0;
  const firstTone = !hasFirstToken
    ? 'text-[var(--studio-text-muted)]'
    : firstTokenMs <= 3000
      ? 'text-[var(--studio-text-success)]'
      : firstTokenMs <= 8000
        ? 'text-[var(--studio-text-primary)]'
        : firstTokenMs <= 15000
          ? 'text-[var(--studio-text-warning)]'
          : 'text-[var(--studio-text-error)]';

  const durationTone = isPending
    ? 'text-[var(--studio-text-accent)]'
    : item.durationMs <= 0
      ? 'text-[var(--studio-text-muted)]'
      : item.durationMs <= 6000
        ? 'text-[var(--studio-text-primary)]'
        : item.durationMs <= 18000
          ? 'text-[var(--studio-text-warning)]'
          : 'text-[var(--studio-text-error)]';

  const latencyIconTone = isPending
    ? 'text-[var(--studio-badge-active-dot)]'
    : (hasFirstToken && firstTokenMs > 15000) || item.durationMs > 18000
      ? 'text-[var(--studio-badge-error-dot)]'
      : (hasFirstToken && firstTokenMs > 8000) || item.durationMs > 6000
        ? 'text-[var(--studio-badge-warning-dot)]'
        : 'text-[var(--studio-badge-success-dot)]';

  // 解析上下文真实配额与占比
  const contextTokens = item.contextTokens != null && item.contextTokens > 0 ? item.contextTokens : 0;
  const contextUsage = useMemo(
    () => (contextTokens > 0 ? resolveContextUsage(contextTokens, item.contextLimitProfile, item.contextBreakdown) : null),
    [contextTokens, item.contextLimitProfile, item.contextBreakdown],
  );

  const hasLimit = Boolean(contextUsage && contextUsage.contextLimit > 0);
  const totalPct = contextUsage?.totalPct ?? 0;
  const pctStr = hasLimit ? (totalPct >= 10 ? `${Math.round(totalPct)}%` : `${totalPct.toFixed(1)}%`) : '';
  const usedTokensUpper = contextTokens > 0 ? formatContextTokensUpper(contextTokens) : '';

  const isHighContext = totalPct >= 90;
  const isMediumContext = totalPct >= 75 && totalPct < 90;

  const pctToneColor = isHighContext
    ? 'text-[var(--studio-text-error)]'
    : isMediumContext
      ? 'text-[var(--studio-text-warning)]'
      : 'text-[var(--studio-text-primary)]';

  const hasIn = item.inputTokens != null && item.inputTokens > 0;
  const hasOut = item.outputTokens != null && item.outputTokens > 0;
  const hasCache = Boolean(item.compressionSummary) || (item.cacheHitPct != null && item.cacheHitPct > 0);
  const hasTps = item.tokensPerSecond != null && item.tokensPerSecond > 0;
  const hasTokensOrCost = hasIn || hasOut || Boolean(item.costLabel);

  const accountLabel = item.isOfficial ? item.routedAccount : item.providerName;
  const activeModel = item.upstreamModel || item.displayModel;
  const showRelayedHost = Boolean(
    item.isOfficial &&
      item.isRelayed &&
      item.hostAccount &&
      item.routedAccount &&
      item.hostAccount !== item.routedAccount,
  );
  const isUpstreamDifferent = Boolean(
    item.upstreamModel &&
      item.upstreamModel.replace(/^models\//i, '').toLowerCase() !==
        item.displayModel.replace(/^models\//i, '').toLowerCase(),
  );

  const spineDotClass = isPending
    ? 'bg-[var(--studio-badge-active-dot)] border-[var(--studio-badge-active-dot)] ring-4 ring-[color-mix(in_srgb,var(--md-sys-color-primary)_18%,transparent)] studio-dot-gentle'
    : isError
      ? 'bg-[var(--studio-badge-error-dot)] border-[var(--studio-badge-error-dot)]'
      : isCancelled || item.statusTone === 'neutral'
        ? 'bg-[var(--md-sys-color-surface)] border-[var(--studio-badge-neutral-dot)]'
        : 'bg-[var(--md-sys-color-surface)] border-[var(--studio-badge-success-dot)]';

  const statusBadgeClass = isPending
    ? 'studio-badge-active'
    : isError
      ? 'studio-badge-error'
      : isCancelled || item.statusTone === 'neutral'
        ? 'studio-badge-neutral'
        : 'studio-badge-success';

  const rowSurfaceClass = isSelected
    ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_26%,var(--md-sys-color-surface))]'
    : isError
      ? 'bg-[color-mix(in_srgb,var(--studio-status-error-container)_36%,var(--md-sys-color-surface))] hover:bg-[color-mix(in_srgb,var(--studio-status-error-container)_52%,var(--md-sys-color-surface))]'
      : isPending
        ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_5%,var(--md-sys-color-surface))] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_9%,var(--md-sys-color-surface))]'
        : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_42%,var(--md-sys-color-surface))]';

  const rowContent = (
    <div className={`relative px-3.5 py-2.5 transition-colors duration-150 ${rowSurfaceClass}`}>
      {/* 聚落内部细竖线时间轨 */}
      {hasTimelineSpine && (
        <span
          aria-hidden="true"
          className="pointer-events-none absolute left-[20px] w-[1.5px] bg-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_80%,transparent)]"
          style={{
            top: isFirstInCluster ? '50%' : 0,
            bottom: isLastInCluster ? '50%' : 0,
          }}
        />
      )}

      <div className="flex items-center justify-between gap-3 min-w-0">
        {/* 左侧主叙事区：时间点 + 时间 + 动作徽标 + 状态码 + 目标/上下文增量 */}
        <div className="flex items-center gap-2.5 min-w-0 flex-1">
          {/* 时间节点与时间戳 */}
          <div className="relative z-10 flex items-center gap-2 shrink-0 w-[76px] @[980px]:w-[104px] font-mono text-xs tabular-nums">
            <span className={`size-[9px] rounded-full border-2 shrink-0 ml-[1px] ${spineDotClass}`} />
            <span className="text-[var(--studio-text-secondary)] font-medium truncate">
              {item.mainTime}
              {item.millisPart && (
                <span className="hidden @[980px]:inline text-[10.5px] text-[var(--studio-text-muted)] font-normal">
                  {item.millisPart}
                </span>
              )}
            </span>
          </div>

          {/* 动作微标 + 检查点 */}
          <div className="flex items-center gap-1.5 shrink-0">
            <EndpointBadge
              label={item.phaseLabel}
              category={item.visualCategory}
              target={item.actionTarget}
              retryCount={item.retryCount}
              retryLabel={`${en ? 'Retry' : '重试'} ${item.retryCount}`}
            />
            {item.isCompressionTask && item.checkpointIndex != null && (
              <span
                className="shrink-0 font-mono text-[11px] font-bold px-1.5 py-[1px] rounded border studio-badge-info select-none"
                title={`${en ? 'Checkpoint' : '检查点序号'}: #${item.checkpointIndex}`}
              >
                #{item.checkpointIndex}
              </span>
            )}
          </div>

          {/* 状态码微标 */}
          <span
            className={`inline-flex items-center px-1.5 py-[1px] rounded border font-mono text-[11px] font-bold tabular-nums shrink-0 ${statusBadgeClass}`}
          >
            {item.statusText}
          </span>

          {/* 操作目标 / 独立行来源与路由 / 路由变更差量 */}
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1 min-w-0 flex-1 overflow-hidden">
            {variant === 'standalone' && (
              <span className="inline-flex items-center gap-1.5 text-xs text-[var(--studio-text-secondary)] font-medium truncate shrink min-w-0">
                <ClientIcon size={12} className="shrink-0 text-[var(--studio-icon-muted)]" />
                <span className="shrink-0 font-semibold text-[var(--studio-text-primary)]">{item.clientLabel}</span>
                {item.workspaceName && (
                  <>
                    <span className="text-[var(--studio-text-muted)]">·</span>
                    <Folder size={11} className="shrink-0 text-[var(--studio-icon-muted)]" />
                    <span className="truncate max-w-[140px]">{highlight(item.workspaceName)}</span>
                  </>
                )}
                {item.sessionTitle && (
                  <>
                    <span className="text-[var(--studio-text-muted)]">·</span>
                    <MessageSquare size={11} className="shrink-0 text-[var(--studio-text-accent)]" />
                    <span className="truncate font-semibold text-[var(--studio-text-primary)]">
                      {highlight(item.sessionTitle)}
                    </span>
                  </>
                )}
                {item.isSubagent && (
                  <span className="inline-flex shrink-0 items-center gap-0.5 rounded px-1 py-[1px] text-[10.5px] font-semibold border studio-badge-info">
                    <Bot size={10} />
                    {en ? 'Sub' : '子代理'}
                  </span>
                )}
              </span>
            )}

            {item.actionTarget && (
              <span
                className="font-mono text-xs text-[var(--studio-text-secondary)] truncate"
                title={item.actionTarget}
              >
                {highlight(item.actionTarget)}
              </span>
            )}

            {!item.actionTarget && isPending && (
              <span className="text-xs text-[var(--studio-text-muted)] truncate">
                {en ? 'Awaiting first token…' : '等待首字输出…'}
              </span>
            )}

            {variant === 'standalone' && (item.strategyLabel || accountLabel) && (
              <StudioTooltip
                position="above"
                maxWidth={480}
                text={[item.accountTooltip, item.routingReasonTitle || item.routingReason].filter(Boolean).join('\n') || item.strategyLabel || accountLabel || ''}
              >
                <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_70%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_45%,transparent)] font-mono text-[11px] text-[var(--studio-text-secondary)] truncate max-w-[260px] shrink">
                  {item.strategyLabel && (
                    <>
                      <StrategyIcon size={10.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
                      <span className="truncate">{item.strategyLabel}</span>
                    </>
                  )}
                  {item.strategyLabel && accountLabel && (
                    <span className="text-[var(--studio-text-muted)]">·</span>
                  )}
                  {accountLabel && (
                    <span className="truncate font-medium text-[var(--studio-text-primary)]">
                      {showRelayedHost ? `${item.hostAccount} → ${accountLabel}` : accountLabel}
                    </span>
                  )}
                </span>
              </StudioTooltip>
            )}

            {variant === 'standalone' && item.displayModel && (
              <StudioTooltip
                position="above"
                maxWidth={480}
                text={item.modelTooltip || item.displayModel}
              >
                <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_55%,transparent)] font-mono text-[11px] text-[var(--studio-text-secondary)] truncate max-w-[260px] shrink">
                  <Cpu size={11} className="shrink-0 text-[var(--studio-icon-muted)]" />
                  <span className="truncate">{highlight(item.displayModel)}</span>
                  {isUpstreamDifferent && item.upstreamModel && (
                    <>
                      <span className="text-[var(--studio-text-muted)]">→</span>
                      <span className="truncate text-[var(--studio-text-primary)]">{highlight(item.upstreamModel)}</span>
                    </>
                  )}
                </span>
              </StudioTooltip>
            )}

            {/* 同会话聚落内仅在某条发生账号或模型切换时展示差量标识 */}
            {variant === 'clustered' && (accountChanged || modelChanged) && (
              <StudioTooltip
                position="above"
                maxWidth={480}
                text={[item.accountTooltip, item.modelTooltip].filter(Boolean).join('\n') || activeModel}
              >
                <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_75%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_55%,transparent)] font-mono text-[11px] text-[var(--studio-text-secondary)] truncate max-w-[220px] shrink-0">
                  {accountChanged && accountLabel && <span className="truncate font-semibold">{accountLabel}</span>}
                  {accountChanged && modelChanged && <span className="text-[var(--studio-text-muted)]">·</span>}
                  {modelChanged && activeModel && <span className="truncate">{highlight(activeModel)}</span>}
                </span>
              </StudioTooltip>
            )}
          </div>
        </div>

        {/* 右侧固定对齐遥测区：Token/费用 + 首字/耗时 + 环形上下文 */}
        <div className="flex items-center gap-3 @[1020px]:gap-4 shrink-0 font-mono text-xs tabular-nums whitespace-nowrap">
          {/* 1. Token 消耗 / 费用 / 缓存 / 速率 */}
          <div
            className="hidden @[700px]:flex flex-col items-end justify-center min-w-[132px] @[1060px]:min-w-[164px] leading-tight gap-0.5"
            title={item.tokenTooltip}
          >
            {hasTokensOrCost ? (
              <div className="flex items-baseline gap-2">
                {(hasIn || hasOut) && (
                  <span className="text-[var(--studio-text-secondary)]">
                    {hasIn && (
                      <>
                        <span className="text-[10.5px] text-[var(--studio-text-muted)]">In </span>
                        <strong className="font-semibold text-[var(--studio-text-primary)]">
                          {activityTokenLabel(item.inputTokens!)}
                        </strong>
                      </>
                    )}
                    {hasIn && hasOut && <span className="text-[var(--studio-text-muted)] mx-0.5">/</span>}
                    {hasOut && (
                      <>
                        <span className="text-[10.5px] text-[var(--studio-text-muted)]">Out </span>
                        <strong className="font-semibold text-[var(--studio-text-primary)]">
                          {activityTokenLabel(item.outputTokens!)}
                        </strong>
                      </>
                    )}
                  </span>
                )}
                {item.costLabel && (
                  <span
                    className="font-bold text-[var(--studio-text-accent)] cursor-help"
                    title={item.costTooltip}
                  >
                    {item.costLabel}
                  </span>
                )}
              </div>
            ) : (
              <span className="text-[var(--studio-text-muted)]">—</span>
            )}

            {(hasCache || hasTps) && (
              <div className="flex items-center gap-2 text-[11px] leading-none">
                {item.compressionSummary ? (
                  <span
                    className="inline-flex items-center gap-0.5 font-semibold text-[var(--studio-text-info)]"
                    title={item.compressionTooltip || undefined}
                  >
                    <Minimize2 size={10} className="shrink-0" />
                    <span>{item.compressionSummary}</span>
                  </span>
                ) : item.cacheHitPct != null && item.cacheHitPct > 0 ? (
                  <span className="font-semibold text-[var(--studio-text-success)]">
                    {en ? 'Cache' : '缓存'} {Math.round(item.cacheHitPct)}%
                  </span>
                ) : null}
                {hasTps && (
                  <span className="font-semibold text-[var(--studio-text-info)]">
                    {Math.round(item.tokensPerSecond!)} tok/s
                  </span>
                )}
              </div>
            )}
          </div>

          {/* 2. 首字耗时 + 总耗时（常规列表始终显式展示，严格右对齐） */}
          <div className="flex flex-col @[920px]:flex-row @[920px]:items-center items-end justify-end gap-0.5 @[920px]:gap-3 min-w-[92px] @[920px]:min-w-[164px] leading-tight">
            {hasFirstToken ? (
              <span
                className="inline-flex items-baseline justify-end gap-1 @[920px]:w-[74px]"
                title={en ? 'Time to first token (TTFT)' : '首字输出耗时 (TTFT)'}
              >
                <span className="text-[10.5px] font-sans text-[var(--studio-text-muted)]">
                  {en ? 'TTFT' : '首字'}
                </span>
                <strong className={`font-bold ${firstTone}`}>{compactDuration(firstTokenMs)}</strong>
              </span>
            ) : (
              <span className="hidden @[920px]:inline-block w-[74px] text-right text-[var(--studio-text-muted)]">
                —
              </span>
            )}

            <span
              className="inline-flex items-center justify-end gap-1 @[920px]:w-[78px]"
              title={en ? 'Total duration' : '请求总耗时'}
            >
              <Zap size={11} className={`shrink-0 ${latencyIconTone}`} />
              <span className="text-[10.5px] font-sans text-[var(--studio-text-muted)] @[920px]:hidden">
                {en ? 'Dur' : '耗时'}
              </span>
              <strong className={`font-bold ${durationTone}`}>
                {compactDuration(item.durationMs)}
              </strong>
            </span>
          </div>

          {/* 3. 圆环形上下文水位指示器（点击可展开 5 类构成拆解） */}
          <div className="w-[62px] flex items-center justify-end shrink-0">
            {contextTokens > 0 ? (
              <ContextUsageIndicator
                contextTokens={contextTokens}
                contextLimit={item.contextLimitProfile}
                breakdown={item.contextBreakdown}
                size="sm"
                hideRing={false}
                className="!px-1.5 !py-0.5 rounded-lg hover:bg-[var(--md-sys-color-surface-variant)]/80"
              >
                <span className={`font-mono text-xs font-bold tabular-nums leading-none ${pctToneColor}`}>
                  {hasLimit ? pctStr : usedTokensUpper}
                </span>
              </ContextUsageIndicator>
            ) : item.totalTokens != null && item.totalTokens > 0 ? (
              <span className="text-[11px] font-semibold text-[var(--studio-text-muted)]">
                {activityTokenLabel(item.totalTokens)}
              </span>
            ) : (
              <span className="text-[var(--studio-text-muted)]">—</span>
            )}
          </div>
        </div>
      </div>

      {/* 可选错误说明条（保持左对齐与聚落缩进一致） */}
      {item.errorMessage?.trim() && (
        <div className="mt-1.5 ml-[28px] line-clamp-2 break-all rounded-md border border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] px-2.5 py-1 font-mono text-[11.5px] font-medium text-[var(--studio-badge-error-fg)]">
          {highlight(item.errorMessage)}
        </div>
      )}
    </div>
  );

  if (variant === 'clustered') {
    return (
      <div
        data-log-item="true"
        onClick={clickable ? onClick : undefined}
        aria-label={ariaLabel}
        className={`dispatch-table-row group relative select-text border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)] first:border-t-0 ${
          clickable ? 'cursor-pointer' : ''
        }`}
      >
        {rowContent}
      </div>
    );
  }

  return (
    <div
      data-log-item="true"
      onClick={clickable ? onClick : undefined}
      aria-label={ariaLabel}
      className={`dispatch-table-row group relative py-1 select-text ${
        clickable ? 'cursor-pointer' : ''
      }`}
    >
      <div
        className={`@container w-full rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_80%,transparent)] bg-[var(--md-sys-color-surface)] shadow-2xs transition-all duration-150 overflow-hidden ${
          isSelected
            ? 'ring-2 ring-[var(--md-sys-color-primary)] border-[var(--md-sys-color-primary)]'
            : isError
              ? 'border-[var(--studio-badge-error-border)]'
              : 'hover:border-[var(--md-sys-color-primary)]/45'
        }`}
      >
        {rowContent}
      </div>
    </div>
  );
};

export const ActivityStreamRow = React.memo(ActivityStreamRowComponent);
