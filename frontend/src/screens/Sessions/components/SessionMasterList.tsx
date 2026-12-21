import React, { useCallback, useDeferredValue, useLayoutEffect, useMemo, useRef } from 'react';
import { CompactSessionCard, createSessionRowObserver } from './CompactSessionCard';
import { SessionMasterHeader } from './SessionMasterHeader';
import { useTranslation, type TranslationContext } from '../../../i18n';
import { useSessionListReveal } from '../motion/useSessionListReveal';
import { useEnterOnMount } from '../../../components/motion/useEnterOnMount';
import { useModelContextSources } from '../../../hooks/useModelContextSources';
import { resolveModelContextProfile, type ModelContextProfile } from '../../../domain/model/contextWindow';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { webMotion } from '../../../utils/webMotion';
import {
  type SessionFilter,
  type SessionGroup,
  type SessionSourceType,
  type SessionSummary,
  type SessionUiState,
} from '../../../domain/session/types';
import { SessionListResults } from './SessionListResults';
import {
  SessionBatchBar,
  SessionCleanupBanner,
  SessionDeleteProgressBanner,
} from './SessionBatchControls';
import { useSessionStore } from '../../../stores/useSessionStore';

const EMPTY_DELETING_IDS: ReadonlySet<string> = new Set();

interface SessionMasterListProps {
  state: SessionUiState;
  sourceDetectionIncomplete: boolean;
  sessionsError: string | null;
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
  onHandoff?: (session: SessionSummary) => void;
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
 * 会话管理主列表容器组件。
 * - 顶栏一体化控制台；
 * - 批量多选浮动操作栏；
 * - 清理规则横幅；
 * - 目录分组 vs 平铺列表两种模式渲染。
 */
export const SessionMasterList: React.FC<SessionMasterListProps> = (props) => {
  const { state, sessionsError, sourceDetectionIncomplete } = props;
  const translation = useTranslation();
  const { batchBarRef, cleanupBannerRef, emptyIconRef, listRef, reducedMotion } = useSessionListMotion(state);
  const isDeleting = useSessionStore((s) => Boolean(s.deleteTask?.active));
  const deletingIds = useSessionStore((s) => s.deleteTask?.targetIds ?? EMPTY_DELETING_IDS);

  const isSelectionMode = state.isSelectionMode;
  const isCustomRuleActive = state.currentFilter.cleanupRule.isCustomActive;

  // 列表数据走低优先级渲染：切换平铺/分组、展开分组这类重排不会挡在点击反馈之前，
  // 按钮和胶囊先落地，卡片列表随后用一帧补上。
  const deferredSessions = useDeferredValue(state.filteredSessions);
  const deferredGroups = useDeferredValue(state.groups);
  const profiles = useSessionContextProfiles(
    deferredSessions,
    state.currentFilter.groupByPath ? deferredGroups : null
  );
  const renderSession = useSessionRowRenderer(props, profiles, translation, reducedMotion, isDeleting, deletingIds);

  const selectedSessions = useMemo(
    () => state.sessions.filter((s) => state.selectedSessionIds.has(s.id)),
    [state.sessions, state.selectedSessionIds]
  );

  return (
    <div className="flex h-full flex-col gap-3 overflow-hidden select-none">
      {/* 1. 顶栏控制台（磨砂玻璃卡片） */}
      <SessionMasterHeader {...props} isDeleting={isDeleting} />

      {sessionsError && state.sessions.length > 0 && (
        <div role="alert" className="rounded-xl border border-[var(--md-sys-color-error)] bg-[var(--md-sys-color-error-container)] px-4 py-2 text-xs text-[var(--md-sys-color-on-error-container)]">
          {translation.t('sessionsLoadFailedStaleNotice')}
        </div>
      )}

      {/* 2. 批量多选浮动操作栏（仅在批量模式下平滑展开） */}
      {isSelectionMode && (
        <SessionBatchBar
          batchBarRef={batchBarRef}
          state={state}
          isCustomRuleActive={isCustomRuleActive}
          onResetCleanupRule={props.onResetCleanupRule}
          onOpenCleanupRuleDialog={props.onOpenCleanupRuleDialog}
          onSelectAllVisible={props.onSelectAllVisible}
          onBatchMove={props.onBatchMove}
          selectedSessions={selectedSessions}
          onBatchDelete={props.onBatchDelete}
        />
      )}

      {/* 2.2 非批量模式下的删除进度横幅（单条删除或删除中切回普通视图） */}
      {!isSelectionMode && isDeleting && <SessionDeleteProgressBanner />}

      {/* 2.5 清理规则生效中提示横幅（当未处于多选模式时，支持一键转入批量全选清理） */}
      {!isSelectionMode && !isDeleting && isCustomRuleActive && state.filteredSessions.length > 0 && (
        <SessionCleanupBanner
          cleanupBannerRef={cleanupBannerRef}
          state={state}
          onResetCleanupRule={props.onResetCleanupRule}
          onApplyCleanupAndSelectAll={props.onApplyCleanupAndSelectAll}
        />
      )}

      {/* 3. 会话列表主体 */}
      <SessionListResults
        isRefreshing={props.isRefreshing}
        isDeleting={isDeleting}
        state={state}
        deferredSessions={deferredSessions}
        emptyIconRef={emptyIconRef}
        sessionsError={sessionsError}
        sourceDetectionIncomplete={sourceDetectionIncomplete}
        listRef={listRef}
        deferredGroups={deferredGroups}
        onToggleGroupExpanded={props.onToggleGroupExpanded}
        isSelectionMode={isSelectionMode}
        onToggleSelectGroup={props.onToggleSelectGroup}
        renderSession={renderSession}
      />
    </div>
  );
};

function useSessionListMotion(state: SessionUiState) {
  const reducedMotion = useReducedMotion();

  // 列表入场编排：只在观察视角变化时重放（分面 / 排序 / 工程 / 平铺与分组）
  const listRef = useRef<HTMLDivElement | null>(null);
  const listMotionSignature = [
    state.currentFilter.groupByPath ? 'grouped' : 'flat',
    state.activeSourceTab ?? 'ALL',
    state.currentFilter.sortOrder,
    state.currentFilter.selectedWorkspace ?? '',
  ].join('|');
  useSessionListReveal(listRef, listMotionSignature);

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
    const tween = webMotion.to(icon, {
      y: -6,
      duration: 2.6,
      ease: 'sine.inOut',
      repeat: -1,
      yoyo: true,
    });
    return () => {
      tween.kill();
      webMotion.set(icon, { clearProps: 'transform' });
    };
  }, [state.filteredSessions.length, reducedMotion]);

  return { batchBarRef, cleanupBannerRef, emptyIconRef, listRef, reducedMotion };
}

