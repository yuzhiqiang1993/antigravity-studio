import React, { useMemo } from 'react';
import {
  Activity,
  AppWindow,
  Bolt,
  Bot,
  Braces,
  Check,
  Clock,
  Code2,
  Copy,
  GitBranch,
  Link2,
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
import { maskActivitySessionId } from './displayPrivacy';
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

/** 构造点击会话标题复制会话 ID 的统一悬停提示 */
export function buildSessionCopyTooltip(
  sessionId: string,
  en: boolean,
  copied: boolean,
  isPrivacy?: boolean,
): string {
  if (copied) {
    return en ? 'Copied to clipboard' : '已复制';
  }
  const maskedId = isPrivacy ? maskActivitySessionId(sessionId, true) : sessionId;
  return `${en ? 'Click to copy session ID' : '点击复制会话 ID'}\nID: ${maskedId}`;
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
  /**
   * 聚落时间线模式（组内带时间轴）、时间流水模式（无圆点高密度紧凑账表行）或独立卡片模式
   */
  variant?: 'clustered' | 'standalone' | 'timeline';
  embedded?: boolean;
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
  copiedSessionId,
  ariaLabel,
  variant = 'standalone',
  embedded = false,
  hasTimelineSpine = false,
  isFirstInCluster = false,
  isLastInCluster = false,
  onClick,
  onCopySessionId,
}) => {
  const ClientIcon = clientSourceIcon(item.clientKind);
  const highlight = (text: string) => highlightMatch(text, searchTerm);
  const shortClientLabel =
    item.clientKind === 'app' || item.clientKind === 'antigravity_app'
      ? 'App'
      : item.clientKind === 'cli' || item.clientKind === 'antigravity_cli'
        ? 'CLI'
        : item.clientKind === 'ide' || item.clientKind === 'antigravity_ide'
          ? 'IDE'
          : item.clientKind === 'vscode'
            ? 'VSC'
            : item.clientLabel;
  const isFlatTimeline = variant === 'timeline';
  const showSourceAndRoute = variant === 'standalone' || isFlatTimeline;
  const showSpineOrDot = !isFlatTimeline;
  const showModelOnFirstRow = variant === 'clustered';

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
  const hasTps = item.tokensPerSecond != null && item.tokensPerSecond > 0;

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
  const hasCacheCell =
    Boolean(item.compressionSummary) || (item.cacheHitPct != null && item.cacheHitPct > 0);
  const hasAnyUsage = hasIn || hasOut || hasCacheCell || Boolean(item.costLabel);

  const ioNode =
    hasIn || hasOut ? (
      <span className="text-[var(--studio-text-secondary)]">
        {hasIn && (
          <>
            <span className="font-sans text-[10.5px] text-[var(--studio-text-muted)] mr-0.5">
              {en ? 'In' : '输入'}
            </span>
            <strong className="font-semibold text-[var(--studio-text-primary)]">
              {activityTokenLabel(item.inputTokens!)}
            </strong>
          </>
        )}
        {hasIn && hasOut && <span className="text-[var(--studio-text-muted)] mx-0.5">/</span>}
        {hasOut && (
          <>
            <span className="font-sans text-[10.5px] text-[var(--studio-text-muted)] mr-0.5">
              {en ? 'Out' : '输出'}
            </span>
            <strong className="font-semibold text-[var(--studio-text-primary)]">
              {activityTokenLabel(item.outputTokens!)}
            </strong>
          </>
        )}
      </span>
    ) : null;

  const cacheNode = item.compressionSummary ? (
    <span
      className="inline-flex items-center gap-0.5 font-semibold text-[var(--studio-text-info)]"
      title={item.compressionTooltip || undefined}
    >
      <Minimize2 size={10} className="shrink-0" />
      <span>{item.compressionSummary}</span>
    </span>
  ) : item.cacheHitPct != null && item.cacheHitPct > 0 ? (
    <span>
      <span className="font-sans text-[10.5px] text-[var(--studio-text-muted)] mr-0.5">
        {en ? 'Cache' : '缓存'}
      </span>
      <span className="font-semibold text-[var(--studio-text-success)]">
        {Math.round(item.cacheHitPct)}%
      </span>
      {item.cacheReadTokens != null && item.cacheReadTokens > 0 && (
        <span className="text-[var(--studio-text-secondary)] font-medium">
          ·{activityTokenLabel(item.cacheReadTokens)}
        </span>
      )}
    </span>
  ) : null;

  const costNode = item.costLabel ? (
    <span
      className="font-bold text-[var(--studio-text-accent)] cursor-help"
      title={item.costTooltip}
    >
      {item.costLabel}
    </span>
  ) : null;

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

  // 统一遥测三列（顺序：首字耗时 -> 会话耗时 -> 速率），确保流水与聚落两套视图列序完全一致
  const renderTimingCells = (tpsVisibilityClass: string) => (
    <>
      <div
        className="hidden @[560px]:block w-[74px] text-right"
        title={en ? 'Time to first token (TTFT)' : '首字输出耗时 (TTFT)'}
      >
        <span className="font-sans text-[10.5px] text-[var(--studio-text-muted)] mr-0.5">
          {en ? 'TTFT' : '首字'}
        </span>
        <strong className={hasFirstToken ? `font-bold ${firstTone}` : 'font-medium text-[var(--studio-text-muted)]'}>
          {hasFirstToken ? compactDuration(firstTokenMs) : '—'}
        </strong>
      </div>

      <div
        className="w-[72px] text-right"
        title={en ? 'Total duration' : '请求总耗时'}
      >
        <span className="font-sans text-[10.5px] text-[var(--studio-text-muted)] mr-0.5">
          {en ? 'Dur' : '耗时'}
        </span>
        <strong className={`font-bold ${durationTone}`}>
          {compactDuration(item.durationMs)}
        </strong>
      </div>

      <div className={`${tpsVisibilityClass} w-[72px] text-right truncate`}>
        <span className="font-sans text-[10.5px] text-[var(--studio-text-muted)] mr-0.5">
          {en ? 'TPS' : '速率'}
        </span>
        {hasTps ? (
          <span className="font-semibold text-[var(--studio-text-info)]">
            {Math.round(item.tokensPerSecond!)}
            <span className="text-[10px] text-[var(--studio-text-muted)] font-normal ml-0.5">t/s</span>
          </span>
        ) : (
          <span className="text-[var(--studio-text-muted)]">—</span>
        )}
      </div>
    </>
  );

  const timeToneClass = isPending
    ? 'text-[var(--studio-text-accent)] font-semibold'
    : isError
      ? 'text-[var(--studio-text-error)] font-semibold'
      : 'text-[var(--studio-text-secondary)] font-medium';
  const showStatusBadge = !(item.statusTone === 'success' && item.statusCode === 200);
  const hasModelRoute = Boolean(item.displayModel || activeModel);
  const showModelInSecondRow = !showModelOnFirstRow && hasModelRoute;
  const showSecondRow =
    showModelInSecondRow || Boolean(item.strategyLabel || accountLabel) || hasAnyUsage || hasFirstToken || hasTps;

  // 提取可复用的模型路由片段（聚落子行上移至第 1 行，流水/独立行保留在第 2 行），前项可随宽度省略，实际模型高亮优先完整保留
  const modelRouteNode = hasModelRoute ? (
    isUpstreamDifferent && item.upstreamModel ? (
      <>
        <StudioTooltip
          position="above"
          maxWidth={480}
          className="min-w-0 shrink overflow-hidden"
          text={item.modelTooltip || item.displayModel || activeModel}
        >
          <span className="truncate text-[var(--studio-text-tertiary)]">
            {highlight(item.displayModel)}
          </span>
        </StudioTooltip>
        <span className="text-[var(--studio-text-muted)] font-bold shrink-0">→</span>
        <StudioTooltip
          position="above"
          maxWidth={480}
          className="shrink-0 max-w-[260px] @[1200px]:max-w-[340px] overflow-hidden"
          text={item.modelTooltip || item.upstreamModel}
        >
          <span className="truncate font-semibold text-[var(--studio-text-accent)]">
            {highlight(item.upstreamModel)}
          </span>
        </StudioTooltip>
      </>
    ) : (
      <StudioTooltip
        position="above"
        maxWidth={480}
        className="shrink-0 max-w-[260px] @[1200px]:max-w-[340px] overflow-hidden"
        text={item.modelTooltip || item.displayModel || activeModel}
      >
        <span className="truncate font-semibold text-[var(--studio-text-accent)]">
          {highlight(item.displayModel || activeModel)}
        </span>
      </StudioTooltip>
    )
  ) : null;

  // 三种视图（时间流水 / 会话聚落子行 / 独立记录）共用同一套双行账本布局：
  // 聚落头只承载会话静态归属；聚落子行第 1 行携带各自模型、第 2 行聚焦策略与账号，流水/独立行保持第 2 行完整路由。
  const rowContent = (
    <div
      className={`relative ${
        isFlatTimeline && embedded ? 'px-4 py-2' : 'px-3 py-2'
      } transition-colors duration-150 ${rowSurfaceClass}`}
    >
      {/* 聚落内部细竖线时间轨（端点锁定第 1 行圆点中心 y=19px，避免双行展开时偏移） */}
      {showSpineOrDot && hasTimelineSpine && (
        <span
          aria-hidden="true"
          className="pointer-events-none absolute left-[16.75px] w-[1.5px] bg-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_80%,transparent)]"
          style={{
            top: isFirstInCluster ? '19px' : 0,
            bottom: isLastInCluster ? 'calc(100% - 19px)' : 0,
          }}
        />
      )}

      {/* 第 1 行：时间(含可选圆点) · 动作 · 状态 · [聚落模型 / 流水来源] | 右侧 296px：首字/耗时/速率/上下文 */}
      <div className="flex items-center justify-between gap-2 min-w-0">
        <div className="flex items-center gap-2 min-w-0 flex-1 overflow-hidden whitespace-nowrap">
          {showSpineOrDot ? (
            <div
              className="relative z-10 flex items-center gap-1.5 shrink-0 w-[76px] font-mono text-xs tabular-nums"
              title={item.dateTimeTitle || `${item.mainTime}${item.millisPart || ''}`}
            >
              <span className={`size-[9px] rounded-full border-2 shrink-0 ml-[1px] ${spineDotClass}`} />
              <span className={timeToneClass}>{item.mainTime}</span>
            </div>
          ) : (
            <span
              className={`w-[58px] shrink-0 font-mono text-xs tabular-nums ${timeToneClass}`}
              title={item.dateTimeTitle || `${item.mainTime}${item.millisPart || ''}`}
            >
              {item.mainTime}
            </span>
          )}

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

          {showStatusBadge && (
            <span
              className={`inline-flex items-center px-1.5 py-[1px] rounded border font-mono text-[11px] font-bold tabular-nums shrink-0 ${statusBadgeClass}`}
            >
              {item.statusText}
            </span>
          )}

          {isPending && (
            <span className="text-xs text-[var(--studio-text-muted)] shrink-0">
              {en ? 'Pending…' : '等待首字…'}
            </span>
          )}

          {showModelOnFirstRow && modelRouteNode && (
            <div className="inline-flex items-center gap-1 min-w-0 font-mono text-[11.5px] overflow-hidden">
              {modelRouteNode}
            </div>
          )}

          {showSourceAndRoute && (
            <span
              className="inline-flex items-center gap-1 shrink-0 font-semibold text-xs text-[var(--studio-text-primary)]"
              title={item.clientLabel}
            >
              <ClientIcon size={12} className="shrink-0 text-[var(--studio-icon-muted)]" />
              <span>{shortClientLabel}</span>
              {item.isSubagent && (
                <span className="inline-flex shrink-0 items-center gap-0.5 rounded px-1 py-[1px] text-[10px] font-semibold border studio-badge-info">
                  <Bot size={9.5} />
                  {en ? 'Sub' : '子代理'}
                </span>
              )}
            </span>
          )}

          {showSourceAndRoute && item.workspaceName && (
            <span className="hidden @[740px]:inline-flex items-center gap-1.5 shrink-0 text-xs text-[var(--studio-text-secondary)] font-medium max-w-[180px] truncate">
              <span className="text-[var(--studio-text-muted)]">·</span>
              <span className="truncate">{highlight(item.workspaceName)}</span>
            </span>
          )}

          {showSourceAndRoute && item.sessionTitle && (
            <span className="hidden @[640px]:inline-flex items-center gap-1.5 min-w-0 text-xs text-[var(--studio-text-muted)] overflow-hidden">
              <span className="shrink-0">·</span>
              {item.sessionId && onCopySessionId ? (
                <StudioTooltip
                  position="above"
                  maxWidth={460}
                  className="min-w-0 flex items-center overflow-hidden"
                  text={buildSessionCopyTooltip(
                    item.sessionId,
                    en,
                    copiedSessionId === item.sessionId,
                    item.isPrivacyMode,
                  )}
                >
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      onCopySessionId(item.sessionId!, e);
                    }}
                    className="inline-flex items-center gap-1 min-w-0 max-w-full text-left text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-accent)] transition-colors cursor-pointer group/title"
                  >
                    <span className="truncate">{highlight(item.sessionTitle)}</span>
                    {copiedSessionId === item.sessionId ? (
                      <Check size={11} className="shrink-0 text-[var(--studio-text-success)]" />
                    ) : (
                      <Copy
                        size={10.5}
                        className="shrink-0 opacity-0 group-hover/title:opacity-85 transition-opacity"
                      />
                    )}
                  </button>
                </StudioTooltip>
              ) : (
                <span className="truncate">{highlight(item.sessionTitle)}</span>
              )}
            </span>
          )}
        </div>

        {/* 第 1 行右侧定宽 4 列性能与上下文（总宽 296px，与第 2 行右侧网格严格上下齐平） */}
        <div className="flex items-center justify-end gap-2 shrink-0 font-mono text-[11.5px] tabular-nums whitespace-nowrap">
          {renderTimingCells('hidden @[740px]:block')}

          <div className="w-[54px] pl-1 border-l border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] flex items-center justify-end shrink-0">
            {contextTokens > 0 ? (
              <ContextUsageIndicator
                contextTokens={contextTokens}
                contextLimit={item.contextLimitProfile}
                breakdown={item.contextBreakdown}
                size="sm"
                hideRing={false}
                className="flex-row-reverse !px-1 !py-0.5 rounded-lg hover:bg-[var(--md-sys-color-surface-variant)]/80"
              >
                <span className={`w-[32px] text-right font-mono text-[11.5px] font-bold tabular-nums leading-none ${pctToneColor}`}>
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

      {/* 第 2 行：模型（仅非聚落模式下在此行）与策略/账号（前项可省略，实际账号高亮优先）；右侧锁定 296px 与第 1 行齐平 */}
      {showSecondRow && (
        <div
          className={`mt-1 flex flex-col @[740px]:flex-row @[740px]:items-center @[740px]:justify-between gap-y-1 @[740px]:gap-x-3 min-w-0 font-mono text-[11.5px] tabular-nums ${
            showSpineOrDot ? 'pl-[16px]' : ''
          }`}
        >
          {/* 左侧：[非聚落时: 请求模型 -> 实际模型 ·] 策略 · 宿主账号(可省略) -> 实际账号(高亮优先) */}
          <div className="flex items-center flex-wrap @[740px]:flex-nowrap gap-x-1.5 gap-y-0.5 min-w-0 flex-1 overflow-hidden">
            {showModelInSecondRow && modelRouteNode}

            {(item.strategyLabel || accountLabel) && (
              <>
                {showModelInSecondRow && (
                  <span className="text-[var(--studio-text-muted)] shrink-0">·</span>
                )}
                {item.strategyLabel && (
                  <span className="font-sans text-[11px] font-semibold px-1.5 py-[0.5px] rounded bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_90%,var(--md-sys-color-outline-variant)_14%)] text-[var(--studio-text-primary)] shrink-0">
                    {item.strategyLabel}
                  </span>
                )}
                {accountLabel && (
                  showRelayedHost ? (
                    <>
                      <StudioTooltip
                        position="above"
                        maxWidth={520}
                        className="min-w-0 shrink overflow-hidden"
                        text={[item.accountTooltip, item.routingReasonTitle || item.routingReason].filter(Boolean).join('\n') || item.hostAccount || ''}
                      >
                        <span className="truncate text-[var(--studio-text-tertiary)]">
                          {item.hostAccount}
                        </span>
                      </StudioTooltip>
                      <span className="text-[var(--studio-text-muted)] shrink-0">→</span>
                      <StudioTooltip
                        position="above"
                        maxWidth={520}
                        className="shrink-0 max-w-[240px] @[1200px]:max-w-[320px] overflow-hidden"
                        text={[item.accountTooltip, item.routingReasonTitle || item.routingReason].filter(Boolean).join('\n') || accountLabel}
                      >
                        <span className="truncate font-semibold text-[var(--studio-status-success)]">
                          {accountLabel}
                        </span>
                      </StudioTooltip>
                    </>
                  ) : (
                    <StudioTooltip
                      position="above"
                      maxWidth={520}
                      className="shrink-0 max-w-[240px] @[1200px]:max-w-[320px] overflow-hidden"
                      text={[item.accountTooltip, item.routingReasonTitle || item.routingReason].filter(Boolean).join('\n') || accountLabel}
                    >
                      <span className="truncate font-semibold text-[var(--studio-status-success)]">
                        {accountLabel}
                      </span>
                    </StudioTooltip>
                  )
                )}
              </>
            )}
          </div>

          {/* 右侧：输入/输出 · 缓存 · 费用（大窗锁定 296px 三列网格与第 1 行齐平；小窗跳过空占位无缝折行） */}
          {(hasAnyUsage || hasFirstToken || hasTps) && (
            <div
              className="flex flex-wrap items-center gap-x-2.5 gap-y-0.5 @[740px]:grid @[740px]:grid-cols-[124px_102px_54px] @[740px]:gap-x-2 @[740px]:gap-y-0 @[740px]:shrink-0 @[740px]:text-right whitespace-nowrap"
              title={item.tokenTooltip}
            >
              {ioNode ? <div className="truncate">{ioNode}</div> : <div className="hidden @[740px]:block" />}
              {cacheNode ? <div className="truncate">{cacheNode}</div> : <div className="hidden @[740px]:block" />}
              {costNode ? <div className="truncate">{costNode}</div> : <div className="hidden @[740px]:block" />}
              {hasFirstToken && (
                <span className="@[560px]:hidden">
                  <span className="font-sans text-[10px] text-[var(--studio-text-muted)] mr-0.5">
                    {en ? 'TTFT' : '首字'}
                  </span>
                  <strong className={`font-bold ${firstTone}`}>{compactDuration(firstTokenMs)}</strong>
                </span>
              )}
              {hasTps && (
                <span className="@[740px]:hidden">
                  <span className="font-sans text-[10px] text-[var(--studio-text-muted)] mr-0.5">
                    {en ? 'TPS' : '速率'}
                  </span>
                  <span className="font-semibold text-[var(--studio-text-info)]">
                    {Math.round(item.tokensPerSecond!)} t/s
                  </span>
                </span>
              )}
            </div>
          )}
        </div>
      )}

      {/* 可选错误说明条 */}
      {item.errorMessage?.trim() && (
        <div
          className={`mt-1.5 ${
            showSpineOrDot ? 'ml-[16px]' : ''
          } line-clamp-2 break-all rounded-md border border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] px-2.5 py-1 font-mono text-[11.5px] font-medium text-[var(--studio-badge-error-fg)]`}
        >
          {highlight(item.errorMessage)}
        </div>
      )}
    </div>
  );

  if (variant === 'clustered' || variant === 'timeline') {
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
      className={`dispatch-table-row group relative select-text ${
        clickable ? 'cursor-pointer' : ''
      }`}
    >
      <div
        className={`@container w-full rounded-xl border bg-[var(--md-sys-color-surface)] shadow-2xs transition-all duration-150 overflow-hidden ${
          isSelected
            ? 'ring-2 ring-[var(--md-sys-color-primary)] border-[var(--md-sys-color-primary)]'
            : isError
              ? 'border-[var(--studio-badge-error-border)]'
              : item.sessionId
                ? 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] hover:border-[var(--md-sys-color-primary)]/45'
                : 'border-dashed border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_75%,transparent)] hover:border-[var(--md-sys-color-primary)]/45'
        }`}
      >
        {rowContent}
      </div>
    </div>
  );
};

export const ActivityStreamRow = React.memo(ActivityStreamRowComponent);
