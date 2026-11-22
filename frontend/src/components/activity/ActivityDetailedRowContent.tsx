import React from 'react';
import { Minimize2 } from 'lucide-react';
import { StudioTooltip } from '../StudioTooltip';
import { ResolvedAccountTierBadge } from '../ResolvedAccountTierBadge';
import { activityTokenLabel } from '../../domain/activity/activityRow';
import type { ActivityStreamRowItem } from '../../domain/activity/streamRowBuilders';
import {
  ActivityActionBadgeGroup,
  ActivityClientBadge,
  ActivityContextCell,
  ActivityErrorBanner,
  ActivitySessionCopyButton,
  ActivityTimelineSpine,
  ActivityTimelineTimeCell,
  buildDetailedAccountTooltip,
  compactDuration,
  type ActivityRowVisualMeta,
} from './activityStreamRowHelpers';

export interface ActivityDetailedRowContentProps {
  item: ActivityStreamRowItem;
  meta: ActivityRowVisualMeta;
  en: boolean;
  searchTerm: string;
  copiedSessionId?: string | null;
  shortClientLabel: string;
  isFlatTimeline: boolean;
  embedded: boolean;
  hasTimelineSpine: boolean;
  isFirstInCluster: boolean;
  isLastInCluster: boolean;
  showSourceAndRoute: boolean;
  showSpineOrDot: boolean;
  showModelOnFirstRow: boolean;
  displayTime: string;
  timeTitle: string;
  showClusteredSubagentBadge: boolean;
  subagentBadgeLabel: string;
  subagentBadgeTooltip?: string;
  highlight: (text: string) => React.ReactNode;
  onCopySessionId?: (sessionId: string, e: React.MouseEvent) => void;
}

function PerformanceCells({ item, meta, en }: ActivityDetailedRowContentProps) {
  return (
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
  );
}

function UsageCells({ item, meta, en }: ActivityDetailedRowContentProps) {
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

  return (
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
  );
}

function ModelRoute({ item, meta, highlight, showModelOnFirstRow }: ActivityDetailedRowContentProps) {
  const modelTargetClass = `${showModelOnFirstRow ? 'min-w-0 shrink' : 'shrink-0'} max-w-[260px] @[1200px]:max-w-[360px] @[1480px]:max-w-[480px] overflow-hidden`;
  return item.displayModel || meta.activeModel ? (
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
}

function RowIdentity(props: ActivityDetailedRowContentProps) {
  const {
    item,
    meta,
    en,
    showSpineOrDot,
    displayTime,
    timeTitle,
    showClusteredSubagentBadge,
    subagentBadgeLabel,
    subagentBadgeTooltip,
    showModelOnFirstRow,
    showSourceAndRoute,
    shortClientLabel,
    highlight,
    copiedSessionId,
    onCopySessionId,
  } = props;
  return (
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

      {showModelOnFirstRow && Boolean(item.displayModel || meta.activeModel) && (
        <div className="inline-flex items-center gap-1.5 min-w-0 font-mono text-[12.5px] overflow-hidden">
          <ModelRoute {...props} />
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
  );
}

function RouteAndUsage(props: ActivityDetailedRowContentProps) {
  const { item, meta, showModelOnFirstRow, showSpineOrDot } = props;
  const hasModelRoute = Boolean(item.displayModel || meta.activeModel);
  const showModelInSecondRow = !showModelOnFirstRow && hasModelRoute;
  const showSecondRow =
    showModelInSecondRow ||
    Boolean(item.strategyLabel || meta.accountLabel) ||
    meta.hasAnyUsage ||
    meta.hasFirstToken ||
    meta.hasTps;
  if (!showSecondRow) return null;
  return (
    <div
      className={`mt-1.5 flex flex-col @[780px]:flex-row @[780px]:items-center @[780px]:justify-between gap-y-1 @[780px]:gap-x-3 min-w-0 font-mono text-[12.5px] tabular-nums ${
        showSpineOrDot ? 'pl-[18px]' : ''
      }`}
    >
      <div className="flex items-center flex-wrap @[780px]:flex-nowrap gap-x-1.5 gap-y-0.5 min-w-0 flex-1 overflow-hidden">
        {showModelInSecondRow && <ModelRoute {...props} />}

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
                  {item.isOfficial && (item.routedAccountId || item.routedAccountRaw) && (
                    <ResolvedAccountTierBadge
                      accountId={item.routedAccountId}
                      email={item.routedAccountRaw}
                      size="xs"
                    />
                  )}
                </>
              ) : (
                <>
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
                  {item.isOfficial && (item.routedAccountId || item.routedAccountRaw) && (
                    <ResolvedAccountTierBadge
                      accountId={item.routedAccountId}
                      email={item.routedAccountRaw}
                      size="xs"
                    />
                  )}
                </>
              )
            )}
          </>
        )}
      </div>

      {(meta.hasAnyUsage || meta.hasFirstToken || meta.hasTps) && <UsageCells {...props} />}
    </div>
  );
}

export const ActivityDetailedRowContent: React.FC<ActivityDetailedRowContentProps> = (props) => {
  const {
    item,
    meta,
    searchTerm,
    isFlatTimeline,
    embedded,
    showSpineOrDot,
    hasTimelineSpine,
    isFirstInCluster,
    isLastInCluster,
  } = props;
  return (
    <div
      className={`relative ${
        isFlatTimeline && embedded ? 'px-4 py-2.5' : 'px-3.5 py-2.5'
      } transition-colors duration-150 ${meta.rowSurfaceClass}`}
    >
      {showSpineOrDot && hasTimelineSpine && (
        <ActivityTimelineSpine
          isFirstInCluster={isFirstInCluster}
          isLastInCluster={isLastInCluster}
          centerY="22px"
        />
      )}

      {/* 第 1 行：时间 · 动作 · [聚落模型 / 流水来源与会话] | 右侧 330px：首字/耗时/速率/上下文 */}
      <div className="flex items-center justify-between gap-2.5 min-w-0">
        <RowIdentity {...props} />
        <PerformanceCells {...props} />
      </div>

      {/* 第 2 行：模型与策略/账号 + 输入/输出 · 缓存 · 费用 */}
      <RouteAndUsage {...props} />

      <ActivityErrorBanner
        errorMessage={item.errorMessage}
        searchTerm={searchTerm}
        spacingClass={`mt-2 ${showSpineOrDot ? 'ml-[18px]' : ''}`}
      />
    </div>
  );
};
