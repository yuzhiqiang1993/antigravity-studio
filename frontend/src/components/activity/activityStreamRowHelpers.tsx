import React from 'react';
import {
  AppWindow,
  Bot,
  Braces,
  Check,
  Code2,
  Copy,
  Monitor,
  Terminal,
  Zap,
} from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { ContextUsageIndicator } from '../ContextUsageIndicator';
import { StudioTooltip } from '../StudioTooltip';
import {
  formatContextTokensUpper,
  resolveContextUsage,
} from '../../utils/contextBreakdown';
import { EndpointBadge } from './EndpointBadge';
import { activityDuration, activityTokenLabel } from '../../domain/activity/activityRow';
import { maskActivitySessionId } from '../../domain/activity/displayPrivacy';
import type { ActivityStreamRowItem } from '../../domain/activity/streamRowBuilders';

export type CompactActionWidthTier = 'compact' | 'status' | 'subagent';

const COMPACT_ACTION_STYLE_MAP: Record<CompactActionWidthTier, React.CSSProperties> = {
  compact: {
    '--act-sm': '102px',
    '--act-md': '108px',
    '--act-lg': '114px',
    '--act-xl': '120px',
  } as React.CSSProperties,
  status: {
    '--act-sm': '120px',
    '--act-md': '128px',
    '--act-lg': '136px',
    '--act-xl': '142px',
  } as React.CSSProperties,
  subagent: {
    '--act-sm': '156px',
    '--act-md': '166px',
    '--act-lg': '174px',
    '--act-xl': '182px',
  } as React.CSSProperties,
};

/**
 * 判断行级动作区是否需要展示状态微标：
 * - 成功 200 不额外占宽；
 * - 进行中保留（以脉冲圆点展示）；
 * - 已有底部错误原因横幅时，隐藏「请求已取消」及非三位 HTTP 状态码的冗余文字标签（如「失败 (200)」），
 *   避免长文字徽章挤截主动作胶囊（如把「会话回复」挤成「会...」）；502/429 等短数字状态码仍保留。
 */
export function shouldShowActivityStatusBadge(
  item: Pick<ActivityStreamRowItem, 'statusTone' | 'statusCode' | 'statusText' | 'errorMessage'>,
): boolean {
  if (item.statusTone === 'pending') return true;
  if (item.statusTone === 'success' && item.statusCode === 200) return false;
  const hasErrorBanner = Boolean(item.errorMessage?.trim());
  if (hasErrorBanner) {
    if (item.statusTone === 'cancelled') return false;
    if (!/^\d{3}$/.test((item.statusText || '').trim())) return false;
  }
  return true;
}

/**
 * 根据组内/表内实际条目动态决定紧凑模式「动作」列档位，避免无子代理或无异常码时常驻大段留白。
 */
export function resolveCompactActionTier(
  items: readonly ActivityStreamRowItem[],
  isCluster: boolean,
): CompactActionWidthTier {
  let hasStatus = false;
  for (const item of items) {
    if (isCluster && item.isSubagent) {
      return 'subagent';
    }
    const hasWideStatusBadge = item.statusTone !== 'pending' && shouldShowActivityStatusBadge(item);
    const hasCheckpoint = Boolean(item.isCompressionTask && item.checkpointIndex != null);
    if ((item.retryCount ?? 0) > 0 || hasWideStatusBadge || hasCheckpoint) {
      hasStatus = true;
    }
  }
  return hasStatus ? 'status' : 'compact';
}

/**
 * 精简模式网格列定义与断点解析：静态 Tailwind 类名保证 v4 编译识别，动态动作列宽通过 CSS 变量按档位注入；
 * 平衡模型与账号占比，并为 1280px+ / 1520px+ 大窗口提供舒展的自适应列分布。
 */
