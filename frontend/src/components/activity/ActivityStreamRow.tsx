import React from 'react';
import { dictionaryFor, interpolateMessage } from '../../i18n/lookup.ts';
import type { I18nDictionary } from '../../i18n/types.ts';
import { StudioTooltip } from '../ui/StudioTooltip';
import type { ActivityListDensity } from '../../domain/activity/activityCluster';
import {
  type ActivityStreamLabels,
  type ActivityStreamRowItem,
  buildStreamRowFromActivityLog,
} from '../../domain/activity/streamRowBuilders';
import { buildStreamRowFromTickerDispatch } from '../../domain/activity/tickerStreamRow';
import { ActivityClientBadge, ActivitySessionCopyButton } from './ActivityRowCells';
import {
  buildSessionCopyTooltip,
  buildSessionTitleHoverText,
  clientSourceIcon,
  formatCompactTimeLabel,
  highlightMatch,
  resolveActivityRowVisualMeta,
  resolveShortClientLabel,
  type ActivityRowFrameProps,
} from './activityRowPresentation';
import {
  resolveCompactActionTier,
  resolveCompactGridLayout,
  resolveCompactRouteLayout,
  type CompactAccountWidthTier,
  type CompactActionWidthTier,
  type CompactRouteLayout,
  type CompactRouteProfile,
} from './activityRowLayout';
import { ActivityCompactRowContent } from './ActivityCompactRowContent';
import { ActivityDetailedRowContent } from './ActivityDetailedRowContent';

export {
  type ActivityStreamLabels,
  type ActivityStreamRowItem,
  type CompactAccountWidthTier,
  type CompactActionWidthTier,
  type CompactRouteLayout,
  type CompactRouteProfile,
  buildStreamRowFromActivityLog,
  buildStreamRowFromTickerDispatch,
  resolveCompactActionTier,
  resolveCompactGridLayout,
  resolveCompactRouteLayout,
  clientSourceIcon,
  highlightMatch,
  buildSessionCopyTooltip,
};

export interface ActivityStreamRowProps {
  item: ActivityStreamRowItem;
  motionKey?: string;
  language: string;
  s?: I18nDictionary;
  isSelected?: boolean;
  clickable?: boolean;
  searchTerm?: string;
  isSessionCopied?: boolean;
  ariaLabel?: string;
  labels?: ActivityStreamLabels;
  variant?: 'clustered' | 'standalone' | 'timeline';
  density?: ActivityListDensity;
  compactActionTier?: CompactActionWidthTier;
  compactRouteProfile?: CompactRouteProfile;
  compactAccountTier?: CompactAccountWidthTier;
  hasDatePrefix?: boolean;
  embedded?: boolean;
  hasTimelineSpine?: boolean;
  isFirstInCluster?: boolean;
  isLastInCluster?: boolean;
  onClick?: () => void;
  selectKey?: string;
  onSelect?: (key: string) => void;
  onCopySessionId?: (sessionId: string, e: React.MouseEvent) => void;
}

type RowBodyProps = ActivityStreamRowProps & { s: I18nDictionary };

function CompactSessionTitle({ item, language, s, isSessionCopied, onCopySessionId, shortClientLabel, highlight, showClientPrefix }:
  Pick<RowBodyProps, 'item' | 'language' | 's' | 'isSessionCopied' | 'onCopySessionId'> & {
    shortClientLabel: string;
    highlight: (text: string) => React.ReactNode;
    showClientPrefix: boolean;
  }
) {
  const titleContent = item.sessionTitle ? (
    highlight(item.sessionTitle)
  ) : showClientPrefix ? null : (
    <span className="text-[var(--studio-text-tertiary)]">
      {s.usageWbSessionUntitled}
    </span>
  );
  if (!titleContent && !showClientPrefix) return null;

  const hoverWorkspace = showClientPrefix ? item.workspaceName : undefined;
  const plainTitleTooltip = buildSessionTitleHoverText(item.sessionTitle, hoverWorkspace, language);

  const titleTrigger =
    item.sessionId && onCopySessionId && titleContent ? (
      <ActivitySessionCopyButton
        sessionId={item.sessionId}
        language={language}
        copied={Boolean(isSessionCopied)}
        isPrivacyMode={item.isPrivacyMode}
        sessionTitle={item.sessionTitle}
        hoverWorkspace={hoverWorkspace}
        titleNode={titleContent}
        spanClassName="font-medium"
        onCopySessionId={onCopySessionId}
      />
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
        <ActivityClientBadge
          clientKind={item.clientKind}
          clientLabel={item.clientLabel}
          shortClientLabel={shortClientLabel}
          isSubagent={item.isSubagent}
          s={s}
          className="text-[var(--studio-text-secondary)]"
        />
      )}
      {titleTrigger && showClientPrefix && (
        <span className="text-[var(--studio-text-muted)] font-bold shrink-0">·</span>
      )}
      {titleTrigger}
    </div>
  );
}

