import React, { useCallback, useDeferredValue, useLayoutEffect, useMemo, useRef } from 'react';
import {
  Folder,
  ChevronDown,
  Inbox,
  CheckSquare,
  Filter,
  X,
  FolderInput,
  Trash2,
} from 'lucide-react';
import { CompactSessionCard } from './CompactSessionCard';
import { SessionMasterHeader } from './SessionMasterHeader';
import { StudioCheckbox } from '../../../components/StudioCheckbox';
import { StudioButton } from '../../../components/StudioButton';
import { useTranslation } from '../../../i18n';
import { useSessionListReveal } from '../motion/useSessionListReveal';
import { useEnterOnMount } from '../../../components/motion/useEnterOnMount';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { useInFlightSessionStore } from '../../../stores/useInFlightSessionStore';
import { resolveLiveSessionActionLabel } from '../../../utils/actionLabels.ts';
import { formatBytes } from '../../../utils/format';
import gsap from 'gsap';
import {
  UNCATEGORIZED_WORKSPACE_KEY,
  type SessionFilter,
  type SessionGroup,
  type SessionSourceType,
  type SessionSummary,
  type SessionUiState,
} from '../types';

/** 提取工作区父级目录路径（去除末尾已展示的目录名），避免分组头左右文字重复。 */
function formatGroupParentPath(fullPath: string, label: string): string {
  if (!fullPath || fullPath === UNCATEGORIZED_WORKSPACE_KEY) return '';
  const trimmed = fullPath.replace(/\/+$/, '');
  const idx = trimmed.lastIndexOf('/');
  if (idx <= 0) return '';
  const leaf = trimmed.slice(idx + 1);
  const parent = trimmed.slice(0, idx);
  if (leaf !== label) return trimmed;
  return parent === '/Users' ? '' : parent;
}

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
          className="flex flex-wrap items-center justify-between gap-3 rounded-xl border px-3.5 py-2 bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_36%,var(--md-sys-color-surface))] border-[color-mix(in_srgb,var(--md-sys-color-primary)_30%,transparent)] text-[var(--md-sys-color-on-primary-container)] shadow-2xs"
        >
          {/* 左侧：已选计数与快速筛选徽章 */}
          <div className="flex items-center gap-2.5">
            <CheckSquare size={15} className="text-[var(--md-sys-color-on-primary-container)]" />
            <span className="text-xs font-semibold tabular-nums">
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
                    className="ml-0.5 rounded-full p-0.5 hover:bg-black/10 dark:hover:bg-white/10 cursor-pointer"
                    title={t('sessionsClearFilter' as never) || '清除筛选'}
                  >
                    <X size={10} />
                  </button>
                )}
              </div>
            )}
          </div>

          {/* 右侧：快速筛选入口、全选、批量迁移、批量删除（复用共享 StudioButton，未选中时不显示 (0)） */}
          <div className="flex items-center gap-2">
            <StudioButton
              variant="neutral"
              size="xs"
              icon={<Filter size={12} />}
              onClick={onOpenCleanupRuleDialog}
            >
              {t('sessionsQuickFilter' as never) || '快速筛选'}
            </StudioButton>

            <StudioButton variant="text" size="xs" onClick={onSelectAllVisible}>
              {t('sessionsBatchSelectAll' as never) || '全选当前结果'}
            </StudioButton>

            <StudioButton
              variant="neutral"
              size="xs"
              icon={<FolderInput size={12.5} />}
              disabled={state.selectedSessionIds.size === 0}
              onClick={() => onBatchMove(selectedSessions)}
            >
              {state.selectedSessionIds.size > 0
                ? t('sessionsBatchMoveCount' as never, { count: state.selectedSessionIds.size }) ||
                  `迁移 (${state.selectedSessionIds.size})`
                : t('sessionsBatchMoveShort' as never) || '迁移'}
            </StudioButton>

            <StudioButton
              variant="destructive"
              size="xs"
              icon={<Trash2 size={12.5} />}
              disabled={state.selectedSessionIds.size === 0}
              onClick={() => onBatchDelete(Array.from(state.selectedSessionIds))}
            >
              {state.selectedSessionIds.size > 0
                ? t('sessionsBatchDeleteCount' as never, { count: state.selectedSessionIds.size }) ||
                  `删除 (${state.selectedSessionIds.size})`
                : t('commonDelete' as never) || '删除'}
            </StudioButton>
          </div>
        </div>
      )}

      {/* 2.5 清理规则生效中提示横幅（当未处于多选模式时，支持一键转入批量全选清理） */}
      {!isSelectionMode && isCustomRuleActive && state.filteredSessions.length > 0 && (
        <div
          ref={cleanupBannerRef}
          className="flex items-center justify-between gap-3 rounded-xl border px-3.5 py-2 bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_28%,var(--md-sys-color-surface))] border-[color-mix(in_srgb,var(--md-sys-color-primary)_30%,transparent)] text-[var(--md-sys-color-on-surface)]"
        >
          <div className="flex items-center gap-2">
            <Filter size={14} className="text-[var(--studio-text-accent)]" />
            <span className="text-xs font-medium">
              {t('sessionsCleanupActiveBanner' as never) || '已筛选出符合清理条件的会话'} ({state.filteredSessions.length})
            </span>
          </div>

          <div className="flex items-center gap-2">
            {onResetCleanupRule && (
              <StudioButton variant="text" size="xs" onClick={onResetCleanupRule}>
                {t('sessionsClearFilter' as never) || '清除筛选'}
              </StudioButton>
            )}

            {onApplyCleanupAndSelectAll && (
              <StudioButton
                variant="primary"
                size="xs"
                icon={<CheckSquare size={12.5} />}
                onClick={onApplyCleanupAndSelectAll}
              >
                {t('sessionsCleanupSelectAllPrompt' as never) || '一键全选并批量清理'}
              </StudioButton>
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

        <div className="@container h-full overflow-y-auto pr-1">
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
          /* 目录分组模式：每组为一张统一承载面，组头与组内分割行层次清晰、零套娃边框 */
          <div ref={listRef} className="flex flex-col gap-3 pb-6">
            {deferredGroups.map((group: SessionGroup) => {
              const groupIds = group.items.map((it) => it.id);
              const isGroupAllSelected =
                groupIds.length > 0 && groupIds.every((id) => state.selectedSessionIds.has(id));
              const parentPath = formatGroupParentPath(group.fullPath, group.label);

              return (
                <section
                  key={group.groupKey}
                  className="flex flex-col overflow-hidden rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] bg-[var(--md-sys-color-surface)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container)_52%,var(--md-sys-color-surface))] shadow-2xs"
                >
                  {/* 分组头部 */}
                  <div
                    onClick={() => onToggleGroupExpanded(group.groupKey)}
                    className={`flex cursor-pointer items-center justify-between gap-3 px-4 py-2 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_32%,var(--md-sys-color-surface))] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_52%,var(--md-sys-color-surface))] ${
                      group.isExpanded
                        ? 'border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)]'
                        : ''
                    }`}
                  >
                    <div className="flex min-w-0 items-center gap-2">
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation();
                          onToggleGroupExpanded(group.groupKey);
                        }}
                        aria-label={group.isExpanded ? '折叠分组' : '展开分组'}
                        className="rounded p-0.5 text-[var(--studio-icon-muted)] hover:text-[var(--studio-text-primary)] cursor-pointer"
                      >
                        <ChevronDown
                          size={14}
                          className={`transition-transform duration-150 ${group.isExpanded ? '' : '-rotate-90'}`}
                        />
                      </button>

                      {isSelectionMode && (
                        <div onClick={(e) => e.stopPropagation()} className="flex items-center">
                          <StudioCheckbox
                            checked={isGroupAllSelected}
                            onChange={() => onToggleSelectGroup(group.groupKey)}
                            size={16}
                            aria-label={`Select group ${group.label}`}
                          />
                        </div>
                      )}

                      <Folder size={13.5} className="shrink-0 text-[var(--studio-text-accent)]" />
                      <span className="truncate text-[13px] font-semibold text-[var(--studio-text-primary)]">
                        {group.label}
                      </span>
                      <span className="rounded-full px-1.5 py-[1px] text-[10.5px] font-mono font-semibold tabular-nums bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_85%,transparent)] text-[var(--studio-text-secondary)]">
                        {group.items.length}
                      </span>
                      {group.totalSizeBytes > 0 && (
                        <span className="hidden @[560px]:inline font-mono text-[11px] tabular-nums text-[var(--studio-text-muted)]">
                          · {formatBytes(group.totalSizeBytes)}
                        </span>
                      )}
                    </div>

                    {parentPath && (
                      <span
                        className="min-w-0 max-w-[45%] truncate font-mono text-[11px] text-[var(--studio-text-muted)]"
                        title={group.fullPath}
                      >
                        {parentPath}
                      </span>
                    )}
                  </div>

                  {/* 分组内无嵌套纯分割行列表（相对组头缩进以对齐父子层级） */}
                  {group.isExpanded && (
                    <div className="divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)]">
                      {group.items.map((session) => (
                        <CompactSessionCard
                          key={session.id}
                          session={session}
                          isActive={activeSessionMap.has(session.id)}
                          activeActionLabel={activeSessionMap.get(session.id)}
                          isSelectionMode={isSelectionMode}
                          isSelected={state.selectedSessionIds.has(session.id)}
                          isGeneratingTitle={state.generatingTitleSessionIds?.has(session.id)}
                          isGroupedChild={true}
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
                </section>
              );
            })}
          </div>
        ) : (
          /* 平铺列表模式：统一台账承接面 + 极细行分隔线 */
          <div className="pb-6">
            <div
              ref={listRef}
              className="rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] bg-[var(--md-sys-color-surface)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container)_52%,var(--md-sys-color-surface))] shadow-2xs overflow-hidden divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)]"
            >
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
          </div>
        )}
        </div>
      </div>
    </div>
  );
};

/** 首屏加载骨架：匹配统一台账承接面与右侧三列对齐结构。 */
const SessionListSkeleton: React.FC = () => (
  <div className="pb-6" aria-hidden>
    <div className="rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] bg-[var(--md-sys-color-surface)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container)_52%,var(--md-sys-color-surface))] shadow-2xs overflow-hidden divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)]">
      {Array.from({ length: 7 }).map((_, index) => (
        <div
          key={index}
          className="flex flex-col gap-2 px-4 py-2.5"
          style={{ opacity: 1 - index * 0.1 }}
        >
          <div className="flex items-center justify-between gap-4">
            <div className="studio-skeleton-shimmer h-3.5 w-[38%] rounded-full" />
            <div className="studio-skeleton-shimmer h-3 w-12 rounded-full" />
          </div>
          <div className="flex items-center justify-between gap-4">
            <div className="flex gap-2.5">
              <div className="studio-skeleton-shimmer h-3 w-24 rounded-full" />
              <div className="studio-skeleton-shimmer h-3 w-28 rounded-full" />
              <div className="studio-skeleton-shimmer h-3 w-16 rounded-full" />
            </div>
            <div className="hidden @[720px]:flex items-center gap-4">
              <div className="studio-skeleton-shimmer h-3 w-20 rounded-full" />
              <div className="studio-skeleton-shimmer h-3 w-16 rounded-full" />
              <div className="studio-skeleton-shimmer h-3 w-12 rounded-full" />
            </div>
          </div>
        </div>
      ))}
    </div>
  </div>
);
