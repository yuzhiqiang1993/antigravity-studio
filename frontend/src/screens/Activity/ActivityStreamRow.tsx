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
  accentColor?: string;
  sessionAnchor?: string;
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
  accentColor,
  sessionAnchor,
  onClick,
}) => {
  const ClientIcon = clientSourceIcon(item.clientKind);
  const StrategyIcon = strategyIcon(item.strategyLabel ? item.routingStrategy : null, item.isRelayed);
  const highlight = (text: string) => highlightMatch(text, searchTerm);
  const shortClientLabel =
    item.clientKind === 'antigravity_app'
      ? 'App'
      : item.clientKind === 'antigravity_cli'
        ? 'CLI'
        : item.clientKind === 'antigravity_ide'
          ? 'IDE'
          : item.clientLabel;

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
    <div className={`relative pl-4 pr-3.5 py-1.5 min-h-[36px] flex flex-col justify-center transition-colors duration-150 ${rowSurfaceClass}`}>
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

      <div className="flex items-center justify-between gap-2 min-w-0">
        {/* 左侧主叙事区：时间点 + 时间 + 动作徽标 + 状态码 + 路由差量/独立来源（单行不换行） */}
        <div className="flex items-center gap-2 min-w-0 flex-1 overflow-hidden whitespace-nowrap">
          {/* 时间节点与时间戳（留足 108px 完整展示 HH:MM:SS.mmm 不截断） */}
          <div className="relative z-10 flex items-center gap-1.5 shrink-0 w-[72px] @[860px]:w-[108px] font-mono text-xs tabular-nums">
            <span className={`size-[9px] rounded-full border-2 shrink-0 ml-[1px] ${spineDotClass}`} />
            <span className="text-[var(--studio-text-secondary)] font-medium">
              {item.mainTime}
              {item.millisPart && (
                <span className="hidden @[860px]:inline text-[10.5px] text-[var(--studio-text-muted)] font-normal">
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

          {/* 操作目标省略（具体内容在详情弹窗查看），仅保留进行中提示、独立行来源与路由差量 */}
          <div className="flex items-center gap-1.5 min-w-0 flex-1 overflow-hidden whitespace-nowrap">
            {isPending && (
              <span className="text-xs text-[var(--studio-text-muted)] truncate">
                {en ? 'Awaiting first token…' : '等待首字输出…'}
              </span>
            )}

            {variant === 'standalone' && sessionAnchor && (
              <span
                className="inline-flex shrink-0 items-center rounded px-1.5 py-[1px] font-mono text-[10.5px] font-bold select-none"
                style={{
                  color: accentColor || 'var(--studio-text-accent)',
                  backgroundColor: `color-mix(in srgb, ${accentColor || 'var(--md-sys-color-primary)'} 12%, transparent)`,
                }}
              >
                {sessionAnchor}
              </span>
            )}

            {variant === 'standalone' && (
              <span
                className="inline-flex items-center gap-1 text-[11px] px-1.5 py-[1px] rounded bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_50%,transparent)] text-[var(--studio-text-secondary)] font-medium shrink-0"
                title={[item.clientLabel, item.workspaceName, item.sessionTitle].filter(Boolean).join(' · ')}
              >
                <ClientIcon size={11} className="shrink-0 text-[var(--studio-icon-muted)]" />
                {shortClientLabel !== item.clientLabel ? (
                  <>
                    <span className="@[1140px]:hidden font-semibold text-[var(--studio-text-primary)]">{shortClientLabel}</span>
                    <span className="sr-only @[1140px]:not-sr-only font-semibold text-[var(--studio-text-primary)]">{item.clientLabel}</span>
                  </>
                ) : (
                  <span className="truncate max-w-[110px] font-semibold text-[var(--studio-text-primary)]">{item.clientLabel}</span>
                )}
                {item.workspaceName && (
                  <span className="hidden @[1180px]:inline-flex items-center gap-1 truncate max-w-[110px]">
                    <span className="text-[var(--studio-text-muted)]">·</span>
                    <Folder size={10.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
                    <span className="truncate">{highlight(item.workspaceName)}</span>
                  </span>
                )}
                {item.sessionTitle && (
                  <span className="hidden @[1220px]:inline-flex items-center gap-1 truncate max-w-[120px] font-semibold text-[var(--studio-text-primary)]">
                    <span className="text-[var(--studio-text-muted)]">·</span>
                    <MessageSquare size={10.5} className="shrink-0 text-[var(--studio-text-accent)]" />
                    <span className="truncate">{highlight(item.sessionTitle)}</span>
                  </span>
                )}
                {item.isSubagent && (
                  <span className="inline-flex shrink-0 items-center gap-0.5 rounded px-1 py-[1px] text-[10px] font-semibold border studio-badge-info">
                    <Bot size={9.5} />
                    {en ? 'Sub' : '子代理'}
                  </span>
                )}
              </span>
            )}

            {variant === 'standalone' && (item.strategyLabel || accountLabel) && (
              <StudioTooltip
                position="above"
                maxWidth={480}
                text={[item.accountTooltip, item.routingReasonTitle || item.routingReason].filter(Boolean).join('\n') || item.strategyLabel || accountLabel || ''}
              >
                <span className="sr-only @[1140px]:not-sr-only @[1140px]:inline-flex items-center gap-1 px-1.5 py-[1px] rounded border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_40%,transparent)] font-mono text-[11px] text-[var(--studio-text-secondary)] truncate max-w-[200px] shrink">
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
                <span className="inline-flex items-center gap-1 px-1.5 py-[1px] rounded bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_50%,transparent)] font-mono text-[11px] text-[var(--studio-text-secondary)] truncate max-w-[280px] shrink">
                  <Cpu size={10.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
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
                <span className="inline-flex items-center gap-1 px-1.5 py-[1px] rounded border studio-badge-warning font-mono text-[11px] truncate max-w-[240px] shrink-0">
                  {accountChanged && accountLabel && <span className="truncate font-semibold">{accountLabel}</span>}
                  {accountChanged && modelChanged && <span>·</span>}
                  {modelChanged && activeModel && <span className="truncate">{highlight(activeModel)}</span>}
                </span>
              </StudioTooltip>
            )}
          </div>
        </div>

        {/* 右侧定宽平铺遥测区（大窗口单行平铺，中小窗口由下方次级行承接次要指标） */}
        <div className="flex items-center gap-1.5 shrink-0 font-mono text-[11.5px] tabular-nums whitespace-nowrap">
          {/* 组 1：消耗与成本（仅渲染有效字段，避免空白 — 浪费空间，同时保证缓存数值完整不被截断） */}
          {(hasIn || hasOut || Boolean(item.compressionSummary) || (item.cacheHitPct != null && item.cacheHitPct > 0) || Boolean(item.costLabel)) && (
            <div
              className="hidden @[920px]:flex items-center justify-end gap-2.5 pr-2 border-r border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_55%,transparent)]"
              title={item.tokenTooltip}
            >
              {(hasIn || hasOut) && (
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
              )}

              {item.compressionSummary ? (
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
              ) : null}

              {item.costLabel && (
                <span
                  className="font-bold text-[var(--studio-text-accent)] cursor-help"
                  title={item.costTooltip}
                >
                  {item.costLabel}
                </span>
              )}
            </div>
          )}

          {/* 组 2：延迟与速率（先首字 → 再速率 → 后耗时） */}
          <div className="flex items-center justify-end gap-1.5 pr-1.5 @[920px]:pr-2 border-r border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_55%,transparent)]">
            {/* 首字耗时 */}
            <div
              className="hidden @[560px]:block w-[70px] text-right"
              title={en ? 'Time to first token (TTFT)' : '首字输出耗时 (TTFT)'}
            >
              <span className="font-sans text-[10.5px] text-[var(--studio-text-muted)] mr-0.5">
                {en ? 'TTFT' : '首字'}
              </span>
              <strong className={hasFirstToken ? `font-bold ${firstTone}` : 'font-medium text-[var(--studio-text-muted)]'}>
                {hasFirstToken ? compactDuration(firstTokenMs) : '—'}
              </strong>
            </div>

            {/* 生成速率 */}
            <div className="hidden @[920px]:block w-[68px] text-right truncate">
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

            {/* 请求总耗时 */}
            <div
              className="w-[70px] text-right"
              title={en ? 'Total duration' : '请求总耗时'}
            >
              <span className="font-sans text-[10.5px] text-[var(--studio-text-muted)] mr-0.5">
                {en ? 'Dur' : '耗时'}
              </span>
              <strong className={`font-bold ${durationTone}`}>
                {compactDuration(item.durationMs)}
              </strong>
            </div>
          </div>

          {/* 组 3：圆环右置固定的上下文水位指示器 */}
          <div className="w-[56px] flex items-center justify-end shrink-0">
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

      {/* 小/中窗口紧凑次级遥测行（< @[920px] 时自动展开为第 2 行，确保信息零丢失且不挤压） */}
      {(hasIn ||
        hasOut ||
        Boolean(item.costLabel) ||
        Boolean(item.compressionSummary) ||
        (item.cacheHitPct != null && item.cacheHitPct > 0) ||
        hasTps ||
        hasFirstToken ||
        (variant === 'standalone' && Boolean(item.strategyLabel || accountLabel))) && (
        <div className="flex @[920px]:hidden flex-wrap items-center gap-x-3 gap-y-1 pl-[20px] mt-1 text-[11px] font-mono tabular-nums text-[var(--studio-text-secondary)]">
          {variant === 'standalone' && (item.strategyLabel || accountLabel) && (
            <span className="inline-flex items-center gap-1 text-[var(--studio-text-secondary)]">
              {item.strategyLabel && <span>{item.strategyLabel}</span>}
              {item.strategyLabel && accountLabel && <span className="text-[var(--studio-text-muted)]">·</span>}
              {accountLabel && (
                <span className="font-medium text-[var(--studio-text-primary)]">
                  {showRelayedHost ? `${item.hostAccount} → ${accountLabel}` : accountLabel}
                </span>
              )}
            </span>
          )}
          {(hasIn || hasOut) && (
            <span>
              {hasIn && (
                <>
                  <span className="font-sans text-[10px] text-[var(--studio-text-muted)] mr-0.5">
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
                  <span className="font-sans text-[10px] text-[var(--studio-text-muted)] mr-0.5">
                    {en ? 'Out' : '输出'}
                  </span>
                  <strong className="font-semibold text-[var(--studio-text-primary)]">
                    {activityTokenLabel(item.outputTokens!)}
                  </strong>
                </>
              )}
            </span>
          )}
          {item.compressionSummary ? (
            <span className="font-semibold text-[var(--studio-text-info)]">{item.compressionSummary}</span>
          ) : item.cacheHitPct != null && item.cacheHitPct > 0 ? (
            <span>
              <span className="font-sans text-[10px] text-[var(--studio-text-muted)] mr-0.5">
                {en ? 'Cache' : '缓存'}
              </span>
              <span className="font-semibold text-[var(--studio-text-success)]">
                {Math.round(item.cacheHitPct)}%
              </span>
              {item.cacheReadTokens != null && item.cacheReadTokens > 0 && (
                <span>·{activityTokenLabel(item.cacheReadTokens)}</span>
              )}
            </span>
          ) : null}
          {item.costLabel && (
            <span className="font-bold text-[var(--studio-text-accent)]">{item.costLabel}</span>
          )}
          {hasFirstToken && (
            <span className="@[560px]:hidden">
              <span className="font-sans text-[10px] text-[var(--studio-text-muted)] mr-0.5">
                {en ? 'TTFT' : '首字'}
              </span>
              <strong className={`font-bold ${firstTone}`}>{compactDuration(firstTokenMs)}</strong>
            </span>
          )}
          {hasTps && (
            <span>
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
      className={`dispatch-table-row group relative select-text ${
        clickable ? 'cursor-pointer' : ''
      }`}
    >
      <div
        className={`@container relative w-full rounded-xl border bg-[var(--md-sys-color-surface)] shadow-2xs transition-all duration-150 overflow-hidden ${
          isSelected
            ? 'ring-2 ring-[var(--md-sys-color-primary)] border-[var(--md-sys-color-primary)]'
            : isError
              ? 'border-[var(--studio-badge-error-border)]'
              : sessionAnchor
                ? 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] hover:border-[var(--md-sys-color-primary)]/45'
                : 'border-dashed border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_75%,transparent)] hover:border-[var(--md-sys-color-primary)]/45'
        }`}
      >
        <span
          aria-hidden="true"
          className="pointer-events-none absolute left-0 top-0 bottom-0 w-[3px] z-10"
          style={
            accentColor
              ? item.isSubagent
                ? {
                    backgroundImage: `repeating-linear-gradient(to bottom, ${accentColor} 0 5px, transparent 5px 8px)`,
                  }
                : { backgroundColor: accentColor }
              : { backgroundColor: 'var(--studio-badge-neutral-dot)', opacity: 0.6 }
          }
        />
        {rowContent}
      </div>
    </div>
  );
};

export const ActivityStreamRow = React.memo(ActivityStreamRowComponent);
