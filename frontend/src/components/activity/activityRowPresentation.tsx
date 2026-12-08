import { modelRouteDetails } from '../../domain/model/modelRouteDetails';
import React from 'react';
import { AppWindow, Braces, Code2, Monitor, Terminal, Zap } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { activityDuration, activityTokenLabel, visibleActivityResponseModel } from '../../domain/activity/activityRow';
export { visibleActivityResponseModel };
import { resolveSpeedReasonText } from '../../domain/activity/activityDetailHelpers';
import { maskActivitySessionId } from '../../domain/activity/displayPrivacy';
import type { ActivityStreamRowItem } from '../../domain/activity/streamRowBuilders';
import { translateMessage } from '../../i18n/lookup';
import type { I18nKey } from '../../i18n/types';

export type CompactActionWidthTier = 'compact' | 'status' | 'subagent';
export type CompactRouteProfile = 'official' | 'byok' | 'mixed';
export type CompactAccountWidthTier = 'narrow' | 'medium' | 'wide';

export interface CompactRouteLayout {
  profile: CompactRouteProfile;
  accountTier: CompactAccountWidthTier;
}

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

const routeTrackVars = (
  mdl: readonly [string, string, string, string],
  acc: readonly [string, string, string, string],
): React.CSSProperties => ({
  '--mdl-sm': mdl[0], '--mdl-md': mdl[1], '--mdl-lg': mdl[2], '--mdl-xl': mdl[3],
  '--acc-sm': acc[0], '--acc-md': acc[1], '--acc-lg': acc[2], '--acc-xl': acc[3],
} as React.CSSProperties);

const COMPACT_CLUSTER_ROUTE_TRACKS: Record<CompactAccountWidthTier, React.CSSProperties> = {
  narrow: routeTrackVars(
    ['minmax(132px,1fr)', 'minmax(164px,1fr)', 'minmax(196px,1fr)', 'minmax(224px,1fr)'],
    ['minmax(76px,108px)', 'minmax(84px,118px)', 'minmax(92px,128px)', 'minmax(100px,144px)'],
  ),
  medium: routeTrackVars(
    ['minmax(124px,1.22fr)', 'minmax(156px,1.32fr)', 'minmax(186px,1fr)', 'minmax(216px,1fr)'],
    ['minmax(116px,0.85fr)', 'minmax(136px,0.86fr)', 'minmax(156px,210px)', 'minmax(172px,232px)'],
  ),
  wide: routeTrackVars(
    ['minmax(122px,1fr)', 'minmax(160px,1.08fr)', 'minmax(188px,1.12fr)', 'minmax(216px,1.16fr)'],
    ['minmax(136px,1.08fr)', 'minmax(164px,1.08fr)', 'minmax(204px,1.18fr)', 'minmax(228px,1.2fr)'],
  ),
};

