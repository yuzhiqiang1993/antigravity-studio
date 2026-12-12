import type { CSSProperties } from 'react';
import type { ActivityStreamRowItem } from '../../domain/activity/streamRowBuilders';

export type CompactActionWidthTier = 'compact' | 'status' | 'subagent';
export type CompactRouteProfile = 'official' | 'byok' | 'mixed';
export type CompactAccountWidthTier = 'narrow' | 'medium' | 'wide';

export interface CompactRouteLayout {
  profile: CompactRouteProfile;
  accountTier: CompactAccountWidthTier;
}

const COMPACT_ACTION_STYLE_MAP: Record<CompactActionWidthTier, CSSProperties> = {
  compact: {
    '--act-sm': '102px',
    '--act-md': '108px',
    '--act-lg': '114px',
    '--act-xl': '120px',
  } as CSSProperties,
  status: {
    '--act-sm': '120px',
    '--act-md': '128px',
    '--act-lg': '136px',
    '--act-xl': '142px',
  } as CSSProperties,
  subagent: {
    '--act-sm': '156px',
    '--act-md': '166px',
    '--act-lg': '174px',
    '--act-xl': '182px',
  } as CSSProperties,
};

const routeTrackVars = (
  mdl: readonly [string, string, string, string],
  acc: readonly [string, string, string, string],
): CSSProperties => ({
  '--mdl-sm': mdl[0], '--mdl-md': mdl[1], '--mdl-lg': mdl[2], '--mdl-xl': mdl[3],
  '--acc-sm': acc[0], '--acc-md': acc[1], '--acc-lg': acc[2], '--acc-xl': acc[3],
} as CSSProperties);

const COMPACT_CLUSTER_ROUTE_TRACKS: Record<CompactAccountWidthTier, CSSProperties> = {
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

const COMPACT_TIMELINE_ROUTE_TRACKS: Record<CompactAccountWidthTier, CSSProperties> = {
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
      if (!isCluster) return 'status';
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
  let accountWidth = 0;
  let providerWidth = 0;
  for (const item of items) {
    if (item.isOfficial) {
      hasOfficial = true;
      const email = item.routedAccount?.trim();
      if (email) {
        const badgeWidth = item.routedAccountId || item.routedAccountRaw ? 5 : 0;
        accountWidth = Math.max(accountWidth, weightedCarrierLength(email) + badgeWidth);
      }
    } else {
      hasByok = true;
      const name = item.providerName?.trim();
      if (name) providerWidth = Math.max(providerWidth, weightedCarrierLength(name));
    }
  }

  const profile = hasByok ? (hasOfficial ? 'mixed' : 'byok') : 'official';
  if (!accountWidth && !providerWidth) {
    return { profile, accountTier: profile === 'byok' ? 'narrow' : 'medium' };
  }
  // 混合列表只为有名称的第三方服务商预留标记宽度。
  if (profile === 'mixed' && providerWidth) providerWidth += 6;
  const maxCarrierWidth = Math.max(accountWidth, providerWidth);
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
  } as CSSProperties;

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
