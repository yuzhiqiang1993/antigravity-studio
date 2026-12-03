import React from 'react';
import { StudioTooltip } from '../StudioTooltip';
import { ResolvedAccountTierBadge } from '../ResolvedAccountTierBadge';
import type { ActivityStreamRowItem } from '../../domain/activity/streamRowBuilders';
import {
  ActivityActionBadgeGroup,
  ActivityContextCell,
  ActivityErrorBanner,
  ActivityTimelineSpine,
  ActivityTimelineTimeCell,
  buildCompactRowTooltips,
  compactDuration,
  formatCacheHitPct,
  resolveCompactGridLayout,
  type ActivityRowVisualMeta,
  type CompactActionWidthTier,
} from './activityStreamRowHelpers';

export interface ActivityCompactRowContentProps {
  item: ActivityStreamRowItem;
  meta: ActivityRowVisualMeta;
  en: boolean;
  searchTerm: string;
  isClustered: boolean;
  isFlatTimeline: boolean;
  embedded: boolean;
  hasTimelineSpine: boolean;
  isFirstInCluster: boolean;
  isLastInCluster: boolean;
  hasDatePrefix?: boolean;
  compactActionTier: CompactActionWidthTier;
  displayTime: string;
  timeTitle: string;
  showClusteredSubagentBadge: boolean;
  subagentBadgeLabel: string;
  subagentBadgeTooltip?: string;
  highlight: (text: string) => React.ReactNode;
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

function CompactAccountValue({ item, meta, tooltip }: {
  item: ActivityStreamRowItem;
  meta: ActivityRowVisualMeta;
  tooltip: string;
}) {
  return (
    <div className="inline-flex min-w-0 max-w-full items-center gap-1.5">
      <CompactRouteValue tooltip={tooltip} tone="text-[var(--studio-status-success)]" maxWidth={520}>
        {meta.accountLabel}
      </CompactRouteValue>
      {item.isOfficial && meta.accountLabel && (item.routedAccountId || item.routedAccountRaw) && (
        <ResolvedAccountTierBadge
          accountId={item.routedAccountId}
          email={item.routedAccountRaw}
          size="xs"
        />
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

export const ActivityCompactRowContent: React.FC<ActivityCompactRowContentProps> = ({
  item,
  meta,
  en,
  searchTerm,
  isClustered,
  isFlatTimeline,
  embedded,
  hasTimelineSpine,
  isFirstInCluster,
  isLastInCluster,
  hasDatePrefix,
  compactActionTier,
  displayTime,
  timeTitle,
  showClusteredSubagentBadge,
  subagentBadgeLabel,
  subagentBadgeTooltip,
  highlight,
  renderSessionTitleNode,
}) => {
  const { modelTooltipText, accountTooltipText, metricsTooltipText } = buildCompactRowTooltips(
    item,
    meta,
    en,
  );
  const effectiveHasDate = hasDatePrefix ?? item.mainTime.includes(' ');
  const {
    gridClass,
    gridStyle,
    rowColClass,
    sublineHideClass,
    sessionOrderClass,
  } = resolveCompactGridLayout(isClustered, effectiveHasDate, compactActionTier);

  const compactModelNode = (
    <CompactRouteValue tooltip={modelTooltipText} tone="text-[var(--studio-text-accent)]">
      {meta.activeModel ? highlight(meta.activeModel) : null}
    </CompactRouteValue>
  );
  const compactAccountNode = (
    <CompactAccountValue item={item} meta={meta} tooltip={accountTooltipText} />
  );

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
        />
        <ActivityActionBadgeGroup
          item={item}
          en={en}
          showStatusBadge={meta.showStatusBadge}
          statusBadgeClass={meta.statusBadgeClass}
          showSubagentBadge={showClusteredSubagentBadge}
          subagentLabel={subagentBadgeLabel}
          subagentTooltip={subagentBadgeTooltip}
        />

        {!isClustered && (
          <div className={`min-w-0 overflow-hidden ${sessionOrderClass}`}>
            {renderSessionTitleNode(true)}
          </div>
        )}

        <div className={`min-w-0 overflow-hidden ${rowColClass}`}>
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
      />
    </div>
  );
};