function RowBody(props: RowBodyProps) {
  const {
    item,
    language,
    s,
    searchTerm = '',
    isSessionCopied = false,
    variant = 'standalone',
    density = 'compact',
    compactActionTier = 'status',
    compactRouteProfile = 'official',
    compactAccountTier = 'wide',
    hasDatePrefix,
    embedded = false,
    hasTimelineSpine = false,
    isFirstInCluster = false,
    isLastInCluster = false,
    labels,
    onCopySessionId,
    isSelected = false,
  } = props;
  const highlight = (text: string) => highlightMatch(text, searchTerm);
  const shortClientLabel = resolveShortClientLabel(item.clientKind, item.clientLabel);
  const isClustered = variant === 'clustered';
  const isFlatTimeline = variant === 'timeline';
  const isCompact = density === 'compact';
  const showSourceAndRoute = variant === 'standalone' || isFlatTimeline;
  const showSpineOrDot = isClustered || (!isCompact && variant === 'standalone');
  const showModelOnFirstRow = isClustered;
  const showClusteredSubagentBadge = isClustered && Boolean(item.isSubagent);
  const subTag = item.subagentRoleBucket || item.subagentTypeName;
  const subagent = labels?.subagent || s.activityBadgeSubagent;
  const subagentBadgeLabel = isCompact
    ? (subTag ? interpolateMessage(s.activitySubagentTag, { tag: subTag }) : s.activitySubagentShort)
    : (subTag ? `${subagent} · ${subTag}` : subagent);
  const subagentBadgeTooltip = showClusteredSubagentBadge
    ? [
        labels?.subagentTitle || s.activityBadgeSubagentTitle,
        item.subagentRole && `${s.activitySubagentRole}: ${item.subagentRole}`,
        item.subagentTypeName && `${s.activitySubagentType}: ${item.subagentTypeName}`,
        item.subagentPolicyMatch && `${s.activitySubagentPolicy}: ${item.subagentPolicyMatch}`,
        item.subagentTask && `${s.activitySubagentTask}: ${item.subagentTask}`,
      ]
        .filter(Boolean)
        .join('\n')
    : undefined;

  const meta = resolveActivityRowVisualMeta(item, isSelected);
  const displayTime = formatCompactTimeLabel(item.mainTime);
  const timeTitle = item.dateTimeTitle || `${item.mainTime}${item.millisPart || ''}`;

  const shared = {
    item,
    meta,
    language,
    s,
    searchTerm,
    isFlatTimeline,
    embedded,
    hasTimelineSpine,
    isFirstInCluster,
    isLastInCluster,
    displayTime,
    timeTitle,
    showClusteredSubagentBadge,
    subagentBadgeLabel,
    subagentBadgeTooltip,
    highlight,
  } satisfies ActivityRowFrameProps;
  return isCompact ? (
    <ActivityCompactRowContent
      {...shared}
      isClustered={isClustered}
      hasDatePrefix={hasDatePrefix}
      compactActionTier={compactActionTier}
      compactRouteProfile={compactRouteProfile}
      compactAccountTier={compactAccountTier}
      renderSessionTitleNode={(showClientPrefix) => (
        <CompactSessionTitle
          {...props}
          shortClientLabel={shortClientLabel}
          highlight={highlight}
          showClientPrefix={showClientPrefix}
        />
      )}
    />
  ) : (
    <ActivityDetailedRowContent
      {...shared}
      isSessionCopied={isSessionCopied}
      shortClientLabel={shortClientLabel}
      showSourceAndRoute={showSourceAndRoute}
      showSpineOrDot={showSpineOrDot}
      showModelOnFirstRow={showModelOnFirstRow}
      onCopySessionId={onCopySessionId}
    />
  );
}

const ActivityStreamRowComponent: React.FC<ActivityStreamRowProps> = (props) => {
  const {
    item,
    motionKey,
    variant = 'standalone',
    clickable = true,
    isSelected,
    ariaLabel,
    onClick,
    onSelect,
    selectKey,
  } = props;
  const handleRowClick =
    onClick ?? (onSelect && selectKey !== undefined ? () => onSelect(selectKey) : undefined);
  const rowBody = <RowBody {...props} s={props.s ?? dictionaryFor(props.language)} />;

  if (variant !== 'standalone') {
    return (
      <div
        data-log-item="true"
        data-motion-key={motionKey ?? item.id}
        onClick={clickable ? handleRowClick : undefined}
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
      data-motion-key={motionKey ?? item.id}
      onClick={clickable ? handleRowClick : undefined}
      aria-label={ariaLabel}
      className={`dispatch-table-row group relative select-text ${
        clickable ? 'cursor-pointer' : ''
      }`}
    >
      <div
        className={`@container w-full rounded-xl border bg-[var(--md-sys-color-surface)] shadow-2xs transition-colors duration-150 overflow-hidden ${
          isSelected
            ? 'ring-2 ring-[var(--md-sys-color-primary)] border-[var(--md-sys-color-primary)]'
            : item.statusTone === 'error'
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
