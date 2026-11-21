import React, { useLayoutEffect, useRef, useState } from 'react';
import { ChevronDown, Clock, GitBranch } from 'lucide-react';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { ContextUsageIndicator } from '../../../components/ContextUsageIndicator';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { maskOverviewEmail } from '../../../domain/topology/types';
import type { TickerAttribution } from '../../../domain/topology/tickerAttribution';
import { displayActivityEmail, maskActivityTextEmails } from '../../../domain/activity/displayPrivacy';
import { resolveModelContextProfile } from '../../../domain/model/contextWindow';
import type { AppConfig } from '../../../types';
import type { OfficialCatalogSnapshot } from '../../../types/ipc';
import { formatDuration, formatTokens } from '../../../utils/format';
import { readableModelName } from '../../../utils/modelDisplayName';

export const TOPOLOGY_TICKER_HEIGHT = 66;

/** Only request changes animate; elapsed time and response metadata update in place. */
function TickerContentTransition({ itemKey, children }: { itemKey: string; children: React.ReactNode }) {
  const reducedMotion = useReducedMotion();
  const previous = useRef<{ key: string; content: React.ReactNode } | null>(null);
  const [outgoing, setOutgoing] = useState<typeof previous.current>(null);
  useLayoutEffect(() => {
    if (reducedMotion) {
      setOutgoing(null);
      return;
    }
    if (!previous.current || previous.current.key === itemKey) return;
    setOutgoing(previous.current);
    const timer = window.setTimeout(() => setOutgoing(null), 160);
    return () => window.clearTimeout(timer);
  }, [itemKey, reducedMotion]);
  useLayoutEffect(() => {
    previous.current = { key: itemKey, content: children };
  });
  return (
    <div className="relative h-full min-h-0 overflow-hidden">
      {!reducedMotion && outgoing && (
        <div
          key={`out-${outgoing.key}`}
          aria-hidden="true"
          inert
          className="studio-ticker-outgoing pointer-events-none absolute inset-0"
        >
          {outgoing.content}
        </div>
      )}
      <div key={itemKey} className={reducedMotion ? 'h-full' : 'studio-ticker-enter h-full'}>
        {children}
      </div>
    </div>
  );
}

export interface TopologyLiveTickerStripProps {
  currentItem: TickerAttribution | null;
  queuedCount: number;
  isGatewayRunning?: boolean;
  isDark: boolean;
  isPrivacy: boolean;
  effectivePrivacy: boolean;
  isCollapsed: boolean;
  language: string;
  en: boolean;
  config: AppConfig | null;
  officialCatalog: OfficialCatalogSnapshot | null;
  s: Record<string, string>;
  onCollapseClick?: () => void;
  onLayoutMotion?: (durationMs: number) => void;
}

