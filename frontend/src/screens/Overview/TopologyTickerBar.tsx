import React, { useState, useLayoutEffect, useMemo, useRef } from 'react';
import { ChevronDown, GitBranch, Clock } from 'lucide-react';
import chevronDown from 'react-useanimations/lib/chevronDown';
import type { ActivityLog, TopologyEvent } from '../../types';
import { StudioTooltip } from '../../components/StudioTooltip';
import { StudioAnimatedIcon } from '../../components/StudioAnimatedIcon';

import { isPhaseInFlight, maskOverviewEmail, type TopologySession } from './types';
import { useTickerQueue } from './useTickerQueue';
import { buildTickerAttributions } from './tickerAttribution';
import { useTranslation } from '../../i18n';
import { formatDuration, formatTokens } from '../../utils/format';
import { readableModelName } from '../../utils/modelDisplayName';
import { useModelStore } from '../../stores/useModelStore';

// CMP 对齐：66dp 双行（首行来源与状态，次行策略与遥测）。
export const TOPOLOGY_TICKER_HEIGHT = 66;

export interface TopologyTickerBarProps {
  activeSessions?: TopologySession[];
  recentLogs: ActivityLog[];
  latestEvent: TopologyEvent | null;
  proxyPort?: number;
  isGatewayRunning?: boolean;
  isDark?: boolean;
  isPrivacy?: boolean;
  isCollapsed?: boolean;
  onCollapseClick?: () => void;
}

/** Only request changes animate; elapsed time and response metadata update in place. */
function TickerContentTransition({ itemKey, children }: { itemKey: string; children: React.ReactNode }) {
  const previous = useRef<{ key: string; content: React.ReactNode } | null>(null);
  const [outgoing, setOutgoing] = useState<typeof previous.current>(null);
  useLayoutEffect(() => {
    if (!previous.current || previous.current.key === itemKey) return;
    setOutgoing(previous.current);
    const timer = window.setTimeout(() => setOutgoing(null), 160);
    return () => window.clearTimeout(timer);
  }, [itemKey]);
  useLayoutEffect(() => {
    previous.current = { key: itemKey, content: children };
  });
  return (
    <div className="relative h-full min-h-0 overflow-hidden">
      {outgoing && (
        <div key={`out-${outgoing.key}`} aria-hidden="true" inert className="studio-ticker-outgoing pointer-events-none absolute inset-0">
          {outgoing.content}
        </div>
      )}
      <div key={itemKey} className="studio-ticker-enter h-full">{children}</div>
    </div>
  );
}

