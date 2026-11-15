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
import type { ActivityListDensity } from './activityCluster';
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

/**
 * 精简模式网格列定义与断点解析：由表头与数据行共同消费，保证首字、耗时、速率与上下文严格齐平，
 * 并在跨天筛选带日期前缀（如 `11-14 23:37:26`）时自动加宽时间列防止折行。
 */
export function resolveCompactGridLayout(isCluster: boolean, hasDatePrefix: boolean) {
  if (isCluster) {
    return hasDatePrefix
      ? {
          gridClass:
            '@[880px]:grid @[880px]:items-center @[880px]:gap-x-2 @[1080px]:gap-x-3 @[880px]:grid-cols-[124px_148px_minmax(96px,1fr)_minmax(130px,1.2fr)_56px_62px_66px_60px] @[1080px]:grid-cols-[132px_156px_minmax(135px,1.05fr)_minmax(155px,1.25fr)_64px_70px_74px_66px]',
          headerColClass: '',
          rowColClass: 'hidden @[880px]:flex @[880px]:items-center',
          sublineHideClass: '@[880px]:hidden',
          sessionOrderClass: '',
        }
      : {
          gridClass:
            '@[820px]:grid @[820px]:items-center @[820px]:gap-x-2 @[1020px]:gap-x-3 @[820px]:grid-cols-[78px_148px_minmax(96px,1fr)_minmax(130px,1.2fr)_56px_62px_66px_60px] @[1020px]:grid-cols-[84px_156px_minmax(135px,1.05fr)_minmax(155px,1.25fr)_64px_70px_74px_66px]',
          headerColClass: '',
          rowColClass: 'hidden @[820px]:flex @[820px]:items-center',
          sublineHideClass: '@[820px]:hidden',
          sessionOrderClass: '',
        };
  }

  return hasDatePrefix
    ? {
        gridClass:
          '@[720px]:grid @[720px]:items-center @[720px]:gap-x-2 @[1180px]:gap-x-3 @[720px]:grid-cols-[108px_148px_minmax(100px,1fr)_56px_60px_64px_60px] @[960px]:grid-cols-[108px_148px_minmax(100px,1fr)_minmax(112px,0.88fr)_minmax(130px,1.06fr)_54px_58px_62px_58px] @[1180px]:grid-cols-[116px_156px_minmax(130px,1.1fr)_minmax(130px,0.92fr)_minmax(155px,1.12fr)_64px_70px_74px_66px]',
        headerColClass: 'hidden @[960px]:block',
        rowColClass: 'hidden @[960px]:flex @[960px]:items-center',
        sublineHideClass: '@[960px]:hidden',
        sessionOrderClass: 'order-last w-full @[720px]:order-none @[720px]:w-auto',
      }
    : {
        gridClass:
          '@[660px]:grid @[660px]:items-center @[660px]:gap-x-2 @[1120px]:gap-x-3 @[660px]:grid-cols-[64px_148px_minmax(100px,1fr)_56px_60px_64px_60px] @[900px]:grid-cols-[64px_148px_minmax(100px,1fr)_minmax(112px,0.88fr)_minmax(130px,1.06fr)_54px_58px_62px_58px] @[1120px]:grid-cols-[70px_156px_minmax(130px,1.1fr)_minmax(130px,0.92fr)_minmax(155px,1.12fr)_64px_70px_74px_66px]',
        headerColClass: 'hidden @[900px]:block',
        rowColClass: 'hidden @[900px]:flex @[900px]:items-center',
        sublineHideClass: '@[900px]:hidden',
        sessionOrderClass: 'order-last w-full @[660px]:order-none @[660px]:w-auto',
      };
}

function formatCompactTimeLabel(mainTime: string): string {
  const m = /^(\d{4})-(\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})$/.exec(mainTime.trim());
  return m ? m[2] : mainTime;
}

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