export function resolveCompactGridLayout(
  isCluster: boolean,
  hasDatePrefix: boolean,
  actionTier: CompactActionWidthTier = 'status',
) {
  const effectiveTier = !isCluster && actionTier === 'subagent' ? 'status' : actionTier;
  const gridStyle = COMPACT_ACTION_STYLE_MAP[effectiveTier];

  if (isCluster) {
    return hasDatePrefix
      ? {
          gridClass:
            '@[880px]:grid @[880px]:items-center @[880px]:gap-x-2 @[1080px]:gap-x-2.5 @[1340px]:gap-x-3 @[1580px]:gap-x-4 @[1340px]:justify-between @[880px]:grid-cols-[120px_var(--act-sm)_minmax(112px,1.05fr)_minmax(120px,1fr)_48px_54px_58px_56px] @[1080px]:grid-cols-[124px_var(--act-md)_minmax(135px,1.05fr)_minmax(140px,1fr)_54px_60px_66px_62px] @[1340px]:grid-cols-[128px_var(--act-lg)_minmax(190px,280px)_minmax(190px,290px)_62px_68px_74px_68px] @[1580px]:grid-cols-[132px_var(--act-xl)_minmax(220px,340px)_minmax(220px,350px)_68px_74px_82px_72px]',
          gridStyle,
          headerColClass: '',
          rowColClass: 'hidden @[880px]:flex @[880px]:items-center',
          sublineHideClass: '@[880px]:hidden',
          sessionOrderClass: '',
        }
      : {
          gridClass:
            '@[820px]:grid @[820px]:items-center @[820px]:gap-x-2 @[1020px]:gap-x-2.5 @[1280px]:gap-x-3 @[1520px]:gap-x-4 @[1280px]:justify-between @[820px]:grid-cols-[76px_var(--act-sm)_minmax(112px,1.05fr)_minmax(120px,1fr)_48px_54px_58px_56px] @[1020px]:grid-cols-[80px_var(--act-md)_minmax(135px,1.05fr)_minmax(140px,1fr)_54px_60px_66px_62px] @[1280px]:grid-cols-[84px_var(--act-lg)_minmax(190px,280px)_minmax(190px,290px)_62px_68px_74px_68px] @[1520px]:grid-cols-[88px_var(--act-xl)_minmax(220px,340px)_minmax(220px,350px)_68px_74px_82px_72px]',
          gridStyle,
          headerColClass: '',
          rowColClass: 'hidden @[820px]:flex @[820px]:items-center',
          sublineHideClass: '@[820px]:hidden',
          sessionOrderClass: '',
        };
  }

  return hasDatePrefix
    ? {
        gridClass:
          '@[720px]:grid @[720px]:items-center @[720px]:gap-x-2 @[1180px]:gap-x-2.5 @[1400px]:gap-x-3.5 @[1620px]:gap-x-4 @[720px]:grid-cols-[106px_var(--act-sm)_minmax(120px,1fr)_48px_54px_58px_56px] @[960px]:grid-cols-[106px_var(--act-sm)_minmax(110px,1.25fr)_minmax(110px,0.95fr)_minmax(118px,0.9fr)_48px_54px_58px_56px] @[1180px]:grid-cols-[110px_var(--act-md)_minmax(145px,1.3fr)_minmax(135px,0.95fr)_minmax(140px,0.9fr)_54px_60px_66px_62px] @[1400px]:grid-cols-[114px_var(--act-lg)_minmax(200px,1.5fr)_minmax(160px,240px)_minmax(165px,245px)_60px_66px_74px_66px] @[1620px]:grid-cols-[118px_var(--act-xl)_minmax(260px,1.6fr)_minmax(180px,280px)_minmax(185px,285px)_66px_72px_80px_70px]',
        gridStyle,
        headerColClass: 'hidden @[960px]:block',
        rowColClass: 'hidden @[960px]:flex @[960px]:items-center',
        sublineHideClass: '@[960px]:hidden',
        sessionOrderClass: 'order-last w-full @[720px]:order-none @[720px]:w-auto',
      }
    : {
        gridClass:
          '@[660px]:grid @[660px]:items-center @[660px]:gap-x-2 @[1120px]:gap-x-2.5 @[1340px]:gap-x-3.5 @[1560px]:gap-x-4 @[660px]:grid-cols-[62px_var(--act-sm)_minmax(120px,1fr)_48px_54px_58px_56px] @[900px]:grid-cols-[62px_var(--act-sm)_minmax(110px,1.25fr)_minmax(110px,0.95fr)_minmax(118px,0.9fr)_48px_54px_58px_56px] @[1120px]:grid-cols-[66px_var(--act-md)_minmax(145px,1.3fr)_minmax(135px,0.95fr)_minmax(140px,0.9fr)_54px_60px_66px_62px] @[1340px]:grid-cols-[70px_var(--act-lg)_minmax(200px,1.5fr)_minmax(160px,240px)_minmax(165px,245px)_60px_66px_74px_66px] @[1560px]:grid-cols-[74px_var(--act-xl)_minmax(260px,1.6fr)_minmax(180px,280px)_minmax(185px,285px)_66px_72px_80px_70px]',
        gridStyle,
        headerColClass: 'hidden @[900px]:block',
        rowColClass: 'hidden @[900px]:flex @[900px]:items-center',
        sublineHideClass: '@[900px]:hidden',
        sessionOrderClass: 'order-last w-full @[660px]:order-none @[660px]:w-auto',
      };
}

