import React from 'react';
import { Minimize2 } from 'lucide-react';
import { StudioTooltip } from '../../components/StudioTooltip';
import type { ActivityListDensity } from './activityCluster';
import { activityTokenLabel } from './activityRow';
import {
  type ActivityStreamLabels,
  type ActivityStreamRowItem,
  extractActionTarget,
  buildStreamRowFromActivityLog,
  buildStreamRowFromTickerDispatch,
  resolveParentSessionId,
} from './streamRowBuilders';
import {
  ActivityActionBadgeGroup,
  ActivityClientBadge,
  ActivityContextCell,
  ActivityErrorBanner,
  ActivitySessionCopyButton,
  ActivityTimelineSpine,
  ActivityTimelineTimeCell,
  buildCompactRowTooltips,
  buildDetailedAccountTooltip,
  buildSessionCopyTooltip,
  buildSessionTitleHoverText,
  clientSourceIcon,
  compactDuration,
  formatCompactTimeLabel,
  highlightMatch,
  resolveActivityRowVisualMeta,
  resolveCompactActionTier,
  resolveCompactGridLayout,
  resolveShortClientLabel,
  type CompactActionWidthTier,
} from './activityStreamRowHelpers';

export {
  type ActivityStreamLabels,
  type ActivityStreamRowItem,
  type CompactActionWidthTier,
  extractActionTarget,
  buildStreamRowFromActivityLog,
  buildStreamRowFromTickerDispatch,
  resolveParentSessionId,
  resolveCompactActionTier,
  resolveCompactGridLayout,
  clientSourceIcon,
  highlightMatch,
  buildSessionCopyTooltip,
};

