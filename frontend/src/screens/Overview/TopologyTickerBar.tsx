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
import { useSessionStore } from '../../stores/useSessionStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { displayActivityEmail, maskActivityTextEmails } from '../Activity/displayPrivacy';
import { ContextUsageIndicator } from '../../components/ContextUsageIndicator';
import { resolveModelContextProfile } from '../../utils/modelContextWindow';
import { copyTextToClipboard } from '../../utils/clipboard';
import { formatSessionCopyText } from '../../utils/sessionCopy';
import { workspaceFileName } from '../Sessions/filterAndSorter';
import { notify } from '../../stores/useNotificationStore';
import {
  buildStreamRowFromTickerDispatch,
  type ActivityStreamLabels,
} from '../Activity/ActivityStreamRow';
import { ActivityClusterList } from '../Activity/ActivityClusterList';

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
  const storeSessions = useSessionStore((state) => state.sessions);
  const isGlobalPrivacy = usePrivacyStore((state) => state.isPrivacyMode);
  const effectivePrivacy = Boolean(isPrivacy ?? isGlobalPrivacy);
  const [isHovered, setIsHovered] = useState(false);
  const [isTableExpanded, setIsTableExpanded] = useState(true);
  const [filterMode, setFilterMode] = useState<string>('all');
  const [listMode, setListMode] = useState<'cluster' | 'timeline'>('cluster');
  const [inspectingLog, setInspectingLog] = useState<ActivityLog | null>(null);
  const [inspectingPayload, setInspectingPayload] = useState<ActivityPayload | null>(null);
  const [loadingPayload, setLoadingPayload] = useState(false);
  const [copiedSessionId, setCopiedSessionId] = useState<string | null>(null);
  const copiedSessionTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (copiedSessionTimerRef.current !== null) {
        clearTimeout(copiedSessionTimerRef.current);
        copiedSessionTimerRef.current = null;
      }
    };
  }, []);

  const streamLabels = useMemo<ActivityStreamLabels>(() => ({
    pending: en ? 'Pending' : '进行中',
    thirdPartyService: s.topologyTickerThirdPartyService,
    subagent: s.dispatchTableSubagentBadge,
    subagentTitle: en ? 'Subagent session' : '子代理会话',
  }), [en, s]);

  useEffect(() => {
    if (useSessionStore.getState().sessions.length === 0) {
      void useSessionStore.getState().fetchSessions();
    }
  }, []);

  const handleCopySessionId = useCallback((sessionId: string, e: React.MouseEvent) => {
    e.stopPropagation();
    const copyText = formatSessionCopyText(sessionId);
    void copyTextToClipboard(copyText).then((ok) => {
      if (!ok) return;
      setCopiedSessionId(sessionId);
      notify.success(en ? 'Copied session ID & path' : '已复制会话 ID 与路径');
      if (copiedSessionTimerRef.current !== null) {
        clearTimeout(copiedSessionTimerRef.current);
      }
      copiedSessionTimerRef.current = setTimeout(() => {
        copiedSessionTimerRef.current = null;
        setCopiedSessionId((cur) => (cur === sessionId ? null : cur));
      }, 1500);
    }).catch(() => notify.error(en ? 'Copy failed' : '复制失败'));
  }, [en]);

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

  const sessionTitleMap = useMemo(() => {
    const map = new Map<string, string>();
    for (const sess of storeSessions) {
      if (sess.id && sess.title?.trim()) map.set(sess.id, sess.title.trim());
    }
    for (const log of recentLogs) {
      const sid = log.session_id?.trim();
      const title = log.session_title?.trim();
      if (sid && title) map.set(sid, title);
    }
    for (const sess of activeSessions) {
      const sid = sess.sessionId?.trim();
      const title = sess.sessionTitle?.trim();
      if (sid && title && !map.has(sid)) map.set(sid, title);
    }
    return map;
  }, [storeSessions, recentLogs, activeSessions]);

  const sessionWorkspaceMap = useMemo(() => {
    const map = new Map<string, { name: string; path?: string }>();
    for (const sess of storeSessions) {
      if (sess.id) {
        const name = sess.workspace_name || workspaceFileName(sess.workspace_path) || '';
        if (name) map.set(sess.id, { name, path: sess.workspace_path });
      }
    }
    return map;
  }, [storeSessions]);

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

  const allDispatches = useMemo(() => {
    const filtered = [...candidates].reverse().filter((d) => {
      if (logMap.get(d.id)?.compression_state === 'agent_monitoring') return false;
      if (d.actionKind === 'agent_monitoring' || d.actionKind === 'agent_review') return false;
      return true;
    });
    return filtered.slice(0, 20);
  }, [candidates, logMap]);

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
    ? 'studio-badge-active'
    : currentItem?.statusTone === 'success'
      ? 'studio-badge-success'
      : currentItem?.statusTone === 'error'
        ? 'studio-badge-error'
        : 'studio-badge-neutral';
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
      className="shrink-0 rounded p-1 text-[var(--studio-text-tertiary)] hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)] cursor-pointer transition-colors active:scale-95"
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
      className="shrink-0 rounded p-1 text-[var(--studio-text-tertiary)] hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)] cursor-pointer transition-colors active:scale-95"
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
                  <GitBranch size={14} className="shrink-0 text-[var(--studio-text-accent)]" />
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
                    <GitBranch size={14} className="shrink-0 text-[var(--studio-text-accent)]" />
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
                      <span className={`h-1.5 w-1.5 rounded-full bg-current ${currentItem.isPending ? 'studio-dot-gentle' : ''}`} />{currentItem.statusText}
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
                        currentItem.reason && maskActivityTextEmails(currentItem.reason, effectivePrivacy),
                        currentItem.hostAccount && `${en ? 'Host account' : '宿主账号'}: ${displayActivityEmail(currentItem.hostAccount, effectivePrivacy, '')}`,
                        currentItem.reasonDetail && maskActivityTextEmails(currentItem.reasonDetail, effectivePrivacy),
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
                            : 'studio-badge-active'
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
                      <span className="font-bold text-[var(--studio-text-info)]">{Math.round(currentItem.tokensPerSecond)} tok/s</span>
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
                        <span className="font-bold text-indigo-800 dark:text-indigo-300">Ctx {formatTokens(currentItem.contextTokens)}</span>
                      </ContextUsageIndicator>
                    )}
                    {currentItem.inputTokens != null && currentItem.inputTokens > 0 && (
                      <span className="font-bold text-[var(--studio-text-secondary)]">{en ? 'In' : '输入'} {formatTokens(currentItem.inputTokens)}</span>
                    )}
                    {currentItem.outputTokens != null && currentItem.outputTokens > 0 && (
                      <span className="font-bold text-purple-800 dark:text-purple-300">{en ? 'Out' : '输出'} {formatTokens(currentItem.outputTokens)}</span>
                    )}
                    {currentItem.cacheHitPercent != null && (
                      <span className="font-bold text-[var(--studio-text-success)]">{en ? 'Cache' : '缓存'} {Number(currentItem.cacheHitPercent.toFixed(1))}%</span>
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
                            ? 'bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)]'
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
                      ? 'studio-badge-error shadow-2xs font-bold border'
                      : 'text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] font-semibold'
                  }`}
                >
                  <span>{s.dispatchTableFilterErrors || '异常与限流'}</span>
                  {errorCount > 0 && (
                    <span
                      ref={errorBadgeRef}
                      className="inline-block px-1.5 py-0.5 text-[10.5px] rounded-full studio-badge-error border font-bold font-mono leading-none"
                    >
                      {errorCount}
                    </span>
                  )}
                </button>
              </div>
            </div>

            <div className="flex items-center gap-2">
              <div className="inline-flex items-center p-0.5 rounded-lg bg-[var(--md-sys-color-surface-variant)]/60 border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] text-[11px]">
                <button
                  type="button"
                  onClick={() => setListMode('cluster')}
                  className={`px-2 py-0.5 rounded-md font-semibold transition-colors cursor-pointer ${
                    listMode === 'cluster'
                      ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-accent)] shadow-2xs'
                      : 'text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)]'
                  }`}
                >
                  {en ? 'Sessions' : '按会话'}
                </button>
                <button
                  type="button"
                  onClick={() => setListMode('timeline')}
                  className={`px-2 py-0.5 rounded-md font-semibold transition-colors cursor-pointer ${
                    listMode === 'timeline'
                      ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-accent)] shadow-2xs'
                      : 'text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)]'
                  }`}
                >
                  {en ? 'Timeline' : '时间流水'}
                </button>
              </div>
              {onViewAllLogs && (
                <button
                  type="button"
                  onClick={onViewAllLogs}
                  className="text-xs font-semibold text-[var(--studio-text-accent)] hover:underline cursor-pointer flex items-center gap-1 active:scale-95 transition-transform"
                >
                  <span>{s.dispatchTableOpenAll || '查看更多日志 ↗'}</span>
                </button>
              )}
              {tableCollapseButton}
            </div>
          </div>

          {/* 表格内容区域（采用会话聚落时间流呈现，连续同会话合并主头部并沿时间脊柱展开） */}
          <div ref={tableContentRef} className="@container">
            {displayDispatches.length > 0 ? (
              <div ref={tableBodyRef} className="p-2.5 sm:p-3">
                <ActivityClusterList
                  entries={displayDispatches.map((dispatch) => {
                    const hasLogDetail = logMap.has(dispatch.id);
                    const rawLog = logMap.get(dispatch.id);
                    return {
                      key: dispatch.id,
                      item: buildStreamRowFromTickerDispatch({
                        dispatch,
                        rawLog,
                        en,
                        isPrivacyMode: effectivePrivacy,
                        modelConfig: config,
                        officialCatalog,
                        sessionTitleMap,
                        sessionWorkspaceMap,
                        labels: streamLabels,
                      }),
                      clickable: hasLogDetail,
                      ariaLabel: hasLogDetail ? (s.dispatchTableClickDetailHint || '点击查看本次调度完整决策与报文') : undefined,
                      onClick: () => hasLogDetail && handleInspectLog(dispatch.id),
                    };
                  })}
                  en={en}
                  mode={listMode}
                  copiedSessionId={copiedSessionId}
                  labels={streamLabels}
                  onCopySessionId={handleCopySessionId}
                />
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
          isPrivacyMode={effectivePrivacy}
          onClose={handleCloseInspect}
        />
      )}
    </div>
  );
};