function useSessionContextProfiles(sessions: SessionSummary[], groups: SessionGroup[] | null) {
  const { modelConfig, officialCatalog } = useModelContextSources();
  return useMemo(() => {
    // 只解析实际展示的上下文，同一模型在本次列表快照内共用窗口。
    const profiles = new Map<string, ModelContextProfile>();
    const add = ({ lastModelId, contextTokens = 0 }: SessionSummary) => {
      if (!lastModelId || contextTokens <= 0 || profiles.has(lastModelId)) return;
      profiles.set(lastModelId, resolveModelContextProfile(lastModelId, modelConfig, officialCatalog));
    };
    if (groups) {
      for (const group of groups) {
        if (group.isExpanded) group.items.forEach(add);
      }
    } else {
      sessions.forEach(add);
    }
    return profiles;
  }, [sessions, groups, modelConfig, officialCatalog]);
}

function useSessionRowRenderer(
  props: SessionMasterListProps,
  profiles: ReadonlyMap<string, ModelContextProfile>,
  { t, language }: TranslationContext,
  reducedMotion: boolean,
  isAnyDeleting: boolean,
  deletingIds: ReadonlySet<string>,
) {
  const { state, onToggleSelectSession, onRename, onMove, onHandoff, onReveal, onDelete, onTogglePin } = props;
  const observeRow = useMemo(createSessionRowObserver, []);
  // 列表内只保留一份回调，避免给每张卡片现造闭包（否则 memo 永远失效）
  const handleToggleSelect = useCallback(
    (session: SessionSummary) => onToggleSelectSession(session.id),
    [onToggleSelectSession]
  );
  const handleTogglePin = useMemo(
    () => (onTogglePin ? (session: SessionSummary) => onTogglePin(session.id) : undefined),
    [onTogglePin]
  );

  return useCallback(
    (session: SessionSummary, grouped: boolean, initiallyVisible: boolean, activeActionLabel?: string) => (
      <CompactSessionCard
        key={session.id}
        session={session}
        initiallyVisible={initiallyVisible}
        observeRow={observeRow}
        t={t}
        isZh={language !== 'en-US'}
        reducedMotion={reducedMotion}
        contextProfile={session.lastModelId ? profiles.get(session.lastModelId) : undefined}
        isActive={activeActionLabel !== undefined}
        activeActionLabel={activeActionLabel}
        isSelectionMode={state.isSelectionMode}
        isSelected={state.selectedSessionIds.has(session.id)}
        isDeleting={deletingIds.has(session.id)}
        isAnyDeleting={isAnyDeleting}
        isGroupedChild={grouped}
        showWorkspaceBadge={!grouped}
        onToggleSelect={handleToggleSelect}
        onRename={onRename}
        onMove={onMove}
        onHandoff={onHandoff}
        onReveal={onReveal}
        onDelete={onDelete}
        onTogglePin={handleTogglePin}
      />
    ),
    [
      profiles,
      observeRow,
      t,
      language,
      reducedMotion,
      state.isSelectionMode,
      state.selectedSessionIds,
      isAnyDeleting,
      deletingIds,
      handleToggleSelect,
      onRename,
      onMove,
      onHandoff,
      onReveal,
      onDelete,
      handleTogglePin,
    ]
  );
}