export const TopologyLiveTickerStrip: React.FC<TopologyLiveTickerStripProps> = ({
  currentItem,
  queuedCount,
  isGatewayRunning,
  isDark,
  isPrivacy,
  effectivePrivacy,
  isCollapsed,
  language,
  en,
  config,
  officialCatalog,
  s,
  onCollapseClick,
  onLayoutMotion,
}) => {
  const [isHovered, setIsHovered] = useState(false);

  const display = (text: string) =>
    isPrivacy
      ? text.replace(/[A-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Z0-9-]+(?:\.[A-Z0-9-]+)*/gi, maskOverviewEmail)
      : text;

  const modelName =
    currentItem &&
    readableModelName(
      currentItem.requestedModel || currentItem.runtimeModel,
      currentItem.official && currentItem.requestedModel
        ? currentItem.requestedModel
        : currentItem.displayModel,
      config,
    );
  const upstreamModel = (currentItem?.responseModel || currentItem?.upstreamModel || '')
    .replace(/^models\//i, '')
    .trim();
  const showUpstream = Boolean(upstreamModel);
  const isReported = Boolean(currentItem?.responseModel);
  const modelDetails = currentItem
    ? [
        `${en ? 'Source' : '会话来源'}: ${display(currentItem.source)}`,
        `${en ? 'Requested model' : '请求模型'}: ${currentItem.requestedModel || (en ? 'Not recorded' : '未记录')}`,
        currentItem.runtimeModel && `${en ? 'Configured mapping' : '配置映射'}: ${currentItem.runtimeModel}`,
        `${en ? 'Sent upstream' : '实际发往'}: ${currentItem.upstreamModel || (en ? 'Not recorded' : '未记录')}`,
        currentItem.responseModel
          ? `${en ? 'Reported upstream' : '实际响应'}: ${currentItem.responseModel}`
          : currentItem.isPending
            ? (en ? 'Waiting for upstream reply confirmation' : '等待上游响应确认')
            : (en ? 'Provider did not return a model identifier' : '服务商未返回具体模型标识'),
      ]
        .filter(Boolean)
        .join('\n')
    : '';

  const idleText =
    isGatewayRunning === true
      ? s.topologyTickerGatewayReady
      : isGatewayRunning === false
        ? (en ? 'Proxy service is stopped' : '代理服务未启动')
        : (en ? 'Loading proxy status…' : '正在读取代理状态…');

  const statusClass =
    currentItem?.statusTone === 'pending'
      ? 'studio-badge-active'
      : currentItem?.statusTone === 'success'
        ? 'studio-badge-success'
        : currentItem?.statusTone === 'error'
          ? 'studio-badge-error'
          : 'studio-badge-neutral';

  const collapseButton = onCollapseClick ? (
    <button
      type="button"
      onClick={onCollapseClick}
      aria-expanded={!isCollapsed}
      className="shrink-0 flex size-7 items-center justify-center rounded-lg text-[var(--studio-text-tertiary)] hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)] cursor-pointer transition-colors active:scale-95"
      title={
        isCollapsed
          ? (s.topologyTickerExpand || (en ? 'Expand dispatch details' : '展开调度信息'))
          : (s.topologyTickerCollapse || (en ? 'Collapse dispatch details' : '折叠调度信息'))
      }
    >
      <ChevronDown size={14} className={`transition-transform duration-200 ${!isCollapsed ? 'rotate-180' : ''}`} />
    </button>
  ) : null;

  return (
    <div
      data-ticker-bar="true"
      onMouseEnter={() => setIsHovered(true)}
      onMouseLeave={() => setIsHovered(false)}
      aria-hidden={isCollapsed}
      inert={isCollapsed}
      onTransitionEnd={(event) => {
        if (event.target === event.currentTarget) onLayoutMotion?.(0);
      }}
      className="w-full shrink-0 select-none border-t overflow-hidden transition-[height,opacity,background-color] duration-300"
      style={{
        boxSizing: 'border-box',
        height: isCollapsed ? 0 : TOPOLOGY_TICKER_HEIGHT,
        opacity: isCollapsed ? 0 : 1,
        borderTopWidth: isCollapsed ? 0 : 1,
        borderColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-outline, #475569) 40%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
        backgroundColor: isHovered
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 85%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 50%, transparent)',
      }}
    >
      <div style={{ height: TOPOLOGY_TICKER_HEIGHT }}>
        <TickerContentTransition key={`${language}-${isPrivacy}`} itemKey={currentItem?.id ?? 'idle'}>
          {!currentItem ? (
            <div className="w-full flex h-full min-h-0 items-center justify-between gap-3 px-6 text-[12.5px]">
              <div className="flex min-w-0 items-center gap-2.5">
                <GitBranch size={14} className="shrink-0 text-[var(--studio-text-accent)]" />
                <span className="shrink-0 font-bold text-[var(--studio-text-primary)]">
                  {s.topologyTickerLatestDispatch}
                </span>
                <span
                  className={`inline-flex items-center gap-1.5 truncate font-medium ${
                    isGatewayRunning ? 'text-[var(--studio-text-secondary)]' : 'text-[var(--studio-text-muted)]'
                  }`}
                >
                  <span
                    className={`size-2 rounded-full shrink-0 ${
                      isGatewayRunning === true
                        ? 'bg-[var(--studio-badge-success-dot)]'
                        : 'bg-[var(--studio-badge-neutral-dot)]'
                    }`}
                  />
                  <span className="truncate">{idleText}</span>
                </span>
              </div>
              <div className="flex shrink-0 items-center">{collapseButton}</div>
            </div>
          ) : (
            <div className="w-full flex h-full min-h-0 flex-col justify-center gap-1.5 px-6 py-2 text-xs">
              <div className="flex items-center justify-between gap-3">
                <div className="flex min-w-0 items-center gap-2">
                  <GitBranch size={14} className="shrink-0 text-[var(--studio-text-accent)]" />
                  <span className="shrink-0 font-bold text-[var(--studio-text-primary)] text-xs">
                    {currentItem.official ? s.topologyTickerLatestDispatch : s.topologyTickerLatestCall}
                  </span>
                  <StudioTooltip position="above" maxWidth={560} className="min-w-0 flex-1" text={modelDetails}>
                    <span className="block truncate text-[var(--studio-text-secondary)] text-xs">
                      {en ? 'Session from ' : '来自 '}
                      <span className="font-bold text-[var(--studio-text-primary)]">{display(currentItem.source)}</span>
                      {currentItem.isSubagent ? (en ? ' (subagent)' : '（子代理）') : ''}
                      {en ? ' chose ' : ' 的会话，选择模型 '}
                      {modelName && (
                        <>
                          <span className="font-bold font-mono text-[var(--studio-text-accent)]">{modelName}</span>
                          {en ? ' model' : ''}
                        </>
                      )}
                    </span>
                  </StudioTooltip>
                </div>
                <div className="flex shrink-0 items-center gap-2">
                  {queuedCount > 0 && (
                    <span
                      className="text-xs font-medium text-[var(--studio-text-secondary)]"
                      title={en ? `${queuedCount} dispatches waiting` : `${queuedCount} 条调度等待展示`}
                    >
                      {en ? 'Queued' : '待展示'}{' '}
                      <span className="font-bold font-mono text-[var(--studio-text-primary)]">{queuedCount}</span>
                    </span>
                  )}
                  <span className={`inline-flex items-center gap-1.5 rounded-md border px-2 py-0.5 text-xs font-bold font-mono ${statusClass}`}>
                    <span className={`h-1.5 w-1.5 rounded-full bg-current ${currentItem.isPending ? 'studio-dot-gentle' : ''}`} />
                    {currentItem.statusText}
                  </span>
                  {currentItem.timeStr !== '--:--:--' && (
                    <span className="flex items-center gap-1 font-mono text-xs tabular-nums font-semibold text-[var(--studio-text-secondary)]">
                      <Clock size={11} className="text-[var(--studio-text-muted)]" />
                      {currentItem.timeStr}
                    </span>
                  )}
                  {collapseButton}
                </div>
              </div>

              <div className="flex min-w-0 items-center justify-between gap-3 text-xs">
                <div className="flex min-w-0 items-center gap-2">
                  {currentItem.official && (
                    <span className="shrink-0 text-[var(--studio-text-muted)] font-medium">
                      {en ? 'Routing strategy:' : '调度策略'}
                    </span>
                  )}
                  <StudioTooltip
                    position="above"
                    maxWidth={560}
                    text={display(
                      [
                        currentItem.official ? currentItem.strategyLabel : s.topologyTickerThirdPartyService,
                        currentItem.reason && maskActivityTextEmails(currentItem.reason, effectivePrivacy),
                        currentItem.hostAccount &&
                          `${en ? 'Host account' : '宿主账号'}: ${displayActivityEmail(currentItem.hostAccount, effectivePrivacy, '')}`,
                        currentItem.reasonDetail && maskActivityTextEmails(currentItem.reasonDetail, effectivePrivacy),
                      ]
                        .filter(Boolean)
                        .join('\n'),
                    )}
                  >
                    <span className="inline-flex shrink-0 items-center rounded-md border border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] px-2 py-0.5 font-semibold text-xs text-[var(--studio-text-primary)]">
                      {currentItem.official ? currentItem.strategyLabel : s.topologyTickerThirdPartyService}
                    </span>
                  </StudioTooltip>
                  {showUpstream && (
                    <StudioTooltip position="above" maxWidth={560} className="shrink-0" text={modelDetails}>
                      <span
                        className={`inline-flex whitespace-nowrap rounded-md border px-2 py-0.5 font-mono text-xs font-bold shadow-2xs ${
                          isReported
                            ? 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)]'
                            : 'studio-badge-active'
                        }`}
                      >
                        {en ? 'Upstream' : '上游'} {upstreamModel}
                      </span>
                    </StudioTooltip>
                  )}
                  <span
                    className="min-w-0 truncate text-[var(--studio-text-secondary)] font-normal text-xs"
                    title={display(currentItem.reason)}
                  >
                    {display(currentItem.reason)}
                  </span>
                </div>
                <div className="flex shrink-0 items-center gap-2.5 font-mono text-xs tabular-nums text-[var(--studio-text-secondary)]">
                  <span>
                    {currentItem.isPending ? (en ? 'Elapsed' : '已用') : (en ? 'Duration' : '耗时')}{' '}
                    <span className="font-bold text-[var(--studio-text-primary)]">
                      {formatDuration(currentItem.durationMs)}
                    </span>
                  </span>
                  {currentItem.firstTokenMs != null && currentItem.firstTokenMs > 0 && (
                    <span>
                      TTFT{' '}
                      <span className="font-bold text-[var(--studio-text-primary)]">
                        {formatDuration(currentItem.firstTokenMs)}
                      </span>
                    </span>
                  )}
                  {currentItem.tokensPerSecond != null && currentItem.tokensPerSecond > 0 && (
                    <span className="font-bold text-[var(--studio-text-info)]">
                      {Math.round(currentItem.tokensPerSecond)} tok/s
                    </span>
                  )}
                  {currentItem.contextTokens != null && currentItem.contextTokens > 0 && (
                    <ContextUsageIndicator
                      contextTokens={currentItem.contextTokens}
                      contextLimit={resolveModelContextProfile(
                        [currentItem.upstreamModel, currentItem.runtimeModel, currentItem.requestedModel],
                        config,
                        officialCatalog,
                      )}
                      breakdown={currentItem.contextBreakdown}
                      size="xs"
                    >
                      <span className="font-bold text-indigo-800 dark:text-indigo-300">
                        Ctx {formatTokens(currentItem.contextTokens)}
                      </span>
                    </ContextUsageIndicator>
                  )}
                  {currentItem.inputTokens != null && currentItem.inputTokens > 0 && (
                    <span className="font-bold text-[var(--studio-text-secondary)]">
                      {en ? 'In' : '输入'} {formatTokens(currentItem.inputTokens)}
                    </span>
                  )}
                  {currentItem.outputTokens != null && currentItem.outputTokens > 0 && (
                    <span className="font-bold text-purple-800 dark:text-purple-300">
                      {en ? 'Out' : '输出'} {formatTokens(currentItem.outputTokens)}
                    </span>
                  )}
                  {currentItem.cacheHitPercent != null && (
                    <span className="font-bold text-[var(--studio-text-success)]">
                      {en ? 'Cache' : '缓存'} {Number(currentItem.cacheHitPercent.toFixed(1))}%
                    </span>
                  )}
                </div>
              </div>
            </div>
          )}
        </TickerContentTransition>
      </div>
    </div>
  );
};