const COMPACT_TIMELINE_ROUTE_TRACKS: Record<CompactAccountWidthTier, React.CSSProperties> = {
  narrow: routeTrackVars(
    ['minmax(126px,1.12fr)', 'minmax(156px,1.18fr)', 'minmax(180px,1.15fr)', 'minmax(208px,1.18fr)'],
    ['minmax(76px,108px)', 'minmax(84px,118px)', 'minmax(92px,128px)', 'minmax(100px,140px)'],
  ),
  medium: routeTrackVars(
    ['minmax(116px,0.96fr)', 'minmax(144px,1fr)', 'minmax(168px,1.05fr)', 'minmax(192px,1.1fr)'],
    ['minmax(116px,0.9fr)', 'minmax(136px,0.92fr)', 'minmax(152px,198px)', 'minmax(168px,220px)'],
  ),
  wide: routeTrackVars(
    ['minmax(112px,0.92fr)', 'minmax(138px,0.96fr)', 'minmax(162px,1fr)', 'minmax(186px,1.05fr)'],
    ['minmax(128px,1.05fr)', 'minmax(160px,1.12fr)', 'minmax(192px,1.12fr)', 'minmax(216px,1.18fr)'],
  ),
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

function weightedCarrierLength(label: string): number {
  let width = 0;
  for (const ch of label) {
    width += ch.charCodeAt(0) > 0x7f ? 1.7 : 1;
  }
  return width;
}

/**
 * 按当前组/表实际通道来源（纯官方 / 纯三方 / 混用）与最长承接名长度，
 * 动态决定精简模式表头语义及「模型 / 账号或服务商」列宽档位。
 */
export function resolveCompactRouteLayout(
  items: readonly Pick<ActivityStreamRowItem, 'isOfficial' | 'routedAccount' | 'routedAccountId' | 'routedAccountRaw' | 'providerName'>[],
): CompactRouteLayout {
  let hasOfficial = false;
  let hasByok = false;
  for (const item of items) {
    if (item.isOfficial) hasOfficial = true;
    else hasByok = true;
  }
  const profile: CompactRouteProfile = hasOfficial && hasByok
    ? 'mixed'
    : hasByok && !hasOfficial
      ? 'byok'
      : 'official';

  let maxCarrierWidth = 0;
  let hasNonEmptyCarrier = false;
  for (const item of items) {
    const rawLabel = (item.isOfficial ? item.routedAccount : item.providerName)?.trim() || '';
    if (!rawLabel) continue;
    hasNonEmptyCarrier = true;
    let width = weightedCarrierLength(rawLabel);
    if (item.isOfficial && (item.routedAccountId || item.routedAccountRaw)) {
      width += 5;
    } else if (!item.isOfficial && profile === 'mixed') {
      width += 6;
    }
    if (width > maxCarrierWidth) maxCarrierWidth = width;
  }

  if (!hasNonEmptyCarrier) {
    return { profile, accountTier: profile === 'byok' ? 'narrow' : 'medium' };
  }
  const accountTier: CompactAccountWidthTier =
    maxCarrierWidth <= 12.5 ? 'narrow' : maxCarrierWidth <= 22 ? 'medium' : 'wide';
  return { profile, accountTier };
}

/**
 * 精简模式网格列定义与断点解析：静态 Tailwind 类名保证 v4 编译识别，
 * 动作列与「模型 / 账号或服务商」列按组内实际内容通过 CSS 变量动态分档，表头与所有行严格对齐。
 */
export function resolveCompactGridLayout(
  isCluster: boolean,
  hasDatePrefix: boolean,
  actionTier: CompactActionWidthTier = 'status',
  accountTier: CompactAccountWidthTier = 'wide',
) {
  const effectiveTier = !isCluster && actionTier === 'subagent' ? 'status' : actionTier;
  const routeTracks = isCluster
    ? COMPACT_CLUSTER_ROUTE_TRACKS[accountTier]
    : COMPACT_TIMELINE_ROUTE_TRACKS[accountTier];
  const gridStyle = {
    ...COMPACT_ACTION_STYLE_MAP[effectiveTier],
    ...routeTracks,
  } as React.CSSProperties;

  if (isCluster) {
    return hasDatePrefix
      ? {
          gridClass:
            '@[880px]:grid @[880px]:items-center @[880px]:gap-x-2 @[1080px]:gap-x-3 @[1340px]:gap-x-3.5 @[1580px]:gap-x-4 @[880px]:grid-cols-[120px_var(--act-sm)_var(--mdl-sm)_var(--acc-sm)_48px_54px_64px_46px_56px] @[1080px]:grid-cols-[124px_var(--act-md)_var(--mdl-md)_var(--acc-md)_58px_64px_74px_54px_64px] @[1340px]:grid-cols-[128px_var(--act-lg)_var(--mdl-lg)_var(--acc-lg)_64px_70px_80px_58px_68px] @[1580px]:grid-cols-[132px_var(--act-xl)_var(--mdl-xl)_var(--acc-xl)_70px_76px_88px_62px_72px]',
          gridStyle,
          headerColClass: '',
          rowColClass: 'hidden @[880px]:flex @[880px]:items-center',
          sublineHideClass: '@[880px]:hidden',
          sessionOrderClass: '',
        }
      : {
          gridClass:
            '@[820px]:grid @[820px]:items-center @[820px]:gap-x-2 @[1020px]:gap-x-3 @[1280px]:gap-x-3.5 @[1520px]:gap-x-4 @[820px]:grid-cols-[76px_var(--act-sm)_var(--mdl-sm)_var(--acc-sm)_48px_54px_64px_46px_56px] @[1020px]:grid-cols-[80px_var(--act-md)_var(--mdl-md)_var(--acc-md)_58px_64px_74px_54px_64px] @[1280px]:grid-cols-[84px_var(--act-lg)_var(--mdl-lg)_var(--acc-lg)_64px_70px_80px_58px_68px] @[1520px]:grid-cols-[88px_var(--act-xl)_var(--mdl-xl)_var(--acc-xl)_70px_76px_88px_62px_72px]',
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
          '@[720px]:grid @[720px]:items-center @[720px]:gap-x-2 @[1180px]:gap-x-2.5 @[1400px]:gap-x-3.5 @[1620px]:gap-x-4 @[720px]:grid-cols-[106px_var(--act-sm)_minmax(106px,1fr)_48px_54px_64px_46px_56px] @[960px]:grid-cols-[106px_var(--act-sm)_minmax(100px,1.22fr)_var(--mdl-sm)_var(--acc-sm)_48px_54px_64px_46px_56px] @[1180px]:grid-cols-[110px_var(--act-md)_minmax(132px,1.28fr)_var(--mdl-md)_var(--acc-md)_56px_62px_74px_52px_62px] @[1400px]:grid-cols-[114px_var(--act-lg)_minmax(180px,1.35fr)_var(--mdl-lg)_var(--acc-lg)_62px_68px_80px_56px_66px] @[1620px]:grid-cols-[118px_var(--act-xl)_minmax(220px,1.45fr)_var(--mdl-xl)_var(--acc-xl)_68px_74px_86px_60px_70px]',
        gridStyle,
        headerColClass: 'hidden @[960px]:block',
        rowColClass: 'hidden @[960px]:flex @[960px]:items-center',
        sublineHideClass: '@[960px]:hidden',
        sessionOrderClass: 'order-last w-full @[720px]:order-none @[720px]:w-auto',
      }
    : {
        gridClass:
          '@[660px]:grid @[660px]:items-center @[660px]:gap-x-2 @[1120px]:gap-x-2.5 @[1340px]:gap-x-3.5 @[1560px]:gap-x-4 @[660px]:grid-cols-[62px_var(--act-sm)_minmax(106px,1fr)_48px_54px_64px_46px_56px] @[900px]:grid-cols-[62px_var(--act-sm)_minmax(100px,1.22fr)_var(--mdl-sm)_var(--acc-sm)_48px_54px_64px_46px_56px] @[1120px]:grid-cols-[66px_var(--act-md)_minmax(132px,1.28fr)_var(--mdl-md)_var(--acc-md)_56px_62px_74px_52px_62px] @[1340px]:grid-cols-[70px_var(--act-lg)_minmax(180px,1.35fr)_var(--mdl-lg)_var(--acc-lg)_62px_68px_80px_56px_66px] @[1560px]:grid-cols-[74px_var(--act-xl)_minmax(220px,1.45fr)_var(--mdl-xl)_var(--acc-xl)_68px_74px_86px_60px_70px]',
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

export function formatCacheHitPct(pct: number): string {
  return pct === 0 ? '0%' : pct >= 10 ? `${Math.round(pct)}%` : `${pct.toFixed(1)}%`;
}

export function resolveCacheHitToneClass(pct: number | null | undefined): string {
  if (pct == null || !Number.isFinite(pct)) return 'text-[var(--studio-text-muted)]';
  if (pct >= 70) return 'text-[var(--studio-text-success)]';
  if (pct >= 30) return 'text-[var(--studio-text-primary)]';
  if (pct > 0) return 'text-[var(--studio-text-warning)]';
  return 'text-[var(--studio-text-tertiary)]';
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
  hasCacheHit: boolean;
  cacheHitTone: string;
  accountLabel: string | null | undefined;
  activeModel: string;
  showRelayedHost: boolean;
  hasCacheCell: boolean;
  hasAnyUsage: boolean;
  spineDotClass: string;
  statusBadgeClass: string;
  rowSurfaceClass: string;
  timeToneClass: string;
  showStatusBadge: boolean;
}

export interface ActivityRowFrameProps {
  item: ActivityStreamRowItem;
  meta: ActivityRowVisualMeta;
  en: boolean;
  searchTerm: string;
  isFlatTimeline: boolean;
  embedded: boolean;
  hasTimelineSpine: boolean;
  isFirstInCluster: boolean;
  isLastInCluster: boolean;
  displayTime: string;
  timeTitle: string;
  showClusteredSubagentBadge: boolean;
  subagentBadgeLabel: string;
  subagentBadgeTooltip?: string;
  highlight: (text: string) => React.ReactNode;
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
  const hasCacheHit = item.cacheHitPct != null && Number.isFinite(item.cacheHitPct);
  const cacheHitTone = resolveCacheHitToneClass(hasCacheHit ? item.cacheHitPct : null);

  const accountLabel = item.isOfficial ? item.routedAccount : item.providerName;
  const activeModel = item.displayModel;
  const showRelayedHost = Boolean(
    item.isOfficial &&
      item.isRelayed &&
      item.hostAccount &&
      item.routedAccount &&
      item.hostAccount !== item.routedAccount,
  );
  const hasCacheCell = Boolean(item.compressionSummary) || hasCacheHit;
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
    hasCacheHit,
    cacheHitTone,
    accountLabel,
    activeModel,
    showRelayedHost,
    hasCacheCell,
    hasAnyUsage,
    spineDotClass,
    statusBadgeClass,
    rowSurfaceClass,
    timeToneClass,
    showStatusBadge,
  };
}

export function buildRowSpeedTooltip(
  item: Pick<
    ActivityStreamRowItem,
    'tokensPerSecond' | 'isSpeedEstimated' | 'speedUnmeasurableReason' | 'generationDurationMs' | 'endToEndTps'
  >,
  en: boolean,
): string {
  const parts: string[] = [];
  const hasTps = item.tokensPerSecond != null && item.tokensPerSecond > 0;
  const windowSec =
    item.generationDurationMs != null && item.generationDurationMs > 0
      ? `${(item.generationDurationMs / 1000).toFixed(3)}s`
      : null;
  if (hasTps) {
    if (item.isSpeedEstimated) {
      parts.push(
        en
          ? `Estimated post-first-chunk delivery rate${windowSec ? ` · window ${windowSec}` : ''}`
          : `首块后交付速率估算${windowSec ? `，观测窗口 ${windowSec}` : ''}`,
      );
    } else {
      parts.push(
        en
          ? `Exact per-token decode speed${windowSec ? ` · post-TTFT window ${windowSec}` : ''}`
          : `精确逐 Token 解码速率${windowSec ? `，首字后窗口 ${windowSec}` : ''}`,
      );
    }
  } else if (item.speedUnmeasurableReason) {
    const lang = en ? 'en-US' : 'zh-CN';
    const reasonText = resolveSpeedReasonText(
      item.speedUnmeasurableReason,
      (key, fallback) => translateMessage(lang, key as I18nKey) || fallback,
    );
    parts.push(
      en
        ? `Stream rate unavailable (${reasonText})`
        : `流式速率不可测（${reasonText}）`,
    );
  }
  if (item.endToEndTps != null && item.endToEndTps > 0) {
    parts.push(
      `${en ? 'End-to-end effective rate' : '端到端有效速率'} ${item.endToEndTps.toFixed(1)} tok/s`,
    );
  }
  return parts.join(' · ');
}

/** 组装精简模式悬停提示文案（模型路由 / 调度账号 / 遥测账本）。 */
export function buildCompactRowTooltips(
  item: ActivityStreamRowItem,
  meta: ActivityRowVisualMeta,
  en: boolean,
) {
  const modelTooltipText = item.modelRoute ? modelRouteDetails(item.modelRoute, en) : meta.activeModel;

  const accountChain = meta.showRelayedHost
    ? `${item.hostAccount} → ${meta.accountLabel}`
    : meta.accountLabel;
  const accountTooltipText = [
    item.strategyLabel ? `${en ? 'Dispatch' : '调度策略'}: ${item.strategyLabel}` : null,
    accountChain
      ? `${item.isOfficial ? (en ? 'Account' : '路由账号') : (en ? 'Provider' : '服务商')}: ${accountChain}`
      : null,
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
    : meta.hasCacheHit
      ? `${en ? 'Cache' : '缓存'} ${formatCacheHitPct(item.cacheHitPct!)}${
          item.cacheReadTokens != null && item.cacheReadTokens > 0
            ? `·${activityTokenLabel(item.cacheReadTokens)}`
            : ''
        }`
      : '';
  const timingLine = `${en ? 'TTFT' : '首字'} ${
    meta.hasFirstToken ? compactDuration(meta.firstTokenMs!) : '—'
  } · ${en ? 'Duration' : '耗时'} ${compactDuration(item.durationMs)}${
    meta.hasTps ? ` · ${item.isSpeedEstimated ? '≈' : ''}${Math.round(item.tokensPerSecond!)} t/s` : ''
  }`;
  const speedDetailLine = buildRowSpeedTooltip(item, en);
  const usageLine = [ioText, cacheText, item.costLabel].filter(Boolean).join(' · ');
  const metricsTooltipText = [timingLine, speedDetailLine, usageLine, item.tokenTooltip]
    .filter((v, idx, arr) => Boolean(v) && arr.indexOf(v) === idx)
    .join('\n');

  return { modelTooltipText, accountTooltipText, metricsTooltipText };
}

export function buildDetailedAccountTooltip(item: ActivityStreamRowItem, fallback: string): string {
  return [item.accountTooltip, item.routingReasonTitle || item.routingReason].filter(Boolean).join('\n') || fallback;
}
