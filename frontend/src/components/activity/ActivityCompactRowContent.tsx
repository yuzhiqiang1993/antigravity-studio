import React from 'react';
import { StudioTooltip } from '../ui/StudioTooltip';
import { ResolvedAccountTierBadge } from '../shared/ResolvedAccountTierBadge';
import type { ActivityStreamRowItem } from '../../domain/activity/streamRowBuilders';
import {
  ActivityActionBadgeGroup,
  activityActionBadgeProps,
  ActivityContextCell,
  ActivityErrorBanner,
  ActivityTimelineSpine,
  ActivityTimelineTimeCell,
} from './ActivityRowCells';
import {
  buildCompactRowTooltips,
  compactDuration,
  formatCacheHitPct,
  type ActivityRowFrameProps,
  type ActivityRowVisualMeta,
} from './activityRowPresentation';
import {
  resolveCompactGridLayout,
  type CompactAccountWidthTier,
  type CompactActionWidthTier,
  type CompactRouteProfile,
} from './activityRowLayout';
import { visibleActivityResponseModel } from '../../domain/activity/activityRow';

interface ActivityCompactRowContentProps extends ActivityRowFrameProps {
  isClustered: boolean;
  hasDatePrefix?: boolean;
  compactActionTier: CompactActionWidthTier;
  compactRouteProfile: CompactRouteProfile;
  compactAccountTier: CompactAccountWidthTier;
  renderSessionTitleNode: (showClientPrefix: boolean) => React.ReactNode;
}

function CompactRouteValue({ tooltip, tone, maxWidth = 480, children }: {
  tooltip: string;
  tone: string;
  maxWidth?: number;
  children: React.ReactNode;
}) {
  if (!children) return <span className="font-mono text-[13px] text-[var(--studio-text-muted)]">—</span>;
  return (
    <StudioTooltip position="above" maxWidth={maxWidth} className="min-w-0 shrink overflow-hidden" text={tooltip}>
      <span className={`truncate font-mono text-[13px] font-semibold ${tone}`}>{children}</span>
    </StudioTooltip>
  );
}

function CompactModelValue({ item, meta, tooltip, highlight }: {
  item: ActivityStreamRowItem;
  meta: ActivityRowVisualMeta;
  tooltip: string;
  highlight: (text: string) => React.ReactNode;
}) {
  if (!meta.activeModel) {
    return <span className="font-mono text-[13px] text-[var(--studio-text-muted)]">—</span>;
  }
  const response = visibleActivityResponseModel(item);

  return (
    <StudioTooltip position="above" maxWidth={480} className="min-w-0 max-w-full overflow-hidden" text={tooltip}>
      <span
        tabIndex={0}
        aria-description={tooltip}
        className="inline-flex min-w-0 max-w-full items-baseline font-mono text-[13px]"
      >
        <span className="shrink-0 max-w-full truncate font-semibold text-[var(--studio-text-accent)]">
          {highlight(meta.activeModel)}
        </span>
        {response && (
          <span className="hidden @[256px]/model:inline-flex min-w-0 flex-1 items-baseline overflow-hidden pl-1 text-[12px] font-medium text-[var(--studio-text-tertiary)]">
            <span className="mr-1 shrink-0 text-[var(--studio-text-muted)]">→</span>
            <span className="truncate">{highlight(response)}</span>
          </span>
        )}
      </span>
    </StudioTooltip>
  );
}

function CompactAccountValue({ item, meta, tooltip, showByokBadge }: {
  item: ActivityStreamRowItem;
  meta: ActivityRowVisualMeta;
  tooltip: string;
  showByokBadge: boolean;
}) {
  const tone = item.isOfficial
    ? 'text-[var(--studio-status-success)]'
    : 'text-[var(--studio-text-primary)]';
  return (
    <div className="inline-flex min-w-0 max-w-full items-center gap-1.5">
      <CompactRouteValue tooltip={tooltip} tone={tone} maxWidth={520}>
        {meta.accountLabel}
      </CompactRouteValue>
      {item.isOfficial && meta.accountLabel && (item.routedAccountId || item.routedAccountRaw) && (
        <ResolvedAccountTierBadge
          accountId={item.routedAccountId}
          email={item.routedAccountRaw}
          size="xs"
        />
      )}
      {showByokBadge && (
        <span className="inline-flex shrink-0 items-center rounded border px-1.5 py-[0.5px] font-sans text-[11px] font-semibold leading-tight studio-badge-neutral select-none">
          BYOK
        </span>
      )}
    </div>
  );
}