/** Live FIFO only: logs complete known requests, never initiate history playback. */
export const TopologyTickerBar: React.FC<TopologyTickerBarProps> = ({
  activeSessions = [], recentLogs = [], proxyPort, isGatewayRunning, isDark = false,
  isPrivacy = false, isCollapsed = false, onCollapseClick,
}) => {
  const { s, language } = useTranslation();
  const en = language === 'en-US';
  const config = useModelStore((state) => state.config);
  const [isHovered, setIsHovered] = useState(false);
  const liveIds = useMemo(() => new Set(activeSessions
    .filter((session) => isPhaseInFlight(session.phase) && session.exitAlpha > 0)
    .map((session) => session.requestId)), [activeSessions]);
  const candidates = useMemo(() => buildTickerAttributions(activeSessions, recentLogs, language, isPrivacy),
    [activeSessions, recentLogs, language, isPrivacy]);
  const { currentItem, queuedCount } = useTickerQueue(candidates, liveIds, isCollapsed);
  // A retiring queue item may no longer be in the current input; apply privacy at render too.
  const display = (text: string) => isPrivacy
    ? text.replace(/[A-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Z0-9-]+(?:\.[A-Z0-9-]+)*/gi, maskOverviewEmail)
    : text;
  const modelName = currentItem && readableModelName(
    currentItem.requestedModel || currentItem.runtimeModel,
    currentItem.official && currentItem.requestedModel ? currentItem.requestedModel : currentItem.displayModel,
    config,
  );
  const upstreamModel = currentItem?.responseModel || currentItem?.upstreamModel || '';
  const showUpstream = Boolean(upstreamModel && modelName
    && upstreamModel.replace(/^models\//i, '').toLowerCase() !== modelName.replace(/^models\//i, '').toLowerCase());
  const isReported = Boolean(currentItem?.responseModel);
  const modelDetails = currentItem ? [
    `${en ? 'Source' : '会话来源'}: ${display(currentItem.source)}`,
    `${en ? 'Requested model' : '请求模型'}: ${currentItem.requestedModel || (en ? 'Not recorded' : '未记录')}`,
    currentItem.runtimeModel && `${en ? 'Configured mapping' : '配置映射'}: ${currentItem.runtimeModel}`,
    `${en ? 'Sent upstream' : '实际发往'}: ${currentItem.upstreamModel || (en ? 'Not recorded' : '未记录')}`,
    currentItem.responseModel
      ? `${en ? 'Reported upstream' : '实际响应'}: ${currentItem.responseModel}`
      : currentItem.isPending
        ? (en ? 'Waiting for upstream reply confirmation' : '等待上游响应确认')
        : (en ? 'Provider did not return a model identifier' : '服务商未返回具体模型标识'),
  ].filter(Boolean).join('\n') : '';
  const idleText = isGatewayRunning === true
    ? s.topologyTickerGatewayReady
    : isGatewayRunning === false
      ? (en ? 'Proxy service is stopped' : '代理服务未启动')
      : (en ? 'Loading proxy status…' : '正在读取代理状态…');
  const statusClass = currentItem?.statusTone === 'pending'
    ? 'border-sky-200 bg-sky-50 text-sky-700 dark:border-sky-800 dark:bg-sky-950/50 dark:text-sky-300'
    : currentItem?.statusTone === 'success'
      ? 'border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-800 dark:bg-emerald-950/50 dark:text-emerald-300'
      : currentItem?.statusTone === 'error'
        ? 'border-rose-200 bg-rose-50 text-rose-700 dark:border-rose-800 dark:bg-rose-950/50 dark:text-rose-300'
        : 'border-slate-200 bg-slate-50 text-slate-600 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-300';
  const collapseButton = onCollapseClick && (
    <StudioAnimatedIcon
      animation={chevronDown}
      fallback={<ChevronDown size={14} className={isCollapsed ? 'rotate-180' : ''} />}
      size={14}
      interaction="click-toggle"
      active={isCollapsed}
      render={(events, icon) => (
        <button type="button" {...events} onClick={onCollapseClick}
          className="shrink-0 rounded p-1 text-slate-400 hover:bg-slate-200/60 hover:text-slate-600 dark:hover:bg-slate-800 dark:hover:text-slate-200"
          title={isCollapsed
            ? (en ? 'Expand dispatch details' : '展开调度信息')
            : (en ? 'Collapse dispatch details' : '折叠调度信息')}>
          {icon}
        </button>
      )}
    />
  );

  return (
    <div onMouseEnter={() => setIsHovered(true)} onMouseLeave={() => setIsHovered(false)}
      aria-hidden={isCollapsed} inert={isCollapsed}
      className="w-full shrink-0 overflow-hidden select-none border-t transition-colors duration-200"
      style={{
        height: TOPOLOGY_TICKER_HEIGHT,
        boxSizing: 'border-box',
        borderColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-outline, #475569) 40%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
        backgroundColor: isHovered
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 85%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 50%, transparent)',
      }}>
      <TickerContentTransition key={`${language}-${isPrivacy}`} itemKey={currentItem?.id ?? 'idle'}>
        {!currentItem ? (
          <div className="flex h-full min-h-0 items-center justify-between gap-3 px-5 text-xs">
            <div className="flex min-w-0 items-center gap-2.5">
              <GitBranch size={14} className="shrink-0 text-sky-600 dark:text-sky-400" />
              <span className="shrink-0 font-semibold text-slate-800 dark:text-slate-200">{s.topologyTickerLatestDispatch}</span>
              <span className="truncate text-slate-500 dark:text-slate-400">{idleText}</span>
            </div>
            {collapseButton && (
              <div className="flex shrink-0 items-center">
                {collapseButton}
              </div>
            )}
          </div>
        ) : (
          <div className="flex h-full min-h-0 flex-col justify-center gap-1 px-5 py-2 text-xs">
            <div className="flex items-center justify-between gap-3">
              <div className="flex min-w-0 items-center gap-2">
                <GitBranch size={13} className="shrink-0 text-sky-600 dark:text-sky-400" />
                <span className="shrink-0 font-semibold text-slate-800 dark:text-slate-200">
                  {currentItem.official ? s.topologyTickerLatestDispatch : s.topologyTickerLatestCall}
                </span>
                <StudioTooltip position="above" maxWidth={560} className="min-w-0 flex-1" text={modelDetails}>
                  <span className="block truncate text-slate-600 dark:text-slate-300">
                    {en ? 'Session from ' : '来自'}<span className="font-semibold text-sky-800 dark:text-sky-300">{display(currentItem.source)}</span>
                    {currentItem.isSubagent ? (en ? ' (subagent)' : '（子代理）') : ''}
                    {en ? ' chose ' : ' 的会话，选择的是'}
                    {modelName && <><span className="font-semibold text-sky-900 dark:text-sky-200">{modelName}</span>{en ? ' model' : ' 模型'}</>}
                  </span>
                </StudioTooltip>

              </div>
              <div className="flex shrink-0 items-center gap-2">
                {queuedCount > 0 && (
                  <span className="text-[11px] font-medium text-slate-600 dark:text-slate-300"
                    title={en ? `${queuedCount} dispatches waiting` : `${queuedCount} 条调度等待展示`}>
                    {en ? 'Queued' : '待展示'} <span className="font-semibold text-slate-800 dark:text-slate-100">{queuedCount}</span>
                  </span>
                )}
                <span className={`inline-flex items-center gap-1 rounded border px-1.5 py-0.5 text-[11px] ${statusClass}`}>
                  <span className={`h-1.5 w-1.5 rounded-full bg-current ${currentItem.isPending ? 'animate-pulse' : ''}`} />{currentItem.statusText}
                </span>
                {currentItem.timeStr !== '--:--:--' && (
                  <span className="flex items-center gap-1 font-mono text-[11px] tabular-nums text-slate-600 dark:text-slate-300">
                    <Clock size={10} className="text-slate-500 dark:text-slate-400" />{currentItem.timeStr}
                  </span>
                )}
                {collapseButton}
              </div>
            </div>

            <div className="flex min-w-0 items-center justify-between gap-3 text-[11px]">
              <div className="flex min-w-0 items-center gap-2">
                {currentItem.official && <span className="shrink-0 text-slate-600 dark:text-slate-300">{en ? 'Routing strategy:' : '调度策略是'}</span>}
                <StudioTooltip position="above" maxWidth={560}
                  text={display([
                                      currentItem.official ? currentItem.strategyLabel : s.topologyTickerThirdPartyService,
                                      currentItem.reason,
                                      currentItem.hostAccount && `${en ? 'Host account' : '宿主账号'}: ${currentItem.hostAccount}`,
                                      currentItem.reasonDetail,
                                    ].filter(Boolean).join('\n'))}>
                  <span className="inline-flex shrink-0 items-center rounded border border-sky-300 bg-sky-50 px-1.5 py-0.5 font-medium text-sky-800 dark:border-sky-800 dark:bg-sky-950/60 dark:text-sky-300">
                    {currentItem.official ? currentItem.strategyLabel : s.topologyTickerThirdPartyService}
                  </span>
                </StudioTooltip>
                {showUpstream && (
                  <StudioTooltip position="above" maxWidth={560} className="shrink-0" text={modelDetails}>
                    <span className={`inline-flex whitespace-nowrap rounded border px-1.5 py-0.5 font-mono text-[11px] font-medium shadow-2xs ${
                      isReported
                        ? 'border-slate-300/80 bg-white/90 text-slate-700 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200'
                        : 'border-sky-300/70 bg-sky-50/80 text-sky-800 dark:border-sky-800/80 dark:bg-sky-950/40 dark:text-sky-300'
                    }`}>
                      {en ? 'Upstream' : '上游'} {upstreamModel}
                    </span>
                  </StudioTooltip>
                )}
                <span className="min-w-0 truncate text-slate-600 dark:text-slate-300" title={display(currentItem.reason)}>
                  {display(currentItem.reason)}
                </span>

              </div>
              <div className="flex shrink-0 items-center gap-2 font-mono text-[11px] tabular-nums text-slate-600 dark:text-slate-300">

                <span>{currentItem.isPending ? (en ? 'Elapsed' : '已用') : (en ? 'Duration' : '耗时')} <span className="font-semibold text-slate-800 dark:text-slate-100">{formatDuration(currentItem.durationMs)}</span></span>
                {currentItem.outputTokens != null && currentItem.outputTokens > 0 && (
                  <span className="text-purple-600 dark:text-purple-400">{en ? 'Output' : '输出'} {formatTokens(currentItem.outputTokens)} Token</span>
                )}
                {currentItem.cacheHitPercent != null && (
                  <span className="text-emerald-600 dark:text-emerald-400">{en ? 'Cache' : '缓存'} {Number(currentItem.cacheHitPercent.toFixed(1))}%</span>
                )}

              </div>
            </div>
          </div>
        )}
      </TickerContentTransition>
    </div>
  );
};