/** 构造鼠标移入会话标题时的统一悬停提示（显示完整标题、项目与可复制会话 ID） */
export function buildSessionCopyTooltip(
  sessionId: string,
  en: boolean,
  copied: boolean,
  isPrivacy?: boolean,
  sessionTitle?: string,
  workspaceName?: string,
): string {
  if (copied) {
    return en ? 'Copied to clipboard' : '已复制';
  }
  const maskedId = isPrivacy ? maskActivitySessionId(sessionId, true) : sessionId;
  const lines: string[] = [];
  if (sessionTitle?.trim()) {
    lines.push(sessionTitle.trim());
  }
  if (workspaceName?.trim()) {
    lines.push(`${en ? 'Project' : '项目'}: ${workspaceName.trim()}`);
  }
  lines.push(`${en ? 'Click to copy session ID' : '点击复制会话 ID'}\nID: ${maskedId}`);
  return lines.join('\n');
}

function buildSessionTitleHoverText(
  sessionTitle?: string,
  workspaceName?: string,
  en?: boolean,
): string {
  return [
    sessionTitle?.trim(),
    workspaceName?.trim() ? `${en ? 'Project' : '项目'}: ${workspaceName.trim()}` : null,
  ]
    .filter(Boolean)
    .join('\n');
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
   * 聚落时间线模式（组内带时间轴）、时间流水模式（扁平表格行）或独立卡片模式
   */
  variant?: 'clustered' | 'standalone' | 'timeline';
  density?: ActivityListDensity;
  hasDatePrefix?: boolean;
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
 * 调用记录列表单行组件：
 * - 完整模式 (`detailed`): 增大字号至 12.5px-13px、拉开双行间距并提升对比度，保留完整模型映射、调度策略与 Token/费用账本；
 * - 精简模式 (`compact`): 46px 单行表格式对齐展示核心状态（时间/动作/[会话]/实际模型/实际账号/耗时/速率/上下文），隐藏的调度过程通过悬停 Tooltip 与点击弹窗保留。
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
  density = 'compact',
  hasDatePrefix,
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
  const isClustered = variant === 'clustered';
  const isFlatTimeline = variant === 'timeline';
  const isCompact = density === 'compact';
  const showSourceAndRoute = variant === 'standalone' || isFlatTimeline;
  const showSpineOrDot = isClustered || (!isCompact && variant === 'standalone');
  const showModelOnFirstRow = isClustered;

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

  const timeToneClass = isPending
    ? 'text-[var(--studio-text-accent)] font-semibold'
    : isError
      ? 'text-[var(--studio-text-error)] font-semibold'
      : 'text-[var(--studio-text-secondary)] font-medium';
  const showStatusBadge = !(item.statusTone === 'success' && item.statusCode === 200);

  const contextCellNode =
    contextTokens > 0 ? (
      <ContextUsageIndicator
        contextTokens={contextTokens}
        contextLimit={item.contextLimitProfile}
        breakdown={item.contextBreakdown}
        size="sm"
        hideRing={false}
        className="flex-row-reverse !px-1 !py-0.5 rounded-lg hover:bg-[var(--md-sys-color-surface-variant)]/80"
      >
        <span className={`min-w-[34px] text-right font-mono text-[12.5px] font-bold tabular-nums leading-none ${pctToneColor}`}>
          {hasLimit ? pctStr : usedTokensUpper}
        </span>
      </ContextUsageIndicator>
    ) : item.totalTokens != null && item.totalTokens > 0 ? (
      <span className="text-[12px] font-semibold text-[var(--studio-text-muted)]">
        {activityTokenLabel(item.totalTokens)}
      </span>
    ) : (
      <span className="text-[var(--studio-text-muted)]">—</span>
    );

  const actionGroupNode = (
    <div className="flex items-center gap-1 min-w-0 max-w-full overflow-hidden">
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
      {showStatusBadge && (
        <span
          className={`inline-flex items-center px-1.5 py-[1px] rounded border font-mono text-[11px] font-bold tabular-nums shrink-0 ${statusBadgeClass}`}
        >
          {item.statusText}
        </span>
      )}
    </div>
  );

  const sessionTitleButtonNode = (showClientPrefix: boolean) => {
    const titleContent = item.sessionTitle ? (
      highlight(item.sessionTitle)
    ) : showClientPrefix ? null : (
      <span className="text-[var(--studio-text-tertiary)]">
        {en ? 'Untitled session' : '未命名会话'}
      </span>
    );
    if (!titleContent && !showClientPrefix) return null;

    const hoverWorkspace = showClientPrefix ? item.workspaceName : undefined;
    const plainTitleTooltip = buildSessionTitleHoverText(item.sessionTitle, hoverWorkspace, en);

    const titleTrigger =
      item.sessionId && onCopySessionId && titleContent ? (
        <StudioTooltip
          position="above"
          maxWidth={460}
          className="min-w-0 flex items-center overflow-hidden"
          text={buildSessionCopyTooltip(
            item.sessionId,
            en,
            copiedSessionId === item.sessionId,
            item.isPrivacyMode,
            item.sessionTitle,
            hoverWorkspace,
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
            <span className="truncate font-medium">{titleContent}</span>
            {copiedSessionId === item.sessionId ? (
              <Check size={12} className="shrink-0 text-[var(--studio-text-success)]" />
            ) : (
              <Copy
                size={11}
                className="shrink-0 opacity-0 group-hover/title:opacity-85 transition-opacity"
              />
            )}
          </button>
        </StudioTooltip>
      ) : titleContent ? (
        plainTitleTooltip ? (
          <StudioTooltip
            position="above"
            maxWidth={460}
            className="min-w-0 flex items-center overflow-hidden"
            text={plainTitleTooltip}
          >
            <span className="truncate text-[var(--studio-text-secondary)] font-medium">{titleContent}</span>
          </StudioTooltip>
        ) : (
          <span className="truncate text-[var(--studio-text-secondary)] font-medium">{titleContent}</span>
        )
      ) : null;

    return (
      <div className="flex items-center gap-1.5 min-w-0 overflow-hidden text-[12.5px]">
        {showClientPrefix && (
          <span
            className="inline-flex items-center gap-1 shrink-0 font-semibold text-[var(--studio-text-secondary)]"
            title={item.clientLabel}
          >
            <ClientIcon size={12.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
            <span>{shortClientLabel}</span>
            {item.isSubagent && (
              <span className="inline-flex shrink-0 items-center gap-0.5 rounded px-1 py-[1px] text-[10.5px] font-semibold border studio-badge-info">
                <Bot size={10} />
                {en ? 'Sub' : '子代理'}
              </span>
            )}
          </span>
        )}
        {titleTrigger && showClientPrefix && (
          <span className="text-[var(--studio-text-muted)] font-bold shrink-0">·</span>
        )}
        {titleTrigger}
      </div>
    );
  };

  const renderErrorBanner = (spacingClass: string) =>
    item.errorMessage?.trim() ? (
      <div
        className={`${spacingClass} line-clamp-2 break-all rounded-md border border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] px-3 py-1.5 font-mono text-[12.5px] font-medium text-[var(--studio-badge-error-fg)]`}
      >
        {highlight(item.errorMessage)}
      </div>
    ) : null;

  const renderCompactContent = () => {
    const modelTooltipText = isUpstreamDifferent && item.upstreamModel
      ? `${en ? 'Model route' : '模型路由'}: ${item.displayModel} → ${item.upstreamModel}${item.modelTooltip ? `\n${item.modelTooltip}` : ''}`
      : item.modelTooltip || activeModel || '';

    const accountChain = showRelayedHost
      ? `${item.hostAccount} → ${accountLabel}`
      : accountLabel;
    const accountTooltipText = [
      item.strategyLabel ? `${en ? 'Dispatch' : '调度策略'}: ${item.strategyLabel}` : null,
      accountChain ? `${en ? 'Account' : '路由账号'}: ${accountChain}` : null,
      item.accountTooltip,
      item.routingReasonTitle || item.routingReason,
    ]
      .filter((v, idx, arr) => Boolean(v) && arr.indexOf(v) === idx)
      .join('\n');

    const ioText = [
      hasIn ? `${en ? 'In' : '输入'} ${activityTokenLabel(item.inputTokens!)}` : null,
      hasOut ? `${en ? 'Out' : '输出'} ${activityTokenLabel(item.outputTokens!)}` : null,
    ]
      .filter(Boolean)
      .join(' / ');
    const cacheText = item.compressionSummary
      ? item.compressionSummary
      : item.cacheHitPct != null && item.cacheHitPct > 0
        ? `${en ? 'Cache' : '缓存'} ${Math.round(item.cacheHitPct)}%${
            item.cacheReadTokens != null && item.cacheReadTokens > 0
              ? `·${activityTokenLabel(item.cacheReadTokens)}`
              : ''
          }`
        : '';
    const timingLine = `${en ? 'TTFT' : '首字'} ${
      hasFirstToken ? compactDuration(firstTokenMs) : '—'
    } · ${en ? 'Duration' : '耗时'} ${compactDuration(item.durationMs)}${
      hasTps ? ` · ${Math.round(item.tokensPerSecond!)} t/s` : ''
    }`;
    const usageLine = [ioText, cacheText, item.costLabel].filter(Boolean).join(' · ');
    const metricsTooltipText = [timingLine, usageLine, item.tokenTooltip]
      .filter((v, idx, arr) => Boolean(v) && arr.indexOf(v) === idx)
      .join('\n');

    const isClusterCompact = isClustered;
    const effectiveHasDate = hasDatePrefix ?? item.mainTime.includes(' ');
    const displayTime = formatCompactTimeLabel(item.mainTime);
    const {
      gridClass,
      rowColClass,
      sublineHideClass,
      sessionOrderClass,
    } = resolveCompactGridLayout(isClusterCompact, effectiveHasDate);

    const compactModelNode = activeModel ? (
      <StudioTooltip position="above" maxWidth={480} className="min-w-0 shrink overflow-hidden" text={modelTooltipText}>
        <span className="truncate font-mono text-[13px] font-semibold text-[var(--studio-text-accent)]">
          {highlight(activeModel)}
        </span>
      </StudioTooltip>
    ) : (
      <span className="font-mono text-[13px] text-[var(--studio-text-muted)]">—</span>
    );

    const compactAccountNode = accountLabel ? (
      <StudioTooltip position="above" maxWidth={520} className="min-w-0 shrink overflow-hidden" text={accountTooltipText}>
        <span className="truncate font-mono text-[13px] font-semibold text-[var(--studio-status-success)]">
          {accountLabel}
        </span>
      </StudioTooltip>
    ) : (
      <span className="font-mono text-[13px] text-[var(--studio-text-muted)]">—</span>
    );

    const compactTimeInner = isClustered ? (
      <div
        className="relative z-10 flex items-center gap-2 shrink-0 font-mono text-[12.5px] tabular-nums whitespace-nowrap"
        title={item.dateTimeTitle || `${item.mainTime}${item.millisPart || ''}`}
      >
        <span className={`size-[10px] rounded-full border-2 shrink-0 ml-[0.5px] ${spineDotClass}`} />
        <span className={timeToneClass}>{displayTime}</span>
      </div>
    ) : (
      <span
        className={`shrink-0 font-mono text-[12.5px] tabular-nums whitespace-nowrap ${timeToneClass}`}
        title={item.dateTimeTitle || `${item.mainTime}${item.millisPart || ''}`}
      >
        {displayTime}
      </span>
    );

    return (
      <div className={`relative transition-colors duration-150 ${rowSurfaceClass}`}>
        {isClustered && hasTimelineSpine && (
          <span
            aria-hidden="true"
            className="pointer-events-none absolute left-[18.75px] w-[1.5px] bg-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_80%,transparent)]"
            style={{
              top: isFirstInCluster ? '23px' : 0,
              bottom: isLastInCluster ? 'calc(100% - 23px)' : 0,
            }}
          />
        )}

        <div className={`${isFlatTimeline && embedded ? 'px-4' : 'px-3.5'} py-[10px] min-h-[46px] flex flex-wrap items-center justify-between gap-x-2 gap-y-1.5 ${gridClass}`}>
          {compactTimeInner}
          {actionGroupNode}

          {!isClusterCompact && (
            <div className={`min-w-0 overflow-hidden ${sessionOrderClass}`}>
              {sessionTitleButtonNode(true)}
            </div>
          )}

          <div className={`min-w-0 overflow-hidden ${rowColClass}`}>
            {compactModelNode}
          </div>

          <div className={`min-w-0 overflow-hidden ${rowColClass}`}>
            {compactAccountNode}
          </div>

          {/* 首字耗时 */}
          <StudioTooltip
            position="above"
            maxWidth={460}
            className="flex justify-end"
            text={metricsTooltipText}
          >
            <span className={`font-mono text-[13px] font-semibold tabular-nums whitespace-nowrap ${firstTone}`}>
              {hasFirstToken ? compactDuration(firstTokenMs) : '—'}
            </span>
          </StudioTooltip>

          {/* 会话耗时 */}
          <StudioTooltip
            position="above"
            maxWidth={460}
            className="flex justify-end"
            text={metricsTooltipText}
          >
            <span className={`font-mono text-[13px] font-semibold tabular-nums whitespace-nowrap ${durationTone}`}>
              {compactDuration(item.durationMs)}
            </span>
          </StudioTooltip>

          {/* 输出速率 */}
          <StudioTooltip
            position="above"
            maxWidth={460}
            className="flex justify-end"
            text={metricsTooltipText}
          >
            {hasTps ? (
              <span className="font-mono text-[13px] font-semibold tabular-nums whitespace-nowrap text-[var(--studio-text-primary)]">
                {Math.round(item.tokensPerSecond!)}
                <span className="text-[11.5px] font-medium text-[var(--studio-text-tertiary)] ml-0.5">t/s</span>
              </span>
            ) : (
              <span className="font-mono text-[13px] text-[var(--studio-text-muted)]">—</span>
            )}
          </StudioTooltip>

          <div className="flex items-center justify-end shrink-0">{contextCellNode}</div>
        </div>

        <div
          className={`flex items-center flex-wrap gap-x-2 gap-y-1 px-3.5 pb-2.5 text-[12.5px] font-mono ${
            isClusterCompact ? 'pl-[34px]' : '@[660px]:pl-[86px]'
          } ${sublineHideClass}`}
        >
          {compactModelNode}
          <span className="text-[var(--studio-text-muted)] font-bold shrink-0">·</span>
          {compactAccountNode}
        </div>

        {renderErrorBanner(`mx-3.5 mb-2.5 ${isClustered ? 'ml-[34px]' : ''}`)}
      </div>
    );
  };

  const renderDetailedContent = () => {
    const ioNode =
    hasIn || hasOut ? (
      <span className="text-[var(--studio-text-secondary)]">
        {hasIn && (
          <>
            <span className="font-sans text-[12px] font-medium text-[var(--studio-text-tertiary)] mr-0.5">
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
            <span className="font-sans text-[12px] font-medium text-[var(--studio-text-tertiary)] mr-0.5">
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
      <Minimize2 size={11} className="shrink-0" />
      <span>{item.compressionSummary}</span>
    </span>
  ) : item.cacheHitPct != null && item.cacheHitPct > 0 ? (
    <span>
      <span className="font-sans text-[12px] font-medium text-[var(--studio-text-tertiary)] mr-0.5">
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

  // 统一遥测三列（顺序：首字耗时 -> 会话耗时 -> 速率），对齐放大字号与右侧定宽基线
  const renderTimingCells = (tpsVisibilityClass: string) => (
    <>
      <div
        className="hidden @[620px]:block w-[80px] text-right"
        title={en ? 'Time to first token (TTFT)' : '首字输出耗时 (TTFT)'}
      >
        <span className="font-sans text-[12px] font-medium text-[var(--studio-text-tertiary)] mr-0.5">
          {en ? 'TTFT' : '首字'}
        </span>
        <strong className={hasFirstToken ? `font-semibold ${firstTone}` : 'font-medium text-[var(--studio-text-muted)]'}>
          {hasFirstToken ? compactDuration(firstTokenMs) : '—'}
        </strong>
      </div>

      <div
        className="w-[80px] text-right"
        title={en ? 'Total duration' : '请求总耗时'}
      >
        <span className="font-sans text-[12px] font-medium text-[var(--studio-text-tertiary)] mr-0.5">
          {en ? 'Dur' : '耗时'}
        </span>
        <strong className={`font-semibold ${durationTone}`}>
          {compactDuration(item.durationMs)}
        </strong>
      </div>

      <div className={`${tpsVisibilityClass} w-[84px] text-right truncate`}>
        <span className="font-sans text-[12px] font-medium text-[var(--studio-text-tertiary)] mr-0.5">
          {en ? 'TPS' : '速率'}
        </span>
        {hasTps ? (
          <span className="font-semibold text-[var(--studio-text-info)]">
            {Math.round(item.tokensPerSecond!)}
            <span className="text-[11.5px] text-[var(--studio-text-tertiary)] font-normal ml-0.5">t/s</span>
          </span>
        ) : (
          <span className="text-[var(--studio-text-muted)]">—</span>
        )}
      </div>
    </>
  );

  const hasModelRoute = Boolean(item.displayModel || activeModel);
  const showModelInSecondRow = !showModelOnFirstRow && hasModelRoute;
  const showSecondRow =
    showModelInSecondRow || Boolean(item.strategyLabel || accountLabel) || hasAnyUsage || hasFirstToken || hasTps;

  // 提取可复用的模型路由片段（空间不足时优先压缩前缀请求模型，实际模型保留高可读优先级）
  const modelRouteNode = hasModelRoute ? (
    isUpstreamDifferent && item.upstreamModel ? (
      <>
        <StudioTooltip
          position="above"
          maxWidth={480}
          className="min-w-[24px] shrink-[99] overflow-hidden"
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
          className={`${showModelOnFirstRow ? 'min-w-0 shrink' : 'shrink-0'} max-w-[260px] @[1200px]:max-w-[340px] overflow-hidden`}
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
        className={`${showModelOnFirstRow ? 'min-w-0 shrink' : 'shrink-0'} max-w-[260px] @[1200px]:max-w-[340px] overflow-hidden`}
        text={item.modelTooltip || item.displayModel || activeModel}
      >
        <span className="truncate font-semibold text-[var(--studio-text-accent)]">
          {highlight(item.displayModel || activeModel)}
        </span>
      </StudioTooltip>
    )
  ) : null;

    return (
      <div
        className={`relative ${
        isFlatTimeline && embedded ? 'px-4 py-2.5' : 'px-3.5 py-2.5'
      } transition-colors duration-150 ${rowSurfaceClass}`}
    >
      {/* 聚落内部细竖线时间轨（端点锁定第 1 行圆点中心 y=22px） */}
      {showSpineOrDot && hasTimelineSpine && (
        <span
          aria-hidden="true"
          className="pointer-events-none absolute left-[18.75px] w-[1.5px] bg-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_80%,transparent)]"
          style={{
            top: isFirstInCluster ? '22px' : 0,
            bottom: isLastInCluster ? 'calc(100% - 22px)' : 0,
          }}
        />
      )}

      {/* 第 1 行：时间 · 动作 · [聚落模型 / 流水来源与会话] | 右侧 330px：首字/耗时/速率/上下文 */}
      <div className="flex items-center justify-between gap-2.5 min-w-0">
        <div className="flex items-center gap-2 min-w-0 flex-1 overflow-hidden whitespace-nowrap">
          {showSpineOrDot ? (
            <div
              className="relative z-10 flex items-center gap-2 shrink-0 min-w-[82px] font-mono text-[12.5px] tabular-nums whitespace-nowrap"
              title={item.dateTimeTitle || `${item.mainTime}${item.millisPart || ''}`}
            >
              <span className={`size-[10px] rounded-full border-2 shrink-0 ml-[0.5px] ${spineDotClass}`} />
              <span className={timeToneClass}>{formatCompactTimeLabel(item.mainTime)}</span>
            </div>
          ) : (
            <span
              className={`min-w-[64px] shrink-0 font-mono text-[12.5px] tabular-nums whitespace-nowrap ${timeToneClass}`}
              title={item.dateTimeTitle || `${item.mainTime}${item.millisPart || ''}`}
            >
              {formatCompactTimeLabel(item.mainTime)}
            </span>
          )}

          {actionGroupNode}

          {isPending && (
            <span className="hidden @[840px]:inline-flex items-center gap-1.5 text-[12.5px] text-[var(--studio-text-tertiary)] shrink-0">
              <span>{en ? 'Pending…' : '等待首字…'}</span>
              {(showModelOnFirstRow || showSourceAndRoute) && (
                <span className="text-[var(--studio-text-muted)] font-bold">·</span>
              )}
            </span>
          )}

          {showModelOnFirstRow && modelRouteNode && (
            <div className="inline-flex items-center gap-1.5 min-w-0 font-mono text-[12.5px] overflow-hidden">
              {modelRouteNode}
            </div>
          )}

          {showSourceAndRoute && (
            <span
              className="inline-flex items-center gap-1 shrink-0 font-semibold text-[12.5px] text-[var(--studio-text-primary)]"
              title={item.clientLabel}
            >
              <ClientIcon size={12.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
              <span>{shortClientLabel}</span>
              {item.isSubagent && (
                <span className="inline-flex shrink-0 items-center gap-0.5 rounded px-1 py-[1px] text-[10.5px] font-semibold border studio-badge-info">
                  <Bot size={10} />
                  {en ? 'Sub' : '子代理'}
                </span>
              )}
            </span>
          )}

          {showSourceAndRoute && item.workspaceName && (
            <span className="hidden @[780px]:inline-flex items-center gap-1.5 shrink min-w-0 text-[12.5px] text-[var(--studio-text-secondary)] font-medium max-w-[180px] truncate">
              <span className="text-[var(--studio-text-muted)] shrink-0">·</span>
              <span className="truncate">{highlight(item.workspaceName)}</span>
            </span>
          )}

          {showSourceAndRoute && item.sessionTitle && (
            <span className="hidden @[640px]:inline-flex items-center gap-1.5 min-w-0 text-[13px] text-[var(--studio-text-secondary)] overflow-hidden">
              <span className="text-[var(--studio-text-muted)] shrink-0">·</span>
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
                    item.sessionTitle,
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
                      <Check size={12} className="shrink-0 text-[var(--studio-text-success)]" />
                    ) : (
                      <Copy
                        size={11}
                        className="shrink-0 opacity-0 group-hover/title:opacity-85 transition-opacity"
                      />
                    )}
                  </button>
                </StudioTooltip>
              ) : (
                <StudioTooltip
                  position="above"
                  maxWidth={460}
                  className="min-w-0 flex items-center overflow-hidden"
                  text={item.sessionTitle}
                >
                  <span className="truncate">{highlight(item.sessionTitle)}</span>
                </StudioTooltip>
              )}
            </span>
          )}
        </div>

        {/* 第 1 行右侧定宽 4 列性能与上下文（对齐第 2 行 334px 网格） */}
        <div className="flex items-center justify-end gap-2.5 shrink-0 font-mono text-[12.5px] tabular-nums whitespace-nowrap">
          {renderTimingCells('hidden @[760px]:block')}

          <div className="min-w-[68px] pl-1.5 border-l border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] flex items-center justify-end shrink-0">
            {contextCellNode}
          </div>
        </div>
      </div>

      {/* 第 2 行：模型（仅非聚落模式下在此行）与策略/账号（前项优先压缩，实际账号高对比完整呈现）；右侧与第 1 行齐平 */}
      {showSecondRow && (
        <div
          className={`mt-1.5 flex flex-col @[780px]:flex-row @[780px]:items-center @[780px]:justify-between gap-y-1 @[780px]:gap-x-3 min-w-0 font-mono text-[12.5px] tabular-nums ${
            showSpineOrDot ? 'pl-[18px]' : ''
          }`}
        >
          <div className="flex items-center flex-wrap @[780px]:flex-nowrap gap-x-1.5 gap-y-0.5 min-w-0 flex-1 overflow-hidden">
            {showModelInSecondRow && modelRouteNode}

            {(item.strategyLabel || accountLabel) && (
              <>
                {showModelInSecondRow && (
                  <span className="text-[var(--studio-text-muted)] shrink-0">·</span>
                )}
                {item.strategyLabel && (
                  <span className="font-sans text-[12px] font-semibold px-2 py-[0.5px] rounded border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_52%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_86%,var(--md-sys-color-outline-variant)_14%)] text-[var(--studio-text-primary)] shrink-0">
                    {item.strategyLabel}
                  </span>
                )}
                {accountLabel && (
                  showRelayedHost ? (
                    <>
                      <StudioTooltip
                        position="above"
                        maxWidth={520}
                        className="min-w-[24px] shrink-[99] overflow-hidden"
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
                        className="shrink-0 max-w-[260px] @[1200px]:max-w-[340px] overflow-hidden"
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
                      className="shrink-0 max-w-[260px] @[1200px]:max-w-[340px] overflow-hidden"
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

          {/* 右侧：输入/输出 · 缓存 · 费用（大窗锁定 334px 三列网格与第 1 行齐平；小窗跳过空占位无缝折行） */}
          {(hasAnyUsage || hasFirstToken || hasTps) && (
            <div
              className="flex flex-wrap items-center gap-x-2.5 gap-y-0.5 @[780px]:grid @[780px]:grid-cols-[156px_112px_66px] @[780px]:gap-x-2 @[780px]:gap-y-0 @[780px]:shrink-0 @[780px]:text-right whitespace-nowrap"
              title={item.tokenTooltip}
            >
              {ioNode ? <div className="truncate">{ioNode}</div> : <div className="hidden @[780px]:block" />}
              {cacheNode ? <div className="truncate">{cacheNode}</div> : <div className="hidden @[780px]:block" />}
              {costNode ? <div className="truncate">{costNode}</div> : <div className="hidden @[780px]:block" />}
              {hasFirstToken && (
                <span className="@[620px]:hidden">
                  <span className="font-sans text-[11.5px] font-medium text-[var(--studio-text-tertiary)] mr-0.5">
                    {en ? 'TTFT' : '首字'}
                  </span>
                  <strong className={`font-semibold ${firstTone}`}>{compactDuration(firstTokenMs)}</strong>
                </span>
              )}
              {hasTps && (
                <span className="@[760px]:hidden">
                  <span className="font-sans text-[11.5px] font-medium text-[var(--studio-text-tertiary)] mr-0.5">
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

      {renderErrorBanner(`mt-2 ${showSpineOrDot ? 'ml-[18px]' : ''}`)}
      </div>
    );
  };

  const rowBody = isCompact ? renderCompactContent() : renderDetailedContent();

  if (isClustered || isFlatTimeline) {
    return (
      <div
        data-log-item="true"
        onClick={clickable ? onClick : undefined}
        aria-label={ariaLabel}
        className={`dispatch-table-row group relative select-text border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)] first:border-t-0 ${
          clickable ? 'cursor-pointer' : ''
        }`}
      >
        {rowBody}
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
        {rowBody}
      </div>
    </div>
  );
};

export const ActivityStreamRow = React.memo(ActivityStreamRowComponent);