function CompactMetrics({ item, meta, tooltip }: {
  item: ActivityStreamRowItem;
  meta: ActivityRowVisualMeta;
  tooltip: string;
}) {
  return (
    <>
      {/* 首字耗时 */}
      <StudioTooltip position="above" maxWidth={460} className="flex justify-end" text={tooltip}>
        <span className={`font-mono text-[13px] font-semibold tabular-nums whitespace-nowrap ${meta.firstTone}`}>
          {meta.hasFirstToken ? compactDuration(meta.firstTokenMs!) : '—'}
        </span>
      </StudioTooltip>

      {/* 会话耗时 */}
      <StudioTooltip position="above" maxWidth={460} className="flex justify-end" text={tooltip}>
        <span className={`font-mono text-[13px] font-semibold tabular-nums whitespace-nowrap ${meta.durationTone}`}>
          {compactDuration(item.durationMs)}
        </span>
      </StudioTooltip>

      {/* 输出速率 */}
      <StudioTooltip position="above" maxWidth={460} className="flex justify-end" text={tooltip}>
        {meta.hasTps ? (
          <span className="font-mono text-[13px] font-semibold tabular-nums whitespace-nowrap text-[var(--studio-text-primary)]">
            {item.isSpeedEstimated ? '≈' : ''}
            {Math.round(item.tokensPerSecond!)}
            <span className="text-[11.5px] font-medium text-[var(--studio-text-tertiary)] ml-0.5">t/s</span>
          </span>
        ) : (
          <span className="font-mono text-[13px] text-[var(--studio-text-muted)]">—</span>
        )}
      </StudioTooltip>

      {/* 缓存命中率 */}
      <StudioTooltip position="above" maxWidth={460} className="flex justify-end" text={tooltip}>
        {meta.hasCacheHit ? (
          <span className={`font-mono text-[13px] font-semibold tabular-nums whitespace-nowrap ${meta.cacheHitTone}`}>
            {formatCacheHitPct(item.cacheHitPct!)}
          </span>
        ) : (
          <span className="font-mono text-[13px] text-[var(--studio-text-muted)]">—</span>
        )}
      </StudioTooltip>

      <div className="flex items-center justify-end shrink-0">
        <ActivityContextCell item={item} />
      </div>
    </>
  );
}

function compactRouteNodes({
  item, meta, language, isClustered, isFlatTimeline, compactRouteProfile, highlight,
}: ActivityCompactRowContentProps) {
  const { modelTooltipText, accountTooltipText, metricsTooltipText } = buildCompactRowTooltips(
    item,
    meta,
    language,
  );
  const isStandalone = !isClustered && !isFlatTimeline;
  const showByokBadge = Boolean(
    !item.isOfficial && meta.accountLabel && (compactRouteProfile === 'mixed' || isStandalone),
  );
  const compactModelNode = (
    <CompactModelValue item={item} meta={meta} tooltip={modelTooltipText} highlight={highlight} />
  );
  const compactAccountNode = (
    <CompactAccountValue
      item={item}
      meta={meta}
      tooltip={accountTooltipText}
      showByokBadge={showByokBadge}
    />
  );

  return { compactModelNode, compactAccountNode, metricsTooltipText };
}

export const ActivityCompactRowContent: React.FC<ActivityCompactRowContentProps> = (props) => {
  const {
    item,
    meta,
    s,
    searchTerm,
    isClustered,
    isFlatTimeline,
    embedded,
    hasTimelineSpine,
    isFirstInCluster,
    isLastInCluster,
    hasDatePrefix,
    compactActionTier,
    compactAccountTier,
    displayTime,
    timeTitle,
    showClusteredSubagentBadge,
    subagentBadgeLabel,
    subagentBadgeTooltip,
    renderSessionTitleNode,
  } = props;
  const { compactModelNode, compactAccountNode, metricsTooltipText } = compactRouteNodes(props);
  const effectiveHasDate = hasDatePrefix ?? item.mainTime.includes(' ');
  const {
    gridClass,
    gridStyle,
    rowColClass,
    sublineHideClass,
    sessionOrderClass,
  } = resolveCompactGridLayout(isClustered, effectiveHasDate, compactActionTier, compactAccountTier);

  return (
    <div className={`relative transition-colors duration-150 ${meta.rowSurfaceClass}`}>
      {isClustered && hasTimelineSpine && (
        <ActivityTimelineSpine
          isFirstInCluster={isFirstInCluster}
          isLastInCluster={isLastInCluster}
          centerY="23px"
        />
      )}

      <div
        style={gridStyle}
        className={`${isFlatTimeline && embedded ? 'px-4' : 'px-3.5'} py-[10px] min-h-[46px] flex flex-wrap items-center justify-between gap-x-2 gap-y-1.5 ${gridClass}`}
      >
        <ActivityTimelineTimeCell
          showDot={isClustered}
          displayTime={displayTime}
          title={timeTitle}
          spineDotClass={meta.spineDotClass}
          timeToneClass={meta.timeToneClass}
          pendingStatus={meta.isPending ? item.statusText : undefined}
        />
        <ActivityActionBadgeGroup
          {...activityActionBadgeProps({
            item, s, meta, hasTimeDot: isClustered, showClusteredSubagentBadge, subagentBadgeLabel, subagentBadgeTooltip,
          })}
        />

        {!isClustered && (
          <div className={`min-w-0 overflow-hidden ${sessionOrderClass}`}>
            {renderSessionTitleNode(true)}
          </div>
        )}

        <div className={`@container/model min-w-0 overflow-hidden ${rowColClass}`}>
          {compactModelNode}
        </div>

        <div className={`min-w-0 overflow-hidden ${rowColClass}`}>
          {compactAccountNode}
        </div>

        <CompactMetrics item={item} meta={meta} tooltip={metricsTooltipText} />
      </div>

      <div
        className={`flex items-center flex-wrap gap-x-2 gap-y-1 px-3.5 pb-2.5 text-[12.5px] font-mono ${
          isClustered ? 'pl-[34px]' : '@[660px]:pl-[86px]'
        } ${sublineHideClass}`}
      >
        {compactModelNode}
        <span className="text-[var(--studio-text-muted)] font-bold shrink-0">·</span>
        {compactAccountNode}
      </div>

      <ActivityErrorBanner
        errorMessage={item.errorMessage}
        searchTerm={searchTerm}
        spacingClass={`mx-3.5 mb-2.5 ${isClustered ? 'ml-[34px]' : ''}`}
        tone={meta.isCancelled || item.statusTone === 'neutral' ? 'neutral' : 'error'}
      />
    </div>
  );
};
