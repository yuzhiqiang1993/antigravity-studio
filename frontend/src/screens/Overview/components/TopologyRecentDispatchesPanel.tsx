import React, { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { ChevronDown, GitBranch } from 'lucide-react';
import { webMotion } from '../../../utils/webMotion';
import type { ActivityLog } from '../../../types';
import type { I18nDictionary } from '../../../i18n';
import { StudioSegmented, type StudioSegmentedOption } from '../../../components/ui/StudioSegmented';
import { popElement } from '../../../components/motion/motionPrimitives';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { useSmoothListMotion } from '../../../hooks/useSmoothListMotion';
import type { TickerAttribution } from '../../../domain/topology/tickerAttribution';
import type { AppConfig } from '../../../types';
import type { OfficialCatalogSnapshot } from '../../../types/ipc';
import type { ActivityListDensity, ActivityListMode } from '../../../domain/activity/activityCluster';
import {
  buildStreamRowFromTickerDispatch,
  type ActivityStreamLabels,
} from '../../../components/activity/ActivityStreamRow';
import { ActivityClusterList } from '../../../components/activity/ActivityClusterList';
import { ActivityViewMenuButton } from '../../../components/activity/ActivityViewMenuButton';

export interface TopologyRecentDispatchesPanelProps {
  allDispatches: TickerAttribution[];
  logMap: Map<string, ActivityLog>;
  sessionTitleMap: Map<string, string>;
  sessionWorkspaceMap: Map<string, { name: string; path?: string }>;
  streamLabels: ActivityStreamLabels;
  density: ActivityListDensity;
  onDensityChange: (density: ActivityListDensity) => void;
  listMode: ActivityListMode;
  onListModeChange: (mode: ActivityListMode) => void;
  en: boolean;
  effectivePrivacy: boolean;
  config: AppConfig | null;
  officialCatalog: OfficialCatalogSnapshot | null;
  copiedSessionId: string | null;
  s: I18nDictionary;
  onCopySessionId: (sessionId: string, e: React.MouseEvent) => void;
  onInspectLog: (logId: string) => void;
  onViewAllLogs?: () => void;
  onLayoutMotion?: (durationMs: number) => void;
}

function useDispatchFilter({ allDispatches, en, s }: TopologyRecentDispatchesPanelProps) {
  const [filterMode, setFilterMode] = useState<string>('all');
  const errorBadgeRef = useRef<HTMLSpanElement | null>(null);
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

  const effectiveFilterMode = useMemo(() => {
    if (filterMode === 'all' || filterMode === 'error') return filterMode;
    return strategyFacets.some((facet) => facet.label === filterMode) ? filterMode : 'all';
  }, [filterMode, strategyFacets]);

  const errorCount = useMemo(
    () => allDispatches.filter((d) => d.statusTone === 'error').length,
    [allDispatches],
  );

  const displayDispatches = useMemo(() => {
    let list = allDispatches;
    if (effectiveFilterMode === 'error') {
      list = list.filter((d) => d.statusTone === 'error');
    } else if (effectiveFilterMode !== 'all') {
      list = list.filter(
        (d) => (d.official ? d.strategyLabel : (d.provider || '第三方服务')) === effectiveFilterMode,
      );
    }
    return list.slice(0, 20);
  }, [allDispatches, effectiveFilterMode]);

  const showStrategyFacetsInFilter =
    strategyFacets.length > 1 || (effectiveFilterMode !== 'all' && effectiveFilterMode !== 'error');

  const filterSegmentOptions = useMemo<StudioSegmentedOption<string>[]>(() => {
    const opts: StudioSegmentedOption<string>[] = [
      {
        value: 'all',
        label: s.dispatchTableFilterAll || (en ? 'All' : '全部'),
        count: allDispatches.length,
      },
    ];
    if (showStrategyFacetsInFilter) {
      for (const facet of strategyFacets) {
        opts.push({
          value: facet.label,
          label: facet.label,
          count: facet.count,
        });
      }
    }
    opts.push({
      value: 'error',
      label: s.dispatchTableFilterErrors || (en ? 'Errors' : '异常与限流'),
      count: errorCount,
      disabled: errorCount === 0 && effectiveFilterMode !== 'error',
      title:
        errorCount === 0 && effectiveFilterMode !== 'error'
          ? (s.dispatchTableNoErrors || (en ? 'No errors in recent dispatches' : '近 20 条暂无异常记录'))
          : undefined,
      activeColor: errorCount > 0 ? 'var(--studio-text-error, #7F1D1D)' : undefined,
      badge:
        errorCount > 0 ? (
          <span ref={errorBadgeRef} className="inline-block size-1.5 rounded-full bg-[var(--studio-badge-error-dot)]" />
        ) : undefined,
    });
    return opts;
  }, [allDispatches.length, effectiveFilterMode, en, errorCount, s, showStrategyFacetsInFilter, strategyFacets]);

  return { strategyFacets, effectiveFilterMode, errorCount, displayDispatches, showStrategyFacetsInFilter,
    filterSegmentOptions, errorBadgeRef, setFilterMode };
}

function useTableExpansion(isTableExpanded: boolean, reducedMotion: boolean) {
  const tableContentRef = useRef<HTMLDivElement | null>(null);
  const tableArrowIconRef = useRef<HTMLSpanElement | null>(null);
  const isFirstRender = useRef(true);
  const previousTableExpanded = useRef(isTableExpanded);
  useLayoutEffect(() => {
    const arrow = tableArrowIconRef.current;
    if (!arrow) return;
    if (isFirstRender.current || reducedMotion) {
      webMotion.set(arrow, { rotation: isTableExpanded ? 180 : 0 });
      return;
    }
    const tween = webMotion.to(arrow, {
      rotation: isTableExpanded ? 180 : 0,
      duration: 0.28,
      ease: 'power2.out',
      overwrite: 'auto',
    });
    return () => {
      tween.kill();
    };
  }, [isTableExpanded, reducedMotion]);

  useLayoutEffect(() => {
    const el = tableContentRef.current;
    if (!el) return;

    const changed = previousTableExpanded.current !== isTableExpanded;
    previousTableExpanded.current = isTableExpanded;
    if (isFirstRender.current || reducedMotion || !changed) {
      if (!isTableExpanded) {
        webMotion.set(el, { height: 0, autoAlpha: 0, overflow: 'hidden', display: 'none' });
      } else {
        webMotion.set(el, { height: 'auto', autoAlpha: 1, overflow: 'visible', display: 'block' });
      }
      return;
    }

    if (isTableExpanded) {
      el.style.display = 'block';
      el.style.overflow = 'hidden';
      webMotion.set(el, { height: 'auto', autoAlpha: 0 });
      const targetHeight = el.scrollHeight;
      webMotion.set(el, { height: 0, autoAlpha: 0 });

      webMotion.to(el, {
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

      webMotion.fromTo(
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
        },
      );
    }
    return () => {
      webMotion.killTweensOf(el);
    };
  }, [isTableExpanded, reducedMotion]);

  useEffect(() => {
    isFirstRender.current = false;
  }, []);
  return { tableContentRef, tableArrowIconRef };
}

function useDispatchListMotion({ listMode, density }: TopologyRecentDispatchesPanelProps,
  { displayDispatches, effectiveFilterMode, errorCount, errorBadgeRef }: ReturnType<typeof useDispatchFilter>,
  isTableExpanded: boolean, reducedMotion: boolean) {
  const tableBodyRef = useRef<HTMLDivElement | null>(null);
  const dispatchItemKeys = useMemo(() => displayDispatches.map((d) => d.id), [displayDispatches]);
  useSmoothListMotion({
    containerRef: tableBodyRef,
    itemKeys: dispatchItemKeys,
    viewKey: `${effectiveFilterMode}:${listMode}:${density}`,
    enabled: isTableExpanded,
    reducedMotion,
  });

  const prevErrorCount = useRef(errorCount);
  useEffect(() => {
    const badge = errorBadgeRef.current;
    if (reducedMotion && badge) webMotion.set(badge, { scale: 1 });
    if (!reducedMotion && prevErrorCount.current !== errorCount && errorCount > 0) {
      popElement(badge, 1.25);
    }
    prevErrorCount.current = errorCount;
    return () => {
      if (badge) webMotion.killTweensOf(badge);
    };
  }, [errorCount, reducedMotion]);

  return tableBodyRef;
}

function dispatchHeader({ density, onDensityChange, listMode, onListModeChange, en, s, onViewAllLogs }: TopologyRecentDispatchesPanelProps,
  { effectiveFilterMode, filterSegmentOptions, showStrategyFacetsInFilter, strategyFacets }: ReturnType<typeof useDispatchFilter>,
  isTableExpanded: boolean, tableArrowIconRef: React.RefObject<HTMLSpanElement | null>, handleToggleTable: () => void,
  handleFilterSelect: (mode: string) => void) {
  const tableCollapseButton = (
    <button
      type="button"
      onClick={handleToggleTable}
      aria-expanded={isTableExpanded}
      className="shrink-0 flex size-8 items-center justify-center rounded-xl border border-transparent text-[var(--studio-text-tertiary)] hover:border-[var(--md-sys-color-outline-variant)]/80 hover:bg-[var(--md-sys-color-surface-variant)]/55 hover:text-[var(--studio-text-primary)] cursor-pointer transition-colors active:scale-95"
      title={
        isTableExpanded
          ? (s.dispatchTableCollapse || (en ? 'Collapse dispatch details' : '收起调度记录'))
          : (s.dispatchTableExpand || (en ? 'Expand dispatch details' : '展开调度记录'))
      }
    >
      <span ref={tableArrowIconRef} className="inline-flex items-center justify-center w-3.5 h-3.5">
        <ChevronDown size={14} />
      </span>
    </button>
  );

  return (
    <div
      className={`flex flex-wrap items-center justify-between gap-x-3 gap-y-2 px-4 py-2.5 ${
        isTableExpanded ? 'border-b border-[var(--md-sys-color-outline-variant)]/70' : ''
      } text-xs`}
    >
      <div className="flex flex-wrap items-center gap-2.5 min-w-0">
        <span className="font-bold text-[var(--studio-text-primary)] text-[13px] tracking-tight shrink-0">
          {s.dispatchTableTitle || '最近调度记录'}
        </span>

        <StudioSegmented<string>
          size="sm"
          value={effectiveFilterMode}
          onChange={handleFilterSelect}
          aria-label={s.dispatchTableTitle || '最近调度记录筛选'}
          options={filterSegmentOptions}
        />

        {!showStrategyFacetsInFilter && strategyFacets.length === 1 && (
          <span
            title={
              en
                ? `Current routing strategy: ${strategyFacets[0].label}`
                : `当前调度策略：${strategyFacets[0].label}`
            }
            className="inline-flex items-center gap-1 rounded-md bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_48%,transparent)] px-2 py-0.5 text-[11.5px] font-medium text-[var(--studio-text-tertiary)] select-none"
          >
            <GitBranch size={11} className="shrink-0 opacity-75" />
            <span>{strategyFacets[0].label}</span>
          </span>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-2 shrink-0">
        <ActivityViewMenuButton
          density={density}
          onDensityChange={onDensityChange}
          listMode={listMode}
          onListModeChange={onListModeChange}
          en={en}
          align="right"
          s={s}
        />

        {onViewAllLogs && (
          <>
            <span className="h-4 w-px bg-[var(--md-sys-color-outline-variant)]/65 mx-0.5 shrink-0" />
            <button
              type="button"
              onClick={onViewAllLogs}
              className="flex h-8 items-center gap-1 rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_80%,transparent)] bg-[var(--md-sys-color-surface)] px-2.5 text-xs font-semibold text-[var(--studio-text-accent)] hover:border-[color-mix(in_srgb,var(--md-sys-color-primary)_48%,transparent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_6%,var(--md-sys-color-surface))] transition-colors cursor-pointer active:scale-95"
            >
              <span>{s.dispatchTableOpenAll || '查看更多日志 ↗'}</span>
            </button>
          </>
        )}
        {tableCollapseButton}
      </div>
    </div>
  );
}

export const TopologyRecentDispatchesPanel: React.FC<TopologyRecentDispatchesPanelProps> = (props) => {
  const { logMap, sessionTitleMap, sessionWorkspaceMap, streamLabels, density, listMode, en, effectivePrivacy,
    config, officialCatalog, copiedSessionId, s, onCopySessionId, onInspectLog, onLayoutMotion } = props;
  const reducedMotion = useReducedMotion();
  const [isTableExpanded, setIsTableExpanded] = useState(true);
  const filter = useDispatchFilter(props);
  const { displayDispatches, setFilterMode } = filter;
  const { tableContentRef, tableArrowIconRef } = useTableExpansion(isTableExpanded, reducedMotion);
  const tableBodyRef = useDispatchListMotion(props, filter, isTableExpanded, reducedMotion);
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

  return (
    <div
      data-dispatch-table="true"
      className="border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_70%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface)_96%,transparent)] select-text"
    >
      <div className="w-full">
        {dispatchHeader(props, filter, isTableExpanded, tableArrowIconRef, handleToggleTable, handleFilterSelect)}

        <div ref={tableContentRef} className="@container">
          {displayDispatches.length > 0 ? (
            <div ref={tableBodyRef} className={listMode === 'timeline' ? 'p-0' : 'px-4 py-2.5'}>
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
                    ariaLabel: hasLogDetail
                      ? (s.dispatchTableClickDetailHint || '点击查看本次调度完整决策与报文')
                      : undefined,
                    onClick: () => hasLogDetail && onInspectLog(dispatch.id),
                  };
                })}
                en={en}
                mode={listMode}
                density={density}
                embedded
                copiedSessionId={copiedSessionId}
                labels={streamLabels}
                onCopySessionId={onCopySessionId}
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
  );
};
