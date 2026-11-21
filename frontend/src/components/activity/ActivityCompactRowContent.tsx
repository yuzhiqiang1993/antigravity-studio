import React from 'react';
import { StudioTooltip } from '../StudioTooltip';
import type { ActivityStreamRowItem } from '../../domain/activity/streamRowBuilders';
import {
  ActivityActionBadgeGroup,
  ActivityContextCell,
  ActivityErrorBanner,
  ActivityTimelineSpine,
  ActivityTimelineTimeCell,
  buildCompactRowTooltips,
  compactDuration,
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

  const compactModelNode = meta.activeModel ? (
    <StudioTooltip position="above" maxWidth={480} className="min-w-0 shrink overflow-hidden" text={modelTooltipText}>
      <span className="truncate font-mono text-[13px] font-semibold text-[var(--studio-text-accent)]">
        {highlight(meta.activeModel)}
      </span>
    </StudioTooltip>
  ) : (
    <span className="font-mono text-[13px] text-[var(--studio-text-muted)]">—</span>
  );

  const compactAccountNode = meta.accountLabel ? (
    <StudioTooltip position="above" maxWidth={520} className="min-w-0 shrink overflow-hidden" text={accountTooltipText}>
      <span className="truncate font-mono text-[13px] font-semibold text-[var(--studio-status-success)]">
        {meta.accountLabel}
      </span>
    </StudioTooltip>
  ) : (
    <span className="font-mono text-[13px] text-[var(--studio-text-muted)]">—</span>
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

        {/* 首字耗时 */}
        <StudioTooltip position="above" maxWidth={460} className="flex justify-end" text={metricsTooltipText}>
          <span className={`font-mono text-[13px] font-semibold tabular-nums whitespace-nowrap ${meta.firstTone}`}>
            {meta.hasFirstToken ? compactDuration(meta.firstTokenMs!) : '—'}
          </span>
        </StudioTooltip>

        {/* 会话耗时 */}
        <StudioTooltip position="above" maxWidth={460} className="flex justify-end" text={metricsTooltipText}>
          <span className={`font-mono text-[13px] font-semibold tabular-nums whitespace-nowrap ${meta.durationTone}`}>
            {compactDuration(item.durationMs)}
          </span>
        </StudioTooltip>

        {/* 输出速率 */}
        <StudioTooltip position="above" maxWidth={460} className="flex justify-end" text={metricsTooltipText}>
          {meta.hasTps ? (
            <span className="font-mono text-[13px] font-semibold tabular-nums whitespace-nowrap text-[var(--studio-text-primary)]">
              {Math.round(item.tokensPerSecond!)}
              <span className="text-[11.5px] font-medium text-[var(--studio-text-tertiary)] ml-0.5">t/s</span>
            </span>
          ) : (
            <span className="font-mono text-[13px] text-[var(--studio-text-muted)]">—</span>
          )}
        </StudioTooltip>

        <div className="flex items-center justify-end shrink-0">
          <ActivityContextCell item={item} />
        </div>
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