export function formatCompactTimeLabel(mainTime: string): string {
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

export function compactDuration(ms: number): string {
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

export function buildSessionTitleHoverText(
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

export function resolveShortClientLabel(clientKind: string, clientLabel: string): string {
  if (clientKind === 'app' || clientKind === 'antigravity_app') return 'App';
  if (clientKind === 'cli' || clientKind === 'antigravity_cli') return 'CLI';
  if (clientKind === 'ide' || clientKind === 'antigravity_ide') return 'IDE';
  if (clientKind === 'vscode') return 'VSC';
  return clientLabel;
}

export interface ActivityRowVisualMeta {
  isPending: boolean;
  isError: boolean;
  isCancelled: boolean;
  firstTokenMs: number | null;
  hasFirstToken: boolean;
  firstTone: string;
  durationTone: string;
  hasIn: boolean;
  hasOut: boolean;
  hasTps: boolean;
  accountLabel: string | null | undefined;
  activeModel: string;
  showRelayedHost: boolean;
  isUpstreamDifferent: boolean;
  hasCacheCell: boolean;
  hasAnyUsage: boolean;
  spineDotClass: string;
  statusBadgeClass: string;
  rowSurfaceClass: string;
  timeToneClass: string;
  showStatusBadge: boolean;
}

/** 统一计算活动行状态语气、表面样式、路由摘要与遥测色阶。 */
export function resolveActivityRowVisualMeta(
  item: ActivityStreamRowItem,
  isSelected: boolean,
): ActivityRowVisualMeta {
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

  const showStatusBadge = shouldShowActivityStatusBadge(item);

  return {
    isPending,
    isError,
    isCancelled,
    firstTokenMs,
    hasFirstToken,
    firstTone,
    durationTone,
    hasIn,
    hasOut,
    hasTps,
    accountLabel,
    activeModel,
    showRelayedHost,
    isUpstreamDifferent,
    hasCacheCell,
    hasAnyUsage,
    spineDotClass,
    statusBadgeClass,
    rowSurfaceClass,
    timeToneClass,
    showStatusBadge,
  };
}

/** 组装精简模式悬停提示文案（模型路由 / 调度账号 / 遥测账本）。 */
export function buildCompactRowTooltips(
  item: ActivityStreamRowItem,
  meta: ActivityRowVisualMeta,
  en: boolean,
) {
  const modelTooltipText =
    meta.isUpstreamDifferent && item.upstreamModel
      ? `${en ? 'Model route' : '模型路由'}: ${item.displayModel} → ${item.upstreamModel}${item.modelTooltip ? `\n${item.modelTooltip}` : ''}`
      : item.modelTooltip || meta.activeModel || '';

  const accountChain = meta.showRelayedHost
    ? `${item.hostAccount} → ${meta.accountLabel}`
    : meta.accountLabel;
  const accountTooltipText = [
    item.strategyLabel ? `${en ? 'Dispatch' : '调度策略'}: ${item.strategyLabel}` : null,
    accountChain ? `${en ? 'Account' : '路由账号'}: ${accountChain}` : null,
    item.accountTooltip,
    item.routingReasonTitle || item.routingReason,
  ]
    .filter((v, idx, arr) => Boolean(v) && arr.indexOf(v) === idx)
    .join('\n');

  const ioText = [
    meta.hasIn ? `${en ? 'In' : '输入'} ${activityTokenLabel(item.inputTokens!)}` : null,
    meta.hasOut ? `${en ? 'Out' : '输出'} ${activityTokenLabel(item.outputTokens!)}` : null,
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
    meta.hasFirstToken ? compactDuration(meta.firstTokenMs!) : '—'
  } · ${en ? 'Duration' : '耗时'} ${compactDuration(item.durationMs)}${
    meta.hasTps ? ` · ${Math.round(item.tokensPerSecond!)} t/s` : ''
  }`;
  const usageLine = [ioText, cacheText, item.costLabel].filter(Boolean).join(' · ');
  const metricsTooltipText = [timingLine, usageLine, item.tokenTooltip]
    .filter((v, idx, arr) => Boolean(v) && arr.indexOf(v) === idx)
    .join('\n');

  return { modelTooltipText, accountTooltipText, metricsTooltipText };
}

export function buildDetailedAccountTooltip(item: ActivityStreamRowItem, fallback: string): string {
  return [item.accountTooltip, item.routingReasonTitle || item.routingReason].filter(Boolean).join('\n') || fallback;
}

/** 聚落内部细竖线时间轨。 */
export const ActivityTimelineSpine: React.FC<{
  isFirstInCluster: boolean;
  isLastInCluster: boolean;
  centerY: string;
}> = ({ isFirstInCluster, isLastInCluster, centerY }) => (
  <span
    aria-hidden="true"
    className="pointer-events-none absolute left-[18.75px] w-[1.5px] bg-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_80%,transparent)]"
    style={{
      top: isFirstInCluster ? centerY : 0,
      bottom: isLastInCluster ? `calc(100% - ${centerY})` : 0,
    }}
  />
);

export interface ActivityTimelineTimeCellProps {
  showDot: boolean;
  displayTime: string;
  title: string;
  spineDotClass: string;
  timeToneClass: string;
  dotContainerClassName?: string;
  plainClassName?: string;
}

/** compact / detailed 复用的 Timeline 圆点与时间展示单元。 */
export const ActivityTimelineTimeCell: React.FC<ActivityTimelineTimeCellProps> = ({
  showDot,
  displayTime,
  title,
  spineDotClass,
  timeToneClass,
  dotContainerClassName = '',
  plainClassName = '',
}) =>
  showDot ? (
    <div
      className={`relative z-10 flex items-center gap-2 shrink-0 ${dotContainerClassName ? `${dotContainerClassName} ` : ''}font-mono text-[12.5px] tabular-nums whitespace-nowrap`}
      title={title}
    >
      <span className={`size-[10px] rounded-full border-2 shrink-0 ml-[0.5px] ${spineDotClass}`} />
      <span className={timeToneClass}>{displayTime}</span>
    </div>
  ) : (
    <span
      className={`${plainClassName ? `${plainClassName} ` : ''}shrink-0 font-mono text-[12.5px] tabular-nums whitespace-nowrap ${timeToneClass}`}
      title={title}
    >
      {displayTime}
    </span>
  );

/** 上下文用量或总 Token 展示单元。 */
export const ActivityContextCell: React.FC<{ item: ActivityStreamRowItem }> = ({ item }) => {
  const contextTokens = item.contextTokens != null && item.contextTokens > 0 ? item.contextTokens : 0;
  const contextUsage = React.useMemo(
    () => (contextTokens > 0 ? resolveContextUsage(contextTokens, item.contextLimitProfile, item.contextBreakdown) : null),
    [contextTokens, item.contextLimitProfile, item.contextBreakdown],
  );

  if (contextTokens > 0) {
    const hasLimit = Boolean(contextUsage && contextUsage.contextLimit > 0);
    const totalPct = contextUsage?.totalPct ?? 0;
    const pctStr = hasLimit ? (totalPct >= 10 ? `${Math.round(totalPct)}%` : `${totalPct.toFixed(1)}%`) : '';
    const usedTokensUpper = formatContextTokensUpper(contextTokens);
    const pctToneColor = totalPct >= 90
      ? 'text-[var(--studio-text-error)]'
      : totalPct >= 75
        ? 'text-[var(--studio-text-warning)]'
        : 'text-[var(--studio-text-primary)]';

    return (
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
    );
  }

  if (item.totalTokens != null && item.totalTokens > 0) {
    return (
      <span className="text-[12px] font-semibold text-[var(--studio-text-muted)]">
        {activityTokenLabel(item.totalTokens)}
      </span>
    );
  }

  return <span className="text-[var(--studio-text-muted)]">—</span>;
};

/** 端点动作、检查点、状态与子代理徽章组合。 */
export const ActivityActionBadgeGroup: React.FC<{
  item: ActivityStreamRowItem;
  en: boolean;
  showStatusBadge: boolean;
  statusBadgeClass: string;
  showSubagentBadge?: boolean;
  subagentLabel?: string;
  subagentTooltip?: string;
}> = ({
  item,
  en,
  showStatusBadge,
  statusBadgeClass,
  showSubagentBadge = false,
  subagentLabel,
  subagentTooltip,
}) => {
  const subagentPill = showSubagentBadge ? (
    <span className="inline-flex shrink-0 items-center gap-0.5 rounded px-1.5 py-[1px] text-[11px] font-semibold border studio-badge-info select-none">
      <Bot size={10.5} className="shrink-0" />
      <span>{subagentLabel || (en ? 'Sub' : '子代理')}</span>
    </span>
  ) : null;

  return (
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
      {showStatusBadge &&
        (item.statusTone === 'pending' ? (
          <StudioTooltip
            position="above"
            maxWidth={240}
            className="inline-flex shrink-0 items-center"
            text={item.statusText}
          >
            <span
              role="status"
              aria-label={item.statusText}
              className="relative inline-flex size-4 shrink-0 items-center justify-center cursor-default"
            >
              <span
                aria-hidden="true"
                className="studio-dot-ripple absolute inline-flex size-[9px] rounded-full bg-[var(--studio-badge-active-dot)]"
              />
              <span
                aria-hidden="true"
                className="relative inline-flex size-[7px] rounded-full bg-[var(--studio-badge-active-dot)]"
              />
            </span>
          </StudioTooltip>
        ) : (
          <span
            className={`inline-flex items-center px-1.5 py-[1px] rounded border font-mono text-[11px] font-bold tabular-nums shrink-0 ${statusBadgeClass}`}
          >
            {item.statusText}
          </span>
        ))}
      {subagentPill &&
        (subagentTooltip ? (
          <StudioTooltip
            position="above"
            maxWidth={420}
            className="inline-flex shrink-0"
            text={subagentTooltip}
          >
            {subagentPill}
          </StudioTooltip>
        ) : (
          subagentPill
        ))}
    </div>
  );
};

/** 客户端图标 + 缩写标签 + 子代理徽章。 */
export const ActivityClientBadge: React.FC<{
  clientKind: string;
  clientLabel: string;
  shortClientLabel: string;
  isSubagent?: boolean;
  en: boolean;
  className: string;
}> = ({ clientKind, clientLabel, shortClientLabel, isSubagent, en, className }) => {
  const ClientIcon = clientSourceIcon(clientKind);
  return (
    <span
      className={`inline-flex items-center gap-1 shrink-0 font-semibold ${className}`}
      title={clientLabel}
    >
      <ClientIcon size={12.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
      <span>{shortClientLabel}</span>
      {isSubagent && (
        <span className="inline-flex shrink-0 items-center gap-0.5 rounded px-1 py-[1px] text-[10.5px] font-semibold border studio-badge-info">
          <Bot size={10} />
          {en ? 'Sub' : '子代理'}
        </span>
      )}
    </span>
  );
};

/** 带悬停提示的会话标题复制按钮（compact / detailed 共用）。 */
export const ActivitySessionCopyButton: React.FC<{
  sessionId: string;
  en: boolean;
  copied: boolean;
  isPrivacyMode?: boolean;
  sessionTitle?: string;
  hoverWorkspace?: string;
  titleNode: React.ReactNode;
  spanClassName?: string;
  onCopySessionId: (sessionId: string, e: React.MouseEvent) => void;
}> = ({
  sessionId,
  en,
  copied,
  isPrivacyMode,
  sessionTitle,
  hoverWorkspace,
  titleNode,
  spanClassName = '',
  onCopySessionId,
}) => (
  <StudioTooltip
    position="above"
    maxWidth={460}
    className="min-w-0 flex items-center overflow-hidden"
    text={buildSessionCopyTooltip(
      sessionId,
      en,
      copied,
      isPrivacyMode,
      sessionTitle,
      hoverWorkspace,
    )}
  >
    <button
      type="button"
      onClick={(e) => {
        e.stopPropagation();
        onCopySessionId(sessionId, e);
      }}
      className="inline-flex items-center gap-1 min-w-0 max-w-full text-left text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-accent)] transition-colors cursor-pointer group/title"
    >
      <span className={`truncate ${spanClassName}`}>{titleNode}</span>
      {copied ? (
        <Check size={12} className="shrink-0 text-[var(--studio-text-success)]" />
      ) : (
        <Copy
          size={11}
          className="shrink-0 opacity-0 group-hover/title:opacity-85 transition-opacity"
        />
      )}
    </button>
  </StudioTooltip>
);

/** 错误横幅（compact / detailed 共用）。 */
export const ActivityErrorBanner: React.FC<{
  errorMessage?: string | null;
  searchTerm: string;
  spacingClass: string;
}> = ({ errorMessage, searchTerm, spacingClass }) =>
  errorMessage?.trim() ? (
    <div
      className={`${spacingClass} line-clamp-2 break-all rounded-md border border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] px-3 py-1.5 font-mono text-[12.5px] font-medium text-[var(--studio-badge-error-fg)]`}
    >
      {highlightMatch(errorMessage, searchTerm)}
    </div>
  ) : null;
