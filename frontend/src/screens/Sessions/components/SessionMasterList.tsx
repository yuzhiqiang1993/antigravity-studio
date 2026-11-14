import React, { useCallback, useDeferredValue, useLayoutEffect, useMemo, useRef } from 'react';
import {
  Folder,
  ChevronDown,
  ChevronRight,
  Inbox,
  CheckSquare,
  Filter,
  X,
  FolderInput,
  Trash2,
} from 'lucide-react';
import { CompactSessionCard } from './CompactSessionCard';
import { SessionMasterHeader } from './SessionMasterHeader';
import { useTranslation } from '../../../i18n';
import { useSessionListReveal } from '../motion/useSessionListReveal';
import { useEnterOnMount } from '../../../components/motion/useEnterOnMount';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { useInFlightSessionStore } from '../../../stores/useInFlightSessionStore';
import { resolveLiveSessionActionLabel } from '../../../utils/actionLabels.ts';
import gsap from 'gsap';
import type {
  SessionFilter,
  SessionGroup,
  SessionSourceType,
  SessionSummary,
  SessionUiState,
} from '../types';

interface SessionMasterListProps {
  state: SessionUiState;
  sourceDetectionIncomplete: boolean;
  sessionsError: string | null;
  countBadge: string;
  workspaceSessionCounts?: Record<string, number>;
  isRefreshing: boolean;
  onFilterChange: (filter: SessionFilter) => void;
  onSourceTabChange: (source: SessionSourceType | null) => void;
  onRefresh: () => void;
  onAutoRefreshIntervalChange?: (seconds: number) => void;
  onToggleBatchMode: () => void;
  onToggleAllGroups: () => void;
  onToggleGroupExpanded: (groupKey: string) => void;
  onToggleSelectGroup: (groupKey: string) => void;
  onToggleSelectSession: (id: string) => void;
  onSelectAllVisible: () => void;
  onClearSelection: () => void;
  onRename: (session: SessionSummary) => void;
  onMove: (session: SessionSummary) => void;
  onBatchMove: (sessions: SessionSummary[]) => void;
  onReveal: (session: SessionSummary) => void;
  onDelete: (session: SessionSummary) => void;
  onBatchDelete: (sessionIds: string[]) => void;
  onTogglePin?: (sessionId: string) => void;
  onOpenCleanupRuleDialog: () => void;
  onResetCleanupRule?: () => void;
  onApplyCleanupAndSelectAll?: () => void;
}

/**
 * 会话管理主列表容器组件（1:1 对齐 CMP SessionMasterList.kt）。
 * - 顶栏一体化控制台；
 * - 批量多选浮动操作栏；
 * - 清理规则横幅；
 * - 目录分组 vs 平铺列表两种模式渲染。
 */
