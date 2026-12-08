import React from 'react';
import { Bot, Check, Copy } from 'lucide-react';
import { ContextUsageIndicator } from '../shared/ContextUsageIndicator';
import { StudioTooltip } from '../ui/StudioTooltip';
import { formatContextTokensUpper, resolveContextUsage } from '../../domain/model/contextBreakdown';
import { EndpointBadge } from './EndpointBadge';
import { activityTokenLabel } from '../../domain/activity/activityRow';
import type { ActivityStreamRowItem } from '../../domain/activity/streamRowBuilders';
import { buildSessionCopyTooltip, highlightMatch, clientSourceIcon } from './activityRowPresentation';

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
  pendingStatus?: string;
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
  pendingStatus,
  dotContainerClassName = '',
  plainClassName = '',
}) =>
  showDot ? (
    <div
      className={`relative z-10 flex items-center gap-2 shrink-0 ${dotContainerClassName ? `${dotContainerClassName} ` : ''}font-mono text-[12.5px] tabular-nums whitespace-nowrap`}
      title={title}
    >
      <span
        role={pendingStatus ? 'status' : undefined}
        aria-label={pendingStatus}
        aria-hidden={pendingStatus ? undefined : true}
        className={`size-[10px] rounded-full border-2 shrink-0 ml-[0.5px] ${spineDotClass}`}
      />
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

export interface ActivityActionBadgeGroupProps {
  item: ActivityStreamRowItem;
  en: boolean;
  showStatusBadge: boolean;
  statusBadgeClass: string;
  showSubagentBadge?: boolean;
  subagentLabel?: string;
  subagentTooltip?: string;
}

export function activityActionBadgeProps(input: {
  item: ActivityStreamRowItem;
  en: boolean;
  meta: { showStatusBadge: boolean; statusBadgeClass: string };
  hasTimeDot: boolean;
  showClusteredSubagentBadge: boolean;
  subagentBadgeLabel: string;
  subagentBadgeTooltip?: string;
}): ActivityActionBadgeGroupProps {
  return {
    item: input.item,
    en: input.en,
    showStatusBadge: input.meta.showStatusBadge && !(input.hasTimeDot && input.item.statusTone === 'pending'),
    statusBadgeClass: input.meta.statusBadgeClass,
    showSubagentBadge: input.showClusteredSubagentBadge,
    subagentLabel: input.subagentBadgeLabel,
    subagentTooltip: input.subagentBadgeTooltip,
  };
}

/** 端点动作、检查点、状态与子代理徽章组合。 */
export const ActivityActionBadgeGroup: React.FC<ActivityActionBadgeGroupProps> = ({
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
        <span className="inline-flex shrink-0 items-center gap-0.5 rounded px-1 py-[1px] text-[11px] font-semibold border studio-badge-info">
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

/** 错误/取消原因横幅（compact / detailed 共用）。 */
export const ActivityErrorBanner: React.FC<{
  errorMessage?: string | null;
  searchTerm: string;
  spacingClass: string;
  tone?: 'error' | 'neutral';
}> = ({ errorMessage, searchTerm, spacingClass, tone = 'error' }) =>
  errorMessage?.trim() ? (
    <div
      className={`${spacingClass} line-clamp-2 break-all rounded-md border px-3 py-1.5 font-mono text-[12.5px] font-medium ${
        tone === 'neutral'
          ? 'border-[var(--studio-badge-neutral-border)] bg-[var(--studio-badge-neutral-bg)] text-[var(--studio-badge-neutral-fg)]'
          : 'border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] text-[var(--studio-badge-error-fg)]'
      }`}
    >
      {highlightMatch(errorMessage, searchTerm)}
    </div>
  ) : null;