export interface ActivityStreamRowProps {
  item: ActivityStreamRowItem;
  motionKey?: string;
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
  compactActionTier?: CompactActionWidthTier;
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
  motionKey,
  en,
  isSelected = false,
  clickable = true,
  searchTerm = '',
  copiedSessionId,
  ariaLabel,
  variant = 'standalone',
  density = 'compact',
  compactActionTier = 'status',
  hasDatePrefix,
  embedded = false,
  hasTimelineSpine = false,
  isFirstInCluster = false,
  isLastInCluster = false,
  labels,
  onClick,
  onCopySessionId,
}) => {
  const highlight = (text: string) => highlightMatch(text, searchTerm);
  const shortClientLabel = resolveShortClientLabel(item.clientKind, item.clientLabel);
  const isClustered = variant === 'clustered';
  const isFlatTimeline = variant === 'timeline';
  const isCompact = density === 'compact';
  const showSourceAndRoute = variant === 'standalone' || isFlatTimeline;
  const showSpineOrDot = isClustered || (!isCompact && variant === 'standalone');
  const showModelOnFirstRow = isClustered;
  const showClusteredSubagentBadge = isClustered && Boolean(item.isSubagent);
  const subagentBadgeLabel = isCompact
    ? (en ? 'Sub' : '子代理')
    : (labels?.subagent || (en ? 'Subagent' : '子代理'));
  const subagentBadgeTooltip = showClusteredSubagentBadge
    ? [
        labels?.subagentTitle || (en ? 'Subagent session' : '该请求来自子代理（Subagent）会话'),
        item.subagentTask && `${en ? 'Task' : '任务'}: ${item.subagentTask}`,
      ]
        .filter(Boolean)
        .join('\n')
    : undefined;

  const meta = resolveActivityRowVisualMeta(item, isSelected);
  const displayTime = formatCompactTimeLabel(item.mainTime);
  const timeTitle = item.dateTimeTitle || `${item.mainTime}${item.millisPart || ''}`;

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
        <ActivitySessionCopyButton
          sessionId={item.sessionId}
          en={en}
          copied={copiedSessionId === item.sessionId}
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
            en={en}
            className="text-[var(--studio-text-secondary)]"
          />
        )}
        {titleTrigger && showClientPrefix && (
          <span className="text-[var(--studio-text-muted)] font-bold shrink-0">·</span>
        )}
        {titleTrigger}
      </div>
    );
  };

  const renderCompactContent = () => {
    const { modelTooltipText, accountTooltipText, metricsTooltipText } = buildCompactRowTooltips(item, meta, en);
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

  const renderDetailedContent = () => {
    const ioNode =
      meta.hasIn || meta.hasOut ? (
        <span className="text-[var(--studio-text-secondary)]">
          {meta.hasIn && (
            <>
              <span className="font-sans text-[12px] font-medium text-[var(--studio-text-tertiary)] mr-0.5">
                {en ? 'In' : '输入'}
              </span>
              <strong className="font-semibold text-[var(--studio-text-primary)]">
                {activityTokenLabel(item.inputTokens!)}
              </strong>
            </>
          )}
          {meta.hasIn && meta.hasOut && <span className="text-[var(--studio-text-muted)] mx-0.5">/</span>}
          {meta.hasOut && (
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

    const hasModelRoute = Boolean(item.displayModel || meta.activeModel);
    const showModelInSecondRow = !showModelOnFirstRow && hasModelRoute;
    const showSecondRow =
      showModelInSecondRow || Boolean(item.strategyLabel || meta.accountLabel) || meta.hasAnyUsage || meta.hasFirstToken || meta.hasTps;

    const modelTargetClass = `${showModelOnFirstRow ? 'min-w-0 shrink' : 'shrink-0'} max-w-[260px] @[1200px]:max-w-[360px] @[1480px]:max-w-[480px] overflow-hidden`;
    const modelRouteNode = hasModelRoute ? (
      meta.isUpstreamDifferent && item.upstreamModel ? (
        <>
          <StudioTooltip
            position="above"
            maxWidth={480}
            className="min-w-[24px] shrink-[99] overflow-hidden"
            text={item.modelTooltip || item.displayModel || meta.activeModel}
          >
            <span className="truncate text-[var(--studio-text-tertiary)]">
              {highlight(item.displayModel)}
            </span>
          </StudioTooltip>
          <span className="text-[var(--studio-text-muted)] font-bold shrink-0">→</span>
          <StudioTooltip
            position="above"
            maxWidth={480}
            className={modelTargetClass}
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
          className={modelTargetClass}
          text={item.modelTooltip || item.displayModel || meta.activeModel}
        >
          <span className="truncate font-semibold text-[var(--studio-text-accent)]">
            {highlight(item.displayModel || meta.activeModel)}
          </span>
        </StudioTooltip>
      )
    ) : null;

    return (
      <div
        className={`relative ${
          isFlatTimeline && embedded ? 'px-4 py-2.5' : 'px-3.5 py-2.5'
        } transition-colors duration-150 ${meta.rowSurfaceClass}`}
      >
        {/* 聚落内部细竖线时间轨（端点锁定第 1 行圆点中心 y=22px） */}
        {showSpineOrDot && hasTimelineSpine && (
          <ActivityTimelineSpine
            isFirstInCluster={isFirstInCluster}
            isLastInCluster={isLastInCluster}
            centerY="22px"
          />
        )}

        {/* 第 1 行：时间 · 动作 · [聚落模型 / 流水来源与会话] | 右侧 330px：首字/耗时/速率/上下文 */}
        <div className="flex items-center justify-between gap-2.5 min-w-0">
          <div className="flex items-center gap-2 min-w-0 flex-1 overflow-hidden whitespace-nowrap">
            <ActivityTimelineTimeCell
              showDot={showSpineOrDot}
              displayTime={displayTime}
              title={timeTitle}
              spineDotClass={meta.spineDotClass}
              timeToneClass={meta.timeToneClass}
              dotContainerClassName="min-w-[82px]"
              plainClassName="min-w-[64px]"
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

            {meta.isPending && (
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
              <ActivityClientBadge
                clientKind={item.clientKind}
                clientLabel={item.clientLabel}
                shortClientLabel={shortClientLabel}
                isSubagent={item.isSubagent}
                en={en}
                className="text-[12.5px] text-[var(--studio-text-primary)]"
              />
            )}

            {showSourceAndRoute && item.workspaceName && (
              <span className="hidden @[780px]:inline-flex items-center gap-1.5 shrink min-w-0 text-[12.5px] text-[var(--studio-text-secondary)] font-medium max-w-[180px] @[1200px]:max-w-[260px] @[1480px]:max-w-[360px] truncate">
                <span className="text-[var(--studio-text-muted)] shrink-0">·</span>
                <span className="truncate">{highlight(item.workspaceName)}</span>
              </span>
            )}

            {showSourceAndRoute && item.sessionTitle && (
              <span className="hidden @[640px]:inline-flex items-center gap-1.5 min-w-0 text-[13px] text-[var(--studio-text-secondary)] overflow-hidden">
                <span className="text-[var(--studio-text-muted)] shrink-0">·</span>
                {item.sessionId && onCopySessionId ? (
                  <ActivitySessionCopyButton
                    sessionId={item.sessionId}
                    en={en}
                    copied={copiedSessionId === item.sessionId}
                    isPrivacyMode={item.isPrivacyMode}
                    sessionTitle={item.sessionTitle}
                    titleNode={highlight(item.sessionTitle)}
                    onCopySessionId={onCopySessionId}
                  />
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
            <div
              className="hidden @[620px]:block w-[80px] text-right"
              title={en ? 'Time to first token (TTFT)' : '首字输出耗时 (TTFT)'}
            >
              <span className="font-sans text-[12px] font-medium text-[var(--studio-text-tertiary)] mr-0.5">
                {en ? 'TTFT' : '首字'}
              </span>
              <strong className={meta.hasFirstToken ? `font-semibold ${meta.firstTone}` : 'font-medium text-[var(--studio-text-muted)]'}>
                {meta.hasFirstToken ? compactDuration(meta.firstTokenMs!) : '—'}
              </strong>
            </div>

            <div className="w-[80px] text-right" title={en ? 'Total duration' : '请求总耗时'}>
              <span className="font-sans text-[12px] font-medium text-[var(--studio-text-tertiary)] mr-0.5">
                {en ? 'Dur' : '耗时'}
              </span>
              <strong className={`font-semibold ${meta.durationTone}`}>
                {compactDuration(item.durationMs)}
              </strong>
            </div>

            <div className="hidden @[760px]:block w-[84px] text-right truncate">
              <span className="font-sans text-[12px] font-medium text-[var(--studio-text-tertiary)] mr-0.5">
                {en ? 'TPS' : '速率'}
              </span>
              {meta.hasTps ? (
                <span className="font-semibold text-[var(--studio-text-info)]">
                  {Math.round(item.tokensPerSecond!)}
                  <span className="text-[11.5px] text-[var(--studio-text-tertiary)] font-normal ml-0.5">t/s</span>
                </span>
              ) : (
                <span className="text-[var(--studio-text-muted)]">—</span>
              )}
            </div>

            <div className="min-w-[68px] pl-1.5 border-l border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] flex items-center justify-end shrink-0">
              <ActivityContextCell item={item} />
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

              {(item.strategyLabel || meta.accountLabel) && (
                <>
                  {showModelInSecondRow && (
                    <span className="text-[var(--studio-text-muted)] shrink-0">·</span>
                  )}
                  {item.strategyLabel && (
                    <span className="font-sans text-[12px] font-semibold px-2 py-[0.5px] rounded border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_52%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_86%,var(--md-sys-color-outline-variant)_14%)] text-[var(--studio-text-primary)] shrink-0">
                      {item.strategyLabel}
                    </span>
                  )}
                  {meta.accountLabel && (
                    meta.showRelayedHost ? (
                      <>
                        <StudioTooltip
                          position="above"
                          maxWidth={520}
                          className="min-w-[24px] shrink-[99] overflow-hidden"
                          text={buildDetailedAccountTooltip(item, item.hostAccount || '')}
                        >
                          <span className="truncate text-[var(--studio-text-tertiary)]">
                            {item.hostAccount}
                          </span>
                        </StudioTooltip>
                        <span className="text-[var(--studio-text-muted)] shrink-0">→</span>
                        <StudioTooltip
                          position="above"
                          maxWidth={520}
                          className="shrink-0 max-w-[260px] @[1200px]:max-w-[360px] @[1480px]:max-w-[460px] overflow-hidden"
                          text={buildDetailedAccountTooltip(item, meta.accountLabel)}
                        >
                          <span className="truncate font-semibold text-[var(--studio-status-success)]">
                            {meta.accountLabel}
                          </span>
                        </StudioTooltip>
                      </>
                    ) : (
                      <StudioTooltip
                        position="above"
                        maxWidth={520}
                        className="shrink-0 max-w-[260px] @[1200px]:max-w-[340px] overflow-hidden"
                        text={buildDetailedAccountTooltip(item, meta.accountLabel)}
                      >
                        <span className="truncate font-semibold text-[var(--studio-status-success)]">
                          {meta.accountLabel}
                        </span>
                      </StudioTooltip>
                    )
                  )}
                </>
              )}
            </div>

            {/* 右侧：输入/输出 · 缓存 · 费用（大窗锁定 334px 三列网格与第 1 行齐平；小窗跳过空占位无缝折行） */}
            {(meta.hasAnyUsage || meta.hasFirstToken || meta.hasTps) && (
              <div
                className="flex flex-wrap items-center gap-x-2.5 gap-y-0.5 @[780px]:grid @[780px]:grid-cols-[156px_112px_66px] @[780px]:gap-x-2 @[780px]:gap-y-0 @[780px]:shrink-0 @[780px]:text-right whitespace-nowrap"
                title={item.tokenTooltip}
              >
                {ioNode ? <div className="truncate">{ioNode}</div> : <div className="hidden @[780px]:block" />}
                {cacheNode ? <div className="truncate">{cacheNode}</div> : <div className="hidden @[780px]:block" />}
                {costNode ? <div className="truncate">{costNode}</div> : <div className="hidden @[780px]:block" />}
                {meta.hasFirstToken && (
                  <span className="@[620px]:hidden">
                    <span className="font-sans text-[11.5px] font-medium text-[var(--studio-text-tertiary)] mr-0.5">
                      {en ? 'TTFT' : '首字'}
                    </span>
                    <strong className={`font-semibold ${meta.firstTone}`}>{compactDuration(meta.firstTokenMs!)}</strong>
                  </span>
                )}
                {meta.hasTps && (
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

        <ActivityErrorBanner
          errorMessage={item.errorMessage}
          searchTerm={searchTerm}
          spacingClass={`mt-2 ${showSpineOrDot ? 'ml-[18px]' : ''}`}
        />
      </div>
    );
  };

  const rowBody = isCompact ? renderCompactContent() : renderDetailedContent();

  if (isClustered || isFlatTimeline) {
    return (
      <div
        data-log-item="true"
        data-motion-key={motionKey ?? item.id}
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
      data-motion-key={motionKey ?? item.id}
      onClick={clickable ? onClick : undefined}
      aria-label={ariaLabel}
      className={`dispatch-table-row group relative select-text ${
        clickable ? 'cursor-pointer' : ''
      }`}
    >
      <div
        className={`@container w-full rounded-xl border bg-[var(--md-sys-color-surface)] shadow-2xs transition-colors duration-150 overflow-hidden ${
          isSelected
            ? 'ring-2 ring-[var(--md-sys-color-primary)] border-[var(--md-sys-color-primary)]'
            : meta.isError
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