export const SessionMasterList: React.FC<SessionMasterListProps> = ({
  state,
  sourceDetectionIncomplete,
  sessionsError,
  workspaceSessionCounts = {},
  isRefreshing,
  onFilterChange,
  onSourceTabChange,
  onRefresh,
  onAutoRefreshIntervalChange,
  onToggleBatchMode,
  onToggleAllGroups,
  onToggleGroupExpanded,
  onToggleSelectGroup,
  onToggleSelectSession,
  onSelectAllVisible,
  onRename,
  onMove,
  onBatchMove,
  onReveal,
  onDelete,
  onBatchDelete,
  onTogglePin,
  onOpenCleanupRuleDialog,
  onResetCleanupRule,
  onApplyCleanupAndSelectAll,
}) => {
  const { t, language } = useTranslation();
  const reducedMotion = useReducedMotion();
  const activeSessions = useInFlightSessionStore((st) => st.activeSessions);

  const activeSessionMap = useMemo(() => {
    const map = new Map<string, string>();
    const en = language === 'en-US';
    for (const s of activeSessions) {
      const raw: any = s;
      if (raw.is_retiring || raw.phase === 'completed') continue;
      const rawSid = String(raw.session_id || raw.id || '').trim();
      const sid = rawSid.includes('::') ? rawSid.split('::')[0].trim() : rawSid;
      if (!sid) continue;
      const label = resolveLiveSessionActionLabel(
        {
          phase: raw.flow_phase || raw.phase,
          actionKind: raw.action_kind || raw.actionKind,
          toolCallName: raw.tool_call_name || raw.toolCallName,
          actionLabel: raw.action_label || raw.actionLabel,
        },
        en,
      );
      map.set(sid, label);
    }
    return map;
  }, [activeSessions, language]);

  const isSelectionMode = state.isSelectionMode;
  const isCustomRuleActive = state.currentFilter.cleanupRule.isCustomActive;

  // 列表入场编排：只在观察视角变化时重放（分面 / 排序 / 工程 / 平铺与分组）
  const listRef = useRef<HTMLDivElement | null>(null);
  const listMotionSignature = [
    state.currentFilter.groupByPath ? 'grouped' : 'flat',
    state.activeSourceTab ?? 'ALL',
    state.currentFilter.sortOrder,
    state.currentFilter.selectedWorkspace ?? '',
  ].join('|');
  useSessionListReveal(listRef, listMotionSignature);

  // 列表数据走低优先级渲染：切换平铺/分组、展开分组这类重排不会挡在点击反馈之前，
  // 按钮和胶囊先落地，卡片列表随后用一帧补上。
  const deferredSessions = useDeferredValue(state.filteredSessions);
  const deferredGroups = useDeferredValue(state.groups);

  // 批量栏与清理横幅的入场
  const batchBarRef = useRef<HTMLDivElement | null>(null);
  const cleanupBannerRef = useRef<HTMLDivElement | null>(null);
  useEnterOnMount(batchBarRef, { y: -10 });
  useEnterOnMount(cleanupBannerRef, { y: -8 });

  // 空态的轻微悬浮，让占位画面不显得“死”
  const emptyIconRef = useRef<SVGSVGElement | null>(null);
  useLayoutEffect(() => {
    const icon = emptyIconRef.current;
    if (!icon || reducedMotion) return;
    const tween = gsap.to(icon, {
      y: -6,
      duration: 2.6,
      ease: 'sine.inOut',
      repeat: -1,
      yoyo: true,
    });
    return () => {
      tween.kill();
      gsap.set(icon, { clearProps: 'transform' });
    };
  }, [state.filteredSessions.length, reducedMotion]);

  const selectedSessions = useMemo(
    () => state.sessions.filter((s) => state.selectedSessionIds.has(s.id)),
    [state.sessions, state.selectedSessionIds]
  );

  // 列表内只保留一份回调，避免给每张卡片现造闭包（否则 memo 永远失效）
  const handleToggleSelect = useCallback(
    (session: SessionSummary) => onToggleSelectSession(session.id),
    [onToggleSelectSession]
  );
  const handleRename = useCallback((session: SessionSummary) => onRename(session), [onRename]);
  const handleMove = useCallback((session: SessionSummary) => onMove(session), [onMove]);
  const handleReveal = useCallback((session: SessionSummary) => onReveal(session), [onReveal]);
  const handleDelete = useCallback((session: SessionSummary) => onDelete(session), [onDelete]);
  const handleTogglePin = useMemo(
    () => (onTogglePin ? (session: SessionSummary) => onTogglePin(session.id) : undefined),
    [onTogglePin]
  );

  return (
    <div className="flex h-full flex-col gap-3 overflow-hidden select-none">
      {/* 1. 顶栏控制台（磨砂玻璃卡片） */}
      <SessionMasterHeader
        state={state}
        sourceDetectionIncomplete={sourceDetectionIncomplete}
        workspaceSessionCounts={workspaceSessionCounts}
        onFilterChange={onFilterChange}
        onSourceTabChange={onSourceTabChange}
        onRefresh={onRefresh}
        onAutoRefreshIntervalChange={onAutoRefreshIntervalChange}
        onToggleBatchMode={onToggleBatchMode}
        onToggleAllGroups={onToggleAllGroups}
        onOpenCleanupRuleDialog={onOpenCleanupRuleDialog}
        isRefreshing={isRefreshing}
      />

      {sessionsError && state.sessions.length > 0 && (
        <div role="alert" className="rounded-xl border border-[var(--md-sys-color-error)] bg-[var(--md-sys-color-error-container)] px-4 py-2 text-xs text-[var(--md-sys-color-on-error-container)]">
          {t('sessionsLoadFailedStaleNotice' as never)}
        </div>
      )}

      {/* 2. 批量多选浮动操作栏（仅在批量模式下平滑展开） */}
      {isSelectionMode && (
        <div
          ref={batchBarRef}
          className="flex flex-wrap items-center justify-between gap-3 rounded-xl border px-4 py-2.5 bg-[var(--md-sys-color-primary-container,#E0F2FE)]/60 border-[var(--md-sys-color-primary,#0284C7)]/40 text-[var(--md-sys-color-on-primary-container,#0369A1)] shadow-xs"
        >
          {/* 左侧：已选计数与快速筛选徽章 */}
          <div className="flex items-center gap-2.5">
            <CheckSquare size={16} className="text-[var(--md-sys-color-on-primary-container)]" />
            <span className="text-xs font-bold">
              {t('sessionsBatchSelectedCount' as never, { count: state.selectedSessionIds.size }) ||
                `已选择 ${state.selectedSessionIds.size} 项`}
            </span>

            {/* 快速筛选生效微胶囊 */}
            {isCustomRuleActive && (
              <div className="flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] font-semibold studio-badge-active">
                <Filter size={11} />
                <span>{t('sessionsQuickFilterActiveBadge' as never) || '已启用快速筛选'}</span>
                {onResetCleanupRule && (
                  <button
                    type="button"
                    onClick={onResetCleanupRule}
                    className="ml-0.5 rounded-full p-0.5 hover:bg-black/10 dark:hover:bg-white/10"
                    title={t('sessionsClearFilter' as never) || '清除筛选'}
                  >
                    <X size={10} />
                  </button>
                )}
              </div>
            )}
          </div>

          {/* 右侧：快速筛选入口、全选、批量迁移、批量删除 */}
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onOpenCleanupRuleDialog}
              className="flex h-7 items-center gap-1 rounded-full border px-2.5 text-xs font-medium transition-colors bg-[var(--md-sys-color-surface,#FFFFFF)] border-[var(--md-sys-color-primary,#0284C7)]/40 text-[var(--studio-text-accent)] hover:bg-black/5 dark:hover:bg-white/5"
            >
              <Filter size={12} />
              <span>{t('sessionsQuickFilter' as never) || '快速筛选'}</span>
            </button>

            <button
              type="button"
              onClick={onSelectAllVisible}
              className="flex h-7 items-center rounded-lg px-2 text-xs font-semibold text-[var(--md-sys-color-on-primary-container)] hover:underline"
            >
              {t('sessionsBatchSelectAll' as never) || '全选当前结果'}
            </button>

            <button
              type="button"
              disabled={state.selectedSessionIds.size === 0}
              onClick={() => onBatchMove(selectedSessions)}
              className="flex h-7 items-center gap-1.5 rounded-lg border px-3 text-xs font-medium transition-colors disabled:opacity-40 border-[var(--md-sys-color-primary,#0284C7)] bg-[var(--md-sys-color-surface,#FFFFFF)] text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_10%,transparent)]"
            >
              <FolderInput size={13} />
              <span>
                {t('sessionsBatchMoveCount' as never, { count: state.selectedSessionIds.size }) ||
                  `迁移 (${state.selectedSessionIds.size})`}
              </span>
            </button>

            <button
              type="button"
              disabled={state.selectedSessionIds.size === 0}
              onClick={() => onBatchDelete(Array.from(state.selectedSessionIds))}
              className="flex h-7 items-center gap-1.5 rounded-lg px-3 text-xs font-semibold text-[var(--studio-status-on-destructive,#FFFFFF)] transition-opacity disabled:opacity-40 bg-[var(--studio-status-destructive,#B91C1C)] hover:opacity-90"
            >
              <Trash2 size={13} />
              <span>
                {t('sessionsBatchDeleteCount' as never, { count: state.selectedSessionIds.size }) ||
                  `删除 (${state.selectedSessionIds.size})`}
              </span>
            </button>
          </div>
        </div>
      )}

      {/* 2.5 清理规则生效中提示横幅（当未处于多选模式时，支持一键转入批量全选清理） */}
      {!isSelectionMode && isCustomRuleActive && state.filteredSessions.length > 0 && (
        <div
          ref={cleanupBannerRef}
          className="flex items-center justify-between gap-3 rounded-xl border px-4 py-2 bg-[var(--md-sys-color-primary-container,#E0F2FE)]/35 border-[var(--md-sys-color-primary,#0284C7)]/30 text-[var(--md-sys-color-on-surface,#0F172A)]"
        >
          <div className="flex items-center gap-2">
            <Filter size={15} className="text-[var(--md-sys-color-primary,#0284C7)]" />
            <span className="text-xs font-medium">
              {t('sessionsCleanupActiveBanner' as never) || '已筛选出符合清理条件的会话'} ({state.filteredSessions.length})
            </span>
          </div>

          <div className="flex items-center gap-2">
            {onResetCleanupRule && (
              <button
                type="button"
                onClick={onResetCleanupRule}
                className="text-xs text-[var(--studio-text-secondary,#475569)] hover:underline"
              >
                {t('sessionsClearFilter' as never) || '清除筛选'}
              </button>
            )}

            {onApplyCleanupAndSelectAll && (
              <button
                type="button"
                onClick={onApplyCleanupAndSelectAll}
                className="flex items-center gap-1 rounded-lg px-3 py-1 text-xs font-semibold bg-[var(--md-sys-color-primary,#0284C7)] text-white hover:opacity-90"
              >
                <CheckSquare size={13} />
                <span>{t('sessionsCleanupSelectAllPrompt' as never) || '一键全选并批量清理'}</span>
              </button>
            )}
          </div>
        </div>
      )}

      {/* 3. 会话列表主体 */}
      <div className="relative flex-1 overflow-hidden">
        {/* 有数据时的刷新指示：细进度条，不挤占布局 */}
        {isRefreshing && state.sessions.length > 0 && (
          <div className="pointer-events-none absolute inset-x-0 top-0 z-10 h-[2px] overflow-hidden">
            <div className="studio-progress-indeterminate h-full w-1/3 rounded-full bg-[var(--md-sys-color-primary,#0284C7)]" />
          </div>
        )}

        <div className="h-full overflow-y-auto pr-1">
        {deferredSessions.length === 0 && isRefreshing && state.sessions.length === 0 ? (
          <SessionListSkeleton />
        ) : deferredSessions.length === 0 ? (
          <div className="flex h-64 flex-col items-center justify-center gap-2.5 text-center text-[var(--studio-text-muted,#64748B)]">
            <Inbox ref={emptyIconRef} size={42} strokeWidth={1.5} className="opacity-60" />
            <div className="text-sm font-semibold text-[var(--studio-text-primary,#0F172A)]">
              {sessionsError && state.sessions.length === 0
                ? t('sessionsLoadFailed' as never)
                : sourceDetectionIncomplete && state.sessions.length === 0
                ? t('sessionsSourceIncompleteEmpty' as never)
                : state.currentFilter.query || state.activeSourceTab || state.currentFilter.selectedWorkspace
                ? t('sessionsNoMatchingSessions' as never) || '未找到匹配的会话记录'
                : t('sessionsNoSessions' as never) || '暂无会话历史'}
            </div>
            <p className="max-w-md text-xs text-[var(--studio-text-muted,#4B5B70)]">
              {sessionsError && state.sessions.length === 0
                ? sessionsError
                : sourceDetectionIncomplete && state.sessions.length === 0
                ? t('sessionsSourceIncompleteNotice' as never)
                : t('sessionsSearchNoResultsDesc' as never) || '请尝试更换关键词，或重置筛选条件重新检索'}
            </p>
          </div>
        ) : state.currentFilter.groupByPath ? (
          /* 目录分组模式 */
          <div ref={listRef} className="flex flex-col gap-3 pb-6">
            {deferredGroups.map((group: SessionGroup) => {
              const groupIds = group.items.map((it) => it.id);
              const isGroupAllSelected =
                groupIds.length > 0 && groupIds.every((id) => state.selectedSessionIds.has(id));

              return (
                <div
                  key={group.groupKey}
                  className="flex flex-col overflow-hidden rounded-2xl border border-[var(--md-sys-color-outline-variant,#CBD5E1)]/60 bg-[var(--md-sys-color-surface-container-low,#F8FAFC)] dark:bg-[var(--md-sys-color-surface-container-low,#0F172A)]"
                >
                  {/* 分组头部 */}
                  <div
                    onClick={() => onToggleGroupExpanded(group.groupKey)}
                    className="flex cursor-pointer items-center justify-between px-4 py-2.5 transition-colors hover:bg-black/5 dark:hover:bg-white/5"
                  >
                    <div className="flex min-w-0 items-center gap-2">
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation();
                          onToggleGroupExpanded(group.groupKey);
                        }}
                        className="rounded p-0.5 text-[var(--studio-text-muted,#64748B)] hover:text-[var(--md-sys-color-on-surface,#0F172A)]"
                      >
                        {group.isExpanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                      </button>

                      {isSelectionMode && (
                        <input
                          type="checkbox"
                          checked={isGroupAllSelected}
                          onChange={(e) => {
                            e.stopPropagation();
                            onToggleSelectGroup(group.groupKey);
                          }}
                          className="h-3.5 w-3.5 accent-[var(--md-sys-color-primary,#0284C7)]"
                          aria-label={`Select group ${group.label}`}
                        />
                      )}

                      <Folder size={14} className="shrink-0 text-[var(--md-sys-color-primary,#0284C7)]" />
                      <span className="truncate text-xs font-semibold text-[var(--md-sys-color-on-surface,#0F172A)]">
                        {group.label}
                      </span>
                      <span className="rounded-full px-2 py-0.5 text-[10px] font-semibold tabular-nums bg-[var(--md-sys-color-surface-container-highest,#E2E8F0)] text-[var(--studio-text-secondary,#475569)]">
                        {group.items.length}
                      </span>
                    </div>

                    <span className="truncate text-[10px] font-mono text-[var(--studio-text-muted,#64748B)]">
                      {group.fullPath}
                    </span>
                  </div>

                  {/* 分组内会话卡片 */}
                  {group.isExpanded && (
                    <div className="flex flex-col gap-2 p-3 pt-0">
                      {group.items.map((session) => (
                        <CompactSessionCard
                          key={session.id}
                          session={session}
                          isActive={activeSessionMap.has(session.id)}
                          activeActionLabel={activeSessionMap.get(session.id)}
                          isSelectionMode={isSelectionMode}
                          isSelected={state.selectedSessionIds.has(session.id)}
                          isGeneratingTitle={state.generatingTitleSessionIds?.has(session.id)}
                          showWorkspaceBadge={false}
                          onToggleSelect={handleToggleSelect}
                          onRename={handleRename}
                          onMove={handleMove}
                          onReveal={handleReveal}
                          onDelete={handleDelete}
                          onTogglePin={handleTogglePin}
                        />
                      ))}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        ) : (
          /* 平铺卡片列表模式 */
          <div ref={listRef} className="flex flex-col gap-2.5 pb-6">
            {deferredSessions.map((session) => (
              <CompactSessionCard
                key={session.id}
                session={session}
                isActive={activeSessionMap.has(session.id)}
                activeActionLabel={activeSessionMap.get(session.id)}
                isSelectionMode={isSelectionMode}
                isSelected={state.selectedSessionIds.has(session.id)}
                isGeneratingTitle={state.generatingTitleSessionIds?.has(session.id)}
                showWorkspaceBadge={true}
                onToggleSelect={handleToggleSelect}
                onRename={handleRename}
                onMove={handleMove}
                onReveal={handleReveal}
                onDelete={handleDelete}
                onTogglePin={handleTogglePin}
              />
            ))}
          </div>
        )}
        </div>
      </div>
    </div>
  );
};

/** 首屏加载骨架：复用全局 studio-skeleton-shimmer 扫光。 */
const SessionListSkeleton: React.FC = () => (
  <div className="flex flex-col gap-2.5 pb-6" aria-hidden>
    {Array.from({ length: 6 }).map((_, index) => (
      <div
        key={index}
        className="flex items-center gap-3.5 rounded-xl border px-4 py-3 border-[var(--md-sys-color-outline-variant,#CBD5E1)]/60 bg-[var(--md-sys-color-surface-container,#FFFFFF)]"
        style={{ opacity: 1 - index * 0.12 }}
      >
        <div className="flex min-w-0 flex-1 flex-col gap-2.5">
          <div className="studio-skeleton-shimmer h-3.5 w-[42%] rounded-full" />
          <div className="flex gap-2">
            <div className="studio-skeleton-shimmer h-3 w-24 rounded-full" />
            <div className="studio-skeleton-shimmer h-3 w-20 rounded-full" />
            <div className="studio-skeleton-shimmer h-3 w-28 rounded-full" />
          </div>
        </div>
        <div className="studio-skeleton-shimmer h-3 w-16 rounded-full" />
      </div>
    ))}
  </div>
);
