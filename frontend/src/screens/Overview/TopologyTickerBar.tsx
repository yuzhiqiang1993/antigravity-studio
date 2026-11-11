import React, { useState, useLayoutEffect, useMemo, useRef, useCallback, useEffect } from 'react';
import { ChevronDown, GitBranch, Clock } from 'lucide-react';
import gsap from 'gsap';
import type { ActivityLog, ActivityPayload, TopologyEvent } from '../../types';
import { StudioTooltip } from '../../components/StudioTooltip';
import { ActivityDetailDialog } from '../Activity/ActivityDetailDialog';
import { StudioApi } from '../../ipc/bindings';
import { popElement } from '../../components/motion/gsapMotion';
import { useReducedMotion } from '../../hooks/useReducedMotion';

import { isPhaseInFlight, maskOverviewEmail, type TopologySession } from './types';
import { useTickerQueue } from './useTickerQueue';
import { buildTickerAttributions } from './tickerAttribution';
import { useTranslation } from '../../i18n';
import { formatDuration, formatTokens } from '../../utils/format';
import { readableModelName } from '../../utils/modelDisplayName';
import { useModelStore } from '../../stores/useModelStore';
import { ContextUsageIndicator } from '../../components/ContextUsageIndicator';
import { resolveModelContextProfile } from '../../utils/modelContextWindow';

// CMP 对齐：66dp 双行（首行来源与状态，次行策略与遥测）。
export const TOPOLOGY_TICKER_HEIGHT = 66;

/**
 * 精简调度理由摘要，去除与账号链路重复的归属尾缀，仅在宽容器中作为决策依据补充展示。
 */
function extractConciseDispatchReason(
  reason: string,
  isPending: boolean,
  statusTone: 'pending' | 'success' | 'error' | 'neutral',
): string {
  const trimmed = reason.trim();
  if (!trimmed || isPending) return '';
  let text = trimmed
    .replace(/\s*·\s*(?:账号未记录|服务商未记录|Account unconfirmed|Serving account not recorded|Provider not recorded)$/i, '')
    .replace(/\s*·\s*(?:账号|服务商|Account|Provider)\s+.+$/i, '')
    .trim();
  if (statusTone === 'error' || statusTone === 'neutral') {
    return text;
  }
  text = text
    .replace(/^Assigned to\s+\S+\s+by\s+/i, '')
    .replace(/[，,]\s*分配给\s+.+$/i, '')
    .replace(/\s*分配给\s+.+$/i, '')
    .replace(/[：:]\s*.+$/, '')
    .trim();
  if (!text || /^(?:由账号|Serving account)/i.test(text) || /^Assigned to\s+/i.test(text)) {
    return '';
  }
  return text.charAt(0).toUpperCase() + text.slice(1);
}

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
  onViewAllLogs?: () => void;
  onLayoutMotion?: (durationMs: number) => void;
}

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
        <div key={`out-${outgoing.key}`} aria-hidden="true" inert className="studio-ticker-outgoing pointer-events-none absolute inset-0">
          {outgoing.content}
        </div>
      )}
      <div key={itemKey} className={reducedMotion ? 'h-full' : 'studio-ticker-enter h-full'}>{children}</div>
    </div>
  );
}

