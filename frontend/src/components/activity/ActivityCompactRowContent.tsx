import React from 'react';
import { readableModelName } from '../../domain/model/modelDisplayName';
import { stripDisplayLevelSuffix } from '../../domain/topology/types';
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
  buildCompactRowTooltips,
  compactDuration,
  formatCacheHitPct,
  resolveCompactGridLayout,
  type ActivityRowFrameProps,
  type ActivityRowVisualMeta,
  type CompactAccountWidthTier,
  type CompactActionWidthTier,
  type CompactRouteProfile,
} from './activityStreamRowHelpers';

export interface ActivityCompactRowContentProps extends ActivityRowFrameProps {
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

function normalizeModelSlug(value: string): string {
  return value
    .trim()
    .toLowerCase()
    .replace(/\b(?:extra|x)[ _-]?high\b/g, 'xhigh')
    .replace(/[^a-z0-9/]+/g, '-')
    .replace(/^-+|-+$/g, '');
}

function isEquivalentModelLabel(requested: string, response: string): boolean {
  const respSlug = normalizeModelSlug(response);
  if (!respSlug) return true;
  if (respSlug === normalizeModelSlug(requested)) return true;
  const baseSlug = normalizeModelSlug(stripDisplayLevelSuffix(requested));
  return Boolean(baseSlug) && respSlug === baseSlug;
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
  const response = readableModelName('', item.modelRoute?.response || '', null);
  const requested = item.modelRoute?.requested || '';
  const showResponse = Boolean(
    requested &&
      response &&
      !isEquivalentModelLabel(requested, response) &&
      !isEquivalentModelLabel(meta.activeModel, response),
  );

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
        {showResponse && (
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
  compactRouteProfile,
  compactAccountTier,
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
  } = resolveCompactGridLayout(isClustered, effectiveHasDate, compactActionTier, compactAccountTier);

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
          {...activityActionBadgeProps({
            item, en, meta, showClusteredSubagentBadge, subagentBadgeLabel, subagentBadgeTooltip,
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