/** Live FIFO only: logs complete known requests, never initiate history playback. */
export const TopologyTickerBar: React.FC<TopologyTickerBarProps> = ({
  activeSessions = [], recentLogs = [], isGatewayRunning, isDark = false,
  isPrivacy = false, isCollapsed = false, onCollapseClick, onViewAllLogs, onLayoutMotion,
}) => {
  const { s, language } = useTranslation();
  const reducedMotion = useReducedMotion();
  const en = language === 'en-US';
  const config = useModelStore((state) => state.config);
  const officialCatalog = useModelStore((state) => state.officialCatalog);
  const [isHovered, setIsHovered] = useState(false);
  const [isTableExpanded, setIsTableExpanded] = useState(true);
  const [filterMode, setFilterMode] = useState<string>('all');
  const [inspectingLog, setInspectingLog] = useState<ActivityLog | null>(null);
  const [inspectingPayload, setInspectingPayload] = useState<ActivityPayload | null>(null);
  const [loadingPayload, setLoadingPayload] = useState(false);

  const tableContentRef = useRef<HTMLDivElement | null>(null);
  const tableArrowIconRef = useRef<HTMLSpanElement | null>(null);
  const tableBodyRef = useRef<HTMLDivElement | null>(null);
  const errorBadgeRef = useRef<HTMLSpanElement | null>(null);
  const isFirstRender = useRef(true);
  const previousTableExpanded = useRef(isTableExpanded);

  const logMap = useMemo(() => {
    const map = new Map<string, ActivityLog>();
    for (const log of recentLogs) {
      if (log?.id) map.set(log.id, log);
    }
    return map;
  }, [recentLogs]);

  const handleInspectLog = useCallback(async (logId: string) => {
    const log = logMap.get(logId);
    if (!log) return;
    setInspectingLog(log);
    if (log.has_payload) {
      setLoadingPayload(true);
      try {
        const payload = await StudioApi.getLogPayload(log.id);
        setInspectingPayload(payload);
      } catch {
        setInspectingPayload(null);
      } finally {
        setLoadingPayload(false);
      }
    } else {
      setInspectingPayload(null);
    }
  }, [logMap]);

  const handleCloseInspect = useCallback(() => {
    setInspectingLog(null);
    setInspectingPayload(null);
  }, []);

  const liveIds = useMemo(() => new Set(activeSessions
    .filter((session) => isPhaseInFlight(session.phase) && session.exitAlpha > 0)
    .map((session) => session.requestId)), [activeSessions]);
  const candidates = useMemo(() => buildTickerAttributions(activeSessions, recentLogs, language, isPrivacy),
    [activeSessions, recentLogs, language, isPrivacy]);
  const { currentItem, queuedCount } = useTickerQueue(candidates, liveIds, false);

  const allDispatches = useMemo(
    () => [...candidates].reverse().slice(0, 20),
    [candidates]
  );

  const strategyFacets = useMemo(() => {
    const counts = new Map<string, number>();
    for (const d of allDispatches) {
      const label = d.official ? d.strategyLabel : (d.provider || '第三方服务');
      if (label && label !== '策略未记录' && label !== 'Strategy not recorded') {
        counts.set(label, (counts.get(label) || 0) + 1);
      }
    }
    return Array.from(counts.entries()).map(([label, count]) => ({ label, count }));
  }, [allDispatches]);

  const errorCount = useMemo(() =>
    allDispatches.filter((d) => d.statusTone === 'error').length,
    [allDispatches]);

  const displayDispatches = useMemo(() => {
    let list = allDispatches;
    if (filterMode === 'error') {
      list = list.filter((d) => d.statusTone === 'error');
    } else if (filterMode !== 'all') {
      list = list.filter((d) => (d.official ? d.strategyLabel : (d.provider || '第三方服务')) === filterMode);
    }
    return list.slice(0, 20);
  }, [allDispatches, filterMode]);
  // A retiring queue item may no longer be in the current input; apply privacy at render too.
  const display = (text: string) => isPrivacy
    ? text.replace(/[A-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Z0-9-]+(?:\.[A-Z0-9-]+)*/gi, maskOverviewEmail)
    : text;
  const modelName = currentItem && readableModelName(
    currentItem.requestedModel || currentItem.runtimeModel,
    currentItem.official && currentItem.requestedModel ? currentItem.requestedModel : currentItem.displayModel,
    config,
  );
  const upstreamModel = (currentItem?.responseModel || currentItem?.upstreamModel || '').replace(/^models\//i, '').trim();
  const showUpstream = Boolean(upstreamModel);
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
    ? 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_35%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] text-[var(--studio-text-accent)]'
    : currentItem?.statusTone === 'success'
      ? 'border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-800 dark:bg-emerald-950/50 dark:text-emerald-300'
      : currentItem?.statusTone === 'error'
        ? 'border-rose-200 bg-rose-50 text-rose-700 dark:border-rose-800 dark:bg-rose-950/50 dark:text-rose-300'
        : 'border-slate-200 bg-slate-50 text-slate-600 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-300';
  const handleToggleTable = () => {
    setIsTableExpanded((prev) => {
      const next = !prev;
      onLayoutMotion?.(320);
      return next;
    });
  };

  const handleFilterSelect = (mode: string) => {
    setFilterMode(mode);
    if (!isTableExpanded) {
      setIsTableExpanded(true);
      onLayoutMotion?.(320);
    }
  };

  // 1. GSAP 精准驱动表格折叠/展开箭头 180 度翻转动效
  useLayoutEffect(() => {
    const arrow = tableArrowIconRef.current;
    if (!arrow) return;
    if (isFirstRender.current || reducedMotion) {
      gsap.set(arrow, { rotation: isTableExpanded ? 180 : 0 });
      return;
    }
    const tween = gsap.to(arrow, {
      rotation: isTableExpanded ? 180 : 0,
      duration: 0.28,
      ease: 'power2.out',
      overwrite: 'auto',
    });
    return () => { tween.kill(); };
  }, [isTableExpanded, reducedMotion]);

  // 2. GSAP 驱动表格内容高度从 0 到真实高度及透明度渐变手风琴动效
  useLayoutEffect(() => {
    const el = tableContentRef.current;
    if (!el) return;

    const changed = previousTableExpanded.current !== isTableExpanded;
    previousTableExpanded.current = isTableExpanded;
    if (isFirstRender.current || reducedMotion || !changed) {
      if (!isTableExpanded) {
        gsap.set(el, { height: 0, autoAlpha: 0, overflow: 'hidden', display: 'none' });
      } else {
        gsap.set(el, { height: 'auto', autoAlpha: 1, overflow: 'visible', display: 'block' });
      }
      return;
    }

    if (isTableExpanded) {
      el.style.display = 'block';
      el.style.overflow = 'hidden';
      // 临时测量自适应目标高度
      gsap.set(el, { height: 'auto', autoAlpha: 0 });
      const targetHeight = el.scrollHeight;
      gsap.set(el, { height: 0, autoAlpha: 0 });

      gsap.to(el, {
        height: targetHeight,
        autoAlpha: 1,
        duration: 0.32,
        ease: 'power3.out',
        overwrite: 'auto',
        onComplete: () => {
          if (tableContentRef.current) {
            tableContentRef.current.style.height = 'auto';
            tableContentRef.current.style.overflow = 'visible';
          }
        },
      });
    } else {
      const currentHeight = el.offsetHeight;
      el.style.overflow = 'hidden';

      gsap.fromTo(
        el,
        { height: currentHeight, autoAlpha: 1 },
        {
          height: 0,
          autoAlpha: 0,
          duration: 0.25,
          ease: 'power3.inOut',
          overwrite: 'auto',
          onComplete: () => {
            if (tableContentRef.current) {
              tableContentRef.current.style.height = '0px';
              tableContentRef.current.style.overflow = 'hidden';
              tableContentRef.current.style.display = 'none';
            }
          },
        }
      );
    }
    return () => { gsap.killTweensOf(el); };
  }, [isTableExpanded, reducedMotion]);

  // 3. 抽屉展开或过滤切换时，调度数据行交错（stagger）丝滑入场
  const previousRowsKey = useRef('');
  useLayoutEffect(() => {
    const key = `${isTableExpanded}:${filterMode}:${displayDispatches.length}`;
    const changed = previousRowsKey.current !== key;
    previousRowsKey.current = key;
    if (!isTableExpanded || !tableBodyRef.current) return;
    const rows = tableBodyRef.current.querySelectorAll('.dispatch-table-row');
    if (rows.length === 0) return;
    if (reducedMotion || !changed) {
      gsap.set(rows, { autoAlpha: 1, y: 0 });
      return;
    }

    const tween = gsap.fromTo(
      rows,
      { autoAlpha: 0, y: 6 },
      {
        autoAlpha: 1,
        y: 0,
        duration: 0.22,
        stagger: 0.025,
        ease: 'power2.out',
        overwrite: 'auto',
        clearProps: 'transform',
      }
    );
    return () => {
      tween.kill();
      gsap.set(rows, { autoAlpha: 1, y: 0 });
    };
  }, [filterMode, displayDispatches.length, isTableExpanded, reducedMotion]);

  // 4. 异常数量增加时的微弹跳动画
  const prevErrorCount = useRef(errorCount);
  useEffect(() => {
    const badge = errorBadgeRef.current;
    if (reducedMotion && badge) gsap.set(badge, { scale: 1 });
    if (!reducedMotion && prevErrorCount.current !== errorCount && errorCount > 0) {
      popElement(badge, 1.25);
    }
    prevErrorCount.current = errorCount;
    return () => { if (badge) gsap.killTweensOf(badge); };
  }, [errorCount, reducedMotion]);

  useEffect(() => {
    isFirstRender.current = false;
  }, []);

  const collapseButton = onCollapseClick ? (
    <button
      type="button"
      onClick={onCollapseClick}
      aria-expanded={!isCollapsed}
      className="shrink-0 rounded p-1 text-slate-400 hover:bg-slate-200/60 hover:text-slate-600 dark:hover:bg-slate-800 dark:hover:text-slate-200 cursor-pointer transition-colors active:scale-95"
      title={isCollapsed
        ? (s.topologyTickerExpand || (en ? 'Expand dispatch details' : '展开调度信息'))
        : (s.topologyTickerCollapse || (en ? 'Collapse dispatch details' : '折叠调度信息'))}
    >
      <ChevronDown size={14} className={`transition-transform duration-200 ${!isCollapsed ? 'rotate-180' : ''}`} />
    </button>
  ) : null;

  const tableCollapseButton = (
    <button
      type="button"
      onClick={handleToggleTable}
      aria-expanded={isTableExpanded}
      className="shrink-0 rounded p-1 text-slate-400 hover:bg-slate-200/60 hover:text-slate-600 dark:hover:bg-slate-800 dark:hover:text-slate-200 cursor-pointer transition-colors active:scale-95"
      title={isTableExpanded
        ? (s.dispatchTableCollapse || (en ? 'Collapse dispatch details' : '收起调度记录'))
        : (s.dispatchTableExpand || (en ? 'Expand dispatch details' : '展开调度记录'))}
    >
      <span ref={tableArrowIconRef} className="inline-flex items-center justify-center w-3.5 h-3.5">
        <ChevronDown size={14} />
      </span>
    </button>
  );

  return (
    <div className="w-full shrink-0">
      {/* 1. 顶部：调度信息区域（由右上角 collapseButton 独立控制折叠与展开，不影响底部表格） */}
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
              <div className="w-full flex h-full min-h-0 items-center justify-between gap-3 px-6 text-xs">
                <div className="flex min-w-0 items-center gap-2.5">
                  <GitBranch size={14} className="shrink-0 text-[var(--md-sys-color-primary)]" />
                  <span className="shrink-0 font-bold text-[var(--studio-text-primary)]">{s.topologyTickerLatestDispatch}</span>
                  <span className="truncate text-[var(--studio-text-muted)]">{idleText}</span>
                </div>
                <div className="flex shrink-0 items-center">
                  {collapseButton}
                </div>
              </div>
            ) : (
              <div className="w-full flex h-full min-h-0 flex-col justify-center gap-1.5 px-6 py-2 text-xs">
                <div className="flex items-center justify-between gap-3">
                  <div className="flex min-w-0 items-center gap-2">
                    <GitBranch size={14} className="shrink-0 text-[var(--md-sys-color-primary)]" />
                    <span className="shrink-0 font-bold text-[var(--studio-text-primary)] text-xs">
                      {currentItem.official ? s.topologyTickerLatestDispatch : s.topologyTickerLatestCall}
                    </span>
                    <StudioTooltip position="above" maxWidth={560} className="min-w-0 flex-1" text={modelDetails}>
                      <span className="block truncate text-[var(--studio-text-secondary)] text-xs">
                        {en ? 'Session from ' : '来自 '}<span className="font-bold text-[var(--studio-text-primary)]">{display(currentItem.source)}</span>
                        {currentItem.isSubagent ? (en ? ' (subagent)' : '（子代理）') : ''}
                        {en ? ' chose ' : ' 的会话，选择模型 '}
                        {modelName && <><span className="font-bold font-mono text-[var(--studio-text-accent)]">{modelName}</span>{en ? ' model' : ''}</>}
                      </span>
                    </StudioTooltip>
                  </div>
                  <div className="flex shrink-0 items-center gap-2">
                    {queuedCount > 0 && (
                      <span className="text-xs font-medium text-[var(--studio-text-secondary)]"
                        title={en ? `${queuedCount} dispatches waiting` : `${queuedCount} 条调度等待展示`}>
                        {en ? 'Queued' : '待展示'} <span className="font-bold font-mono text-[var(--studio-text-primary)]">{queuedCount}</span>
                      </span>
                    )}
                    <span className={`inline-flex items-center gap-1.5 rounded-md border px-2 py-0.5 text-xs font-bold font-mono ${statusClass}`}>
                      <span className={`h-1.5 w-1.5 rounded-full bg-current ${currentItem.isPending ? 'animate-pulse' : ''}`} />{currentItem.statusText}
                    </span>
                    {currentItem.timeStr !== '--:--:--' && (
                      <span className="flex items-center gap-1 font-mono text-xs tabular-nums font-semibold text-[var(--studio-text-secondary)]">
                        <Clock size={11} className="text-[var(--studio-text-muted)]" />{currentItem.timeStr}
                      </span>
                    )}
                    {collapseButton}
                  </div>
                </div>

                <div className="flex min-w-0 items-center justify-between gap-3 text-xs">
                  <div className="flex min-w-0 items-center gap-2">
                    {currentItem.official && <span className="shrink-0 text-[var(--studio-text-muted)] font-medium">{en ? 'Routing strategy:' : '调度策略'}</span>}
                    <StudioTooltip position="above" maxWidth={560}
                      text={display([
                        currentItem.official ? currentItem.strategyLabel : s.topologyTickerThirdPartyService,
                        currentItem.reason,
                        currentItem.hostAccount && `${en ? 'Host account' : '宿主账号'}: ${currentItem.hostAccount}`,
                        currentItem.reasonDetail,
                      ].filter(Boolean).join('\n'))}>
                      <span className="inline-flex shrink-0 items-center rounded-md border border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] px-2 py-0.5 font-semibold text-xs text-[var(--studio-text-primary)]">
                        {currentItem.official ? currentItem.strategyLabel : s.topologyTickerThirdPartyService}
                      </span>
                    </StudioTooltip>
                    {showUpstream && (
                      <StudioTooltip position="above" maxWidth={560} className="shrink-0" text={modelDetails}>
                        <span className={`inline-flex whitespace-nowrap rounded-md border px-2 py-0.5 font-mono text-xs font-bold shadow-2xs ${
                          isReported
                            ? 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)]'
                            : 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_40%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_12%,transparent)] text-[var(--studio-text-accent)]'
                        }`}>
                          {en ? 'Upstream' : '上游'} {upstreamModel}
                        </span>
                      </StudioTooltip>
                    )}
                    <span className="min-w-0 truncate text-[var(--studio-text-secondary)] font-normal text-xs" title={display(currentItem.reason)}>
                      {display(currentItem.reason)}
                    </span>
                  </div>
                  <div className="flex shrink-0 items-center gap-2.5 font-mono text-xs tabular-nums text-[var(--studio-text-secondary)]">
                    <span>{currentItem.isPending ? (en ? 'Elapsed' : '已用') : (en ? 'Duration' : '耗时')} <span className="font-bold text-[var(--studio-text-primary)]">{formatDuration(currentItem.durationMs)}</span></span>
                    {currentItem.firstTokenMs != null && currentItem.firstTokenMs > 0 && (
                      <span>TTFT <span className="font-bold text-[var(--studio-text-primary)]">{formatDuration(currentItem.firstTokenMs)}</span></span>
                    )}
                    {currentItem.tokensPerSecond != null && currentItem.tokensPerSecond > 0 && (
                      <span className="font-bold text-sky-700 dark:text-sky-300">{Math.round(currentItem.tokensPerSecond)} tok/s</span>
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
                        <span className="font-bold text-indigo-700 dark:text-indigo-300">Ctx {formatTokens(currentItem.contextTokens)}</span>
                      </ContextUsageIndicator>
                    )}
                    {currentItem.inputTokens != null && currentItem.inputTokens > 0 && (
                      <span className="font-bold text-[var(--studio-text-secondary)]">{en ? 'In' : '输入'} {formatTokens(currentItem.inputTokens)}</span>
                    )}
                    {currentItem.outputTokens != null && currentItem.outputTokens > 0 && (
                      <span className="font-bold text-purple-700 dark:text-purple-300">{en ? 'Out' : '输出'} {formatTokens(currentItem.outputTokens)}</span>
                    )}
                    {currentItem.cacheHitPercent != null && (
                      <span className="font-bold text-emerald-700 dark:text-emerald-400">{en ? 'Cache' : '缓存'} {Number(currentItem.cacheHitPercent.toFixed(1))}%</span>
                    )}
                  </div>
                </div>
              </div>
            )}
          </TickerContentTransition>
        </div>
      </div>

      {/* 2. 底部：最近调度记录区域（由右上角 tableCollapseButton 独立控制表格折叠与展开） */}
      <div
        data-dispatch-table="true"
        className="border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_70%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface)_96%,transparent)] py-3 select-text"
      >
        <div className="w-full px-6">
          <div className={`flex items-center justify-between pb-2.5 ${isTableExpanded ? 'mb-1.5 border-b border-[var(--md-sys-color-outline-variant)]' : ''} text-xs`}>
            <div className="flex items-center gap-3">
              <span className="font-bold text-[var(--studio-text-primary)] text-[13px] tracking-tight">
                {s.dispatchTableTitle || '最近调度记录'}
              </span>

              {/* 快捷过滤药丸组 */}
              <div className="flex items-center gap-1 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_35%,transparent)] p-0.5 rounded-lg border border-[var(--md-sys-color-outline-variant)]">
                <button
                  type="button"
                  onClick={() => handleFilterSelect('all')}
                  className={`px-2.5 py-1 text-xs rounded-md transition-all active:scale-95 cursor-pointer ${
                    filterMode === 'all'
                      ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] shadow-2xs font-bold'
                      : 'text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] font-semibold'
                  }`}
                >
                  {s.dispatchTableFilterAll || '全部'} ({allDispatches.length})
                </button>
                {strategyFacets.map((facet) => {
                  const isSelected = filterMode === facet.label;
                  return (
                    <button
                      key={facet.label}
                      type="button"
                      onClick={() => handleFilterSelect(isSelected ? 'all' : facet.label)}
                      className={`px-2.5 py-1 text-xs rounded-md transition-all active:scale-95 cursor-pointer flex items-center gap-1.5 ${
                        isSelected
                          ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-accent)] shadow-2xs font-bold'
                          : 'text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] font-semibold'
                      }`}
                    >
                      <span>{facet.label}</span>
                      <span
                        className={`inline-block px-1.5 py-0.5 text-[10.5px] rounded-full font-bold font-mono leading-none ${
                          isSelected
                            ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_18%,transparent)] text-[var(--studio-text-accent)]'
                            : 'bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] text-[var(--studio-text-secondary)]'
                        }`}
                      >
                        {facet.count}
                      </span>
                    </button>
                  );
                })}
                <button
                  type="button"
                  onClick={() => handleFilterSelect(filterMode === 'error' ? 'all' : 'error')}
                  className={`px-2.5 py-1 text-xs rounded-md transition-all active:scale-95 cursor-pointer flex items-center gap-1.5 ${
                    filterMode === 'error'
                      ? 'bg-rose-500/15 text-rose-700 dark:text-rose-300 shadow-2xs font-bold border border-rose-500/30'
                      : 'text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] font-semibold'
                  }`}
                >
                  <span>{s.dispatchTableFilterErrors || '异常与限流'}</span>
                  {errorCount > 0 && (
                    <span
                      ref={errorBadgeRef}
                      className="inline-block px-1.5 py-0.5 text-[10.5px] rounded-full bg-rose-500/20 text-rose-700 dark:text-rose-300 font-bold font-mono leading-none"
                    >
                      {errorCount}
                    </span>
                  )}
                </button>
              </div>
            </div>

            <div className="flex items-center gap-2">
              {onViewAllLogs && (
                <button
                  type="button"
                  onClick={onViewAllLogs}
                  className="text-xs font-semibold text-[var(--md-sys-color-primary)] hover:underline cursor-pointer flex items-center gap-1 active:scale-95 transition-transform"
                >
                  <span>{s.dispatchTableOpenAll || '查看完整日志 ↗'}</span>
                </button>
              )}
              {tableCollapseButton}
            </div>
          </div>

          {/* 表格内容区域（采用三区容器查询响应式流转行：宽屏展示完整链路与理由，窄屏自动让位关键标识） */}
          <div ref={tableContentRef} className="@container">
            {/* 三区对齐表头：左侧时间轨道 · 中间流转主链 · 右侧遥测与耗时锚点 */}
            <div className="flex items-center justify-between gap-4 py-2 px-3 text-xs font-bold text-[var(--studio-text-secondary)] border-b border-[var(--md-sys-color-outline-variant)] tracking-wide">
              <div className="flex items-center gap-4 min-w-0 flex-1">
                <span className="w-[74px] shrink-0">{s.dispatchTableColTime || '时间'}</span>
                <span className="min-w-0 truncate">
                  {en ? 'Source, Model & Routing Decision' : '来源 · 请求模型与调度决策'}
                </span>
              </div>
              <div className="flex items-center gap-4 @[960px]:gap-5 shrink-0">
                <span className="hidden @[780px]:block text-right w-[144px] @[1020px]:w-[172px]">
                  {en ? 'In / Out · Cache' : '输入输出 / 缓存'}
                </span>
                <span className="text-right min-w-[104px] @[780px]:w-[108px] @[1020px]:w-[116px]">
                  {en ? 'Context / TPS' : '上下文 / 速率'}
                </span>
                <span className="text-right w-[88px] shrink-0">
                  {s.dispatchTableColDuration || '耗时与状态'}
                </span>
              </div>
            </div>

            {displayDispatches.length > 0 ? (
              <div ref={tableBodyRef} className="divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_40%,transparent)]">
              {displayDispatches.map((dispatch) => {
                const accountDisplay = dispatch.official ? dispatch.account : (dispatch.provider || '--');
                const modelDisplay = readableModelName(
                  dispatch.requestedModel || dispatch.runtimeModel,
                  dispatch.official && dispatch.requestedModel ? dispatch.requestedModel : dispatch.displayModel,
                  config,
                );
                const rowUpstreamModel = (dispatch.responseModel || dispatch.upstreamModel || '').replace(/^models\//i, '').trim();
                const isUpstreamDifferent = Boolean(
                  rowUpstreamModel && rowUpstreamModel.toLowerCase() !== modelDisplay.replace(/^models\//i, '').toLowerCase()
                );
                const rowModelTooltip = [
                  `${en ? 'Requested model' : '请求模型'}: ${dispatch.requestedModel || modelDisplay}`,
                  dispatch.runtimeModel && `${en ? 'Configured mapping' : '配置映射'}: ${dispatch.runtimeModel}`,
                  dispatch.upstreamModel && `${en ? 'Sent upstream' : '实际发往'}: ${dispatch.upstreamModel}`,
                  dispatch.responseModel && `${en ? 'Reported upstream' : '实际响应'}: ${dispatch.responseModel}`,
                ].filter(Boolean).join('\n');

                const hasDifferentHost = Boolean(dispatch.hostAccount && dispatch.account && dispatch.hostAccount !== dispatch.account);
                const rowAccountTooltip = hasDifferentHost
                  ? [
                      en ? '【Relayed Dispatch】' : '【代跑调度】',
                      `${en ? 'Host Account' : '宿主账号'}: ${dispatch.hostAccount}`,
                      `${en ? 'Serving Account' : '承接账号'}: ${accountDisplay}`,
                      dispatch.strategyLabel && `${en ? 'Strategy' : '调度策略'}: ${dispatch.strategyLabel}`,
                      dispatch.reason && `${en ? 'Reason' : '选号原因'}: ${dispatch.reason}`,
                    ].filter(Boolean).join('\n')
                  : [
                      `${en ? 'Serving Account' : '承接账号'}: ${accountDisplay}`,
                      dispatch.strategyLabel && `${en ? 'Strategy' : '调度策略'}: ${dispatch.strategyLabel}`,
                      dispatch.reason && dispatch.reason !== dispatch.strategyLabel && `${en ? 'Reason' : '选号原因'}: ${dispatch.reason}`,
                    ].filter(Boolean).join('\n');

                const strategyDisplay = dispatch.official ? dispatch.strategyLabel : s.topologyTickerThirdPartyService;
                const duration = dispatch.durationMs;
                const conciseReason = extractConciseDispatchReason(dispatch.reason, dispatch.isPending, dispatch.statusTone);

                const durationDotColor = dispatch.statusTone === 'error'
                  ? 'bg-rose-500'
                  : dispatch.statusTone !== 'success'
                    ? 'bg-slate-400'
                    : duration < 5000
                      ? 'bg-emerald-500'
                      : duration < 15000
                        ? 'bg-sky-500'
                        : 'bg-amber-500';

                const hasLogDetail = logMap.has(dispatch.id);

                return (
                  <div
                    key={dispatch.id}
                    onClick={() => hasLogDetail && handleInspectLog(dispatch.id)}
                    aria-label={hasLogDetail ? (s.dispatchTableClickDetailHint || '点击查看本次调度完整决策与报文') : undefined}
                    className={`dispatch-table-row flex items-center justify-between gap-4 py-2.5 px-3 text-xs rounded-md transition-colors duration-150 ${
                      hasLogDetail ? 'cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-high)_70%,transparent)]' : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container)_50%,transparent)]'
                    } ${dispatch.isPending ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)]' : ''}`}
                  >
                      {/* 左区 + 中区组合：保证时间轨道与中间流转区在任意窗口宽度严格对齐表头 */}
                      <div className="flex items-center gap-4 min-w-0 flex-1">
                        {/* 1. 左侧时间锚点 */}
                        <div className="w-[74px] shrink-0 flex items-center gap-1.5 font-mono text-[var(--studio-text-primary)] text-xs font-semibold tabular-nums whitespace-nowrap">
                          {dispatch.isPending ? (
                            <span className="w-2 h-2 rounded-full bg-[var(--md-sys-color-primary)] animate-pulse shrink-0" />
                          ) : (
                            <span className={`w-1.5 h-1.5 rounded-full ${durationDotColor} shrink-0 opacity-75`} />
                          )}
                          <span>{dispatch.timeStr}</span>
                        </div>

                        {/* 2. 中间流转主链（统一无边框规整双行：第1行来源与模型，第2行策略、账号与决策理由） */}
                        <div className="min-w-0 flex-1 flex flex-col justify-center gap-1.5">
                          {/* 第 1 行：来源工具 · 子代理标识 · 模型路由 */}
                          <div className="flex items-center gap-1.5 min-w-0 leading-tight">
                            <span className="shrink-0 font-semibold text-[var(--studio-text-primary)] text-xs whitespace-nowrap">
                              {dispatch.source}
                            </span>
                            {dispatch.isSubagent && (
                              <span
                                className="inline-flex items-center px-1.5 py-[1px] rounded text-[10px] font-semibold bg-indigo-500/12 text-indigo-700 dark:text-indigo-300 shrink-0 leading-tight"
                                title={en ? 'Subagent session' : '子代理会话'}
                              >
                                {s.dispatchTableSubagentBadge || '子代理'}
                              </span>
                            )}
                            <span className="shrink-0 text-[var(--studio-text-muted)] opacity-45 select-none">·</span>
                            <StudioTooltip position="above" maxWidth={480} className="min-w-0 flex items-center gap-1.5 overflow-hidden" text={rowModelTooltip}>
                              {isUpstreamDifferent ? (
                                <div className="flex items-center gap-1.5 min-w-0">
                                  <span className="hidden @[760px]:inline font-mono text-[11px] text-[var(--studio-text-muted)] line-through opacity-75 truncate">
                                    {modelDisplay}
                                  </span>
                                  <span className="text-[11px] text-[var(--studio-text-accent)] font-bold shrink-0">➔</span>
                                  <span className="font-mono text-xs text-[var(--studio-text-accent)] font-bold truncate">
                                    {rowUpstreamModel}
                                  </span>
                                </div>
                              ) : (
                                <span className="font-mono text-xs font-semibold text-[var(--studio-text-accent)] truncate">
                                  {modelDisplay}
                                </span>
                              )}
                            </StudioTooltip>
                          </div>

                          {/* 第 2 行：策略柔底徽标 · 账号链路 · 自适应决策依据 */}
                          <div className="flex items-center gap-2 min-w-0 leading-tight">
                            <span className="inline-flex items-center px-1.5 py-[1px] rounded text-[10.5px] font-medium bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_65%,transparent)] text-[var(--studio-text-secondary)] shrink-0 leading-tight">
                              {strategyDisplay}
                            </span>
                            <StudioTooltip position="above" maxWidth={520} className="min-w-0 flex items-center gap-1 overflow-hidden shrink" text={rowAccountTooltip}>
                              {hasDifferentHost ? (
                                <div className="flex items-center gap-1 min-w-0">
                                  <span className="hidden @[760px]:inline font-mono text-[11px] text-[var(--studio-text-muted)] line-through opacity-75 truncate">
                                    {dispatch.hostAccount}
                                  </span>
                                  <span className="text-emerald-600 dark:text-emerald-400 font-bold text-[11px] shrink-0">➔</span>
                                  <span className="font-mono text-xs text-emerald-700 dark:text-emerald-400 font-bold truncate">
                                    {accountDisplay}
                                  </span>
                                </div>
                              ) : (
                                <span className={`font-mono truncate text-xs font-medium ${accountDisplay === '--' ? 'text-[var(--studio-text-muted)]' : 'text-[var(--studio-text-secondary)]'}`}>
                                  {accountDisplay}
                                </span>
                              )}
                            </StudioTooltip>
                            {conciseReason && (
                              <span
                                className={`hidden @[960px]:inline min-w-0 flex-1 truncate text-[11px] ${
                                  dispatch.statusTone === 'error'
                                    ? 'text-rose-600 dark:text-rose-400 font-medium'
                                    : 'text-[var(--studio-text-muted)]'
                                }`}
                                title={dispatch.reason}
                              >
                                · {conciseReason}
                              </span>
                            )}
                          </div>
                        </div>
                      </div>

                      {/* 3. 右侧遥测仪表集群：输入输出/缓存 · 上下文/速率 · 耗时/TTFT */}
                      <div className="flex items-center gap-4 @[960px]:gap-5 shrink-0">
                        {/* 输入输出与缓存命中（桌面宽度独立成列，避免挤压上下文环形锚点） */}
                        <div
                          className="hidden @[780px]:flex flex-col items-end justify-center gap-1 w-[144px] @[1020px]:w-[172px] font-mono text-xs tabular-nums whitespace-nowrap"
                          title={[
                            dispatch.inputTokens != null && dispatch.inputTokens > 0
                              ? `${en ? 'Input (uncached)' : '输入 (未缓存)'}: ${dispatch.inputTokens.toLocaleString()}`
                              : null,
                            dispatch.cacheReadTokens != null && dispatch.cacheReadTokens > 0
                              ? `${en ? 'Cache read' : '缓存读取'}: ${dispatch.cacheReadTokens.toLocaleString()}`
                              : null,
                            dispatch.cacheWriteTokens != null && dispatch.cacheWriteTokens > 0
                              ? `${en ? 'Cache write' : '缓存写入'}: ${dispatch.cacheWriteTokens.toLocaleString()}`
                              : null,
                            dispatch.outputTokens != null && dispatch.outputTokens > 0
                              ? `${en ? 'Output' : '输出'}: ${dispatch.outputTokens.toLocaleString()}`
                              : null,
                            dispatch.totalTokens != null && dispatch.totalTokens > 0
                              ? `${en ? 'Total' : '总计'}: ${dispatch.totalTokens.toLocaleString()}`
                              : null,
                          ]
                            .filter(Boolean)
                            .join(' · ')}
                        >
                          {(dispatch.inputTokens != null && dispatch.inputTokens > 0) ||
                          (dispatch.outputTokens != null && dispatch.outputTokens > 0) ||
                          (dispatch.cacheHitPercent != null && dispatch.cacheHitPercent > 0) ? (
                            <>
                              {((dispatch.inputTokens != null && dispatch.inputTokens > 0) ||
                                (dispatch.outputTokens != null && dispatch.outputTokens > 0)) && (
                                <span className="flex items-center justify-end gap-1.5 leading-tight text-[11.5px]">
                                  {dispatch.inputTokens != null && dispatch.inputTokens > 0 && (
                                    <span className="inline-flex items-baseline gap-0.5">
                                      <span className="text-[10.5px] font-normal text-[var(--studio-text-muted)]">In</span>
                                      <span className="font-semibold text-[var(--studio-text-secondary)]">
                                        {formatTokens(dispatch.inputTokens)}
                                      </span>
                                    </span>
                                  )}
                                  {dispatch.inputTokens != null &&
                                    dispatch.inputTokens > 0 &&
                                    dispatch.outputTokens != null &&
                                    dispatch.outputTokens > 0 && (
                                      <span className="text-[var(--studio-text-muted)] opacity-40">/</span>
                                    )}
                                  {dispatch.outputTokens != null && dispatch.outputTokens > 0 && (
                                    <span className="inline-flex items-baseline gap-0.5">
                                      <span className="text-[10.5px] font-normal text-[var(--studio-text-muted)]">Out</span>
                                      <span className="font-semibold text-[var(--studio-text-primary)]">
                                        {formatTokens(dispatch.outputTokens)}
                                      </span>
                                    </span>
                                  )}
                                </span>
                              )}
                              {dispatch.cacheHitPercent != null && dispatch.cacheHitPercent > 0 && (
                                <span className="flex items-center justify-end gap-1 text-[11px] font-semibold leading-tight text-emerald-700 dark:text-emerald-400">
                                  <span>Cache {Number(dispatch.cacheHitPercent.toFixed(0))}%</span>
                                  {dispatch.cacheReadTokens != null && dispatch.cacheReadTokens > 0 && (
                                    <span className="hidden @[1020px]:inline font-normal opacity-80">
                                      ({formatTokens(dispatch.cacheReadTokens)})
                                    </span>
                                  )}
                                </span>
                              )}
                            </>
                          ) : (
                            <span className="text-[var(--studio-text-muted)]">—</span>
                          )}
                        </div>

                        {/* 上下文水位与生成速率（环形图标严格右对齐，便于逐行扫视） */}
                        <div className="min-w-[104px] @[780px]:w-[108px] @[1020px]:w-[116px] flex flex-col items-end justify-center gap-1 font-mono text-xs tabular-nums whitespace-nowrap">
                          {(dispatch.contextTokens != null && dispatch.contextTokens > 0) ||
                          (dispatch.totalTokens != null && dispatch.totalTokens > 0) ? (
                            <>
                              <span className="flex items-center justify-end leading-tight">
                                {dispatch.contextTokens != null && dispatch.contextTokens > 0 ? (
                                  <ContextUsageIndicator
                                    contextTokens={dispatch.contextTokens}
                                    contextLimit={resolveModelContextProfile(
                                      [dispatch.upstreamModel, dispatch.runtimeModel, dispatch.requestedModel],
                                      config,
                                      officialCatalog,
                                    )}
                                    breakdown={dispatch.contextBreakdown}
                                    size="xs"
                                  >
                                    <span className="font-bold text-[var(--studio-text-primary)]">
                                      Ctx {formatTokens(dispatch.contextTokens)}
                                    </span>
                                  </ContextUsageIndicator>
                                ) : (
                                  <span className="font-bold text-[var(--studio-text-primary)]">
                                    {`${formatTokens(dispatch.totalTokens!)} tok`}
                                  </span>
                                )}
                              </span>
                              {((dispatch.tokensPerSecond != null && dispatch.tokensPerSecond > 0) ||
                                (dispatch.cacheHitPercent != null && dispatch.cacheHitPercent > 0)) && (
                                <span className="flex items-center justify-end gap-1.5 text-[11px] font-bold leading-tight">
                                  {dispatch.cacheHitPercent != null && dispatch.cacheHitPercent > 0 && (
                                    <span className="inline @[780px]:hidden text-emerald-700 dark:text-emerald-400">
                                      Cache {Number(dispatch.cacheHitPercent.toFixed(0))}%
                                    </span>
                                  )}
                                  {dispatch.cacheHitPercent != null &&
                                    dispatch.cacheHitPercent > 0 &&
                                    dispatch.tokensPerSecond != null &&
                                    dispatch.tokensPerSecond > 0 && (
                                      <span className="inline @[780px]:hidden text-[var(--studio-text-muted)] opacity-50">
                                        ·
                                      </span>
                                    )}
                                  {dispatch.tokensPerSecond != null && dispatch.tokensPerSecond > 0 && (
                                    <span className="text-sky-700 dark:text-sky-300">
                                      {Math.round(dispatch.tokensPerSecond)} tok/s
                                    </span>
                                  )}
                                </span>
                              )}
                            </>
                          ) : (
                            <span className="text-[var(--studio-text-muted)]">—</span>
                          )}
                        </div>

                        {/* 耗时与首字/状态 */}
                        <div className="w-[88px] shrink-0 flex flex-col items-end justify-center gap-1 font-mono text-xs tabular-nums whitespace-nowrap">
                          <div className="flex items-center justify-end gap-1.5 leading-tight">
                            {dispatch.isPending ? (
                              <>
                                <span className="w-2 h-2 rounded-full bg-sky-500 animate-pulse shrink-0" />
                                <span className="font-bold text-sky-700 dark:text-sky-300 text-xs">
                                  {s.dispatchTableInFlight || '处理中'}
                                </span>
                              </>
                            ) : (
                              <>
                                <span className={`w-1.5 h-1.5 rounded-full ${durationDotColor} shrink-0`} />
                                <span className="font-bold text-[var(--studio-text-primary)] text-xs">
                                  {formatDuration(duration)}
                                </span>
                              </>
                            )}
                          </div>
                          {!dispatch.isPending && dispatch.statusTone === 'error' ? (
                            <span className="text-[11px] font-bold text-rose-600 dark:text-rose-400 leading-tight truncate max-w-full">
                              {dispatch.statusText}
                            </span>
                          ) : dispatch.firstTokenMs != null && dispatch.firstTokenMs > 0 ? (
                            <span className="text-[11px] text-[var(--studio-text-muted)] leading-tight">
                              TTFT {formatDuration(dispatch.firstTokenMs)}
                            </span>
                          ) : null}
                        </div>
                      </div>
                    </div>
                  );
                })}
              </div>
            ) : (
              <div className="py-6 text-center text-xs text-[var(--studio-text-muted)]">
                {s.dispatchTableEmpty || '暂无流转记录 · 在编辑器里发条消息即可在此看到调度过程'}
              </div>
            )}
          </div>
        </div>
      </div>

      {/* 调度详情检视弹窗 */}
      {inspectingLog && (
        <ActivityDetailDialog
          log={inspectingLog}
          payload={inspectingPayload}
          loadingPayload={loadingPayload}
          isPrivacyMode={Boolean(isPrivacy)}
          onClose={handleCloseInspect}
        />
      )}
    </div>
  );
};
