import React, { useCallback, useDeferredValue, useLayoutEffect, useMemo, useRef } from 'react';
import { CompactSessionCard } from './CompactSessionCard';
import { SessionMasterHeader } from './SessionMasterHeader';
import { useTranslation } from '../../../i18n';
import { useSessionListReveal } from '../motion/useSessionListReveal';
import { useEnterOnMount } from '../../../components/motion/useEnterOnMount';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { useInFlightSessionStore } from '../../../stores/useInFlightSessionStore';
import { resolveLiveSessionActionLabel } from '../../../utils/actionLabels.ts';
import { webMotion } from '../../../utils/webMotion';
import {
  type SessionFilter,
  type SessionSourceType,
  type SessionSummary,
  type SessionUiState,
} from '../types';
import { SessionListResults } from './SessionListResults';
import { SessionBatchBar, SessionCleanupBanner } from './SessionBatchControls';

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
 * 会话管理主列表容器组件。
 * - 顶栏一体化控制台；
 * - 批量多选浮动操作栏；
 * - 清理规则横幅；
 * - 目录分组 vs 平铺列表两种模式渲染。
 */
export const SessionMasterList: React.FC<SessionMasterListProps> = (props) => {
  const { state, sessionsError, sourceDetectionIncomplete } = props;
  const { t } = useTranslation();
  const { batchBarRef, cleanupBannerRef, emptyIconRef, listRef } = useSessionListMotion(state);
  const renderSession = useSessionRowRenderer(props);

  const isSelectionMode = state.isSelectionMode;
  const isCustomRuleActive = state.currentFilter.cleanupRule.isCustomActive;

  // 列表数据走低优先级渲染：切换平铺/分组、展开分组这类重排不会挡在点击反馈之前，
  // 按钮和胶囊先落地，卡片列表随后用一帧补上。
  const deferredSessions = useDeferredValue(state.filteredSessions);
  const deferredGroups = useDeferredValue(state.groups);

  const selectedSessions = useMemo(
    () => state.sessions.filter((s) => state.selectedSessionIds.has(s.id)),
    [state.sessions, state.selectedSessionIds]
  );

  return (
    <div className="flex h-full flex-col gap-3 overflow-hidden select-none">
      {/* 1. 顶栏控制台（磨砂玻璃卡片） */}
      <SessionMasterHeader {...props} />

      {sessionsError && state.sessions.length > 0 && (
        <div role="alert" className="rounded-xl border border-[var(--md-sys-color-error)] bg-[var(--md-sys-color-error-container)] px-4 py-2 text-xs text-[var(--md-sys-color-on-error-container)]">
          {t('sessionsLoadFailedStaleNotice' as never)}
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

      {/* 2.5 清理规则生效中提示横幅（当未处于多选模式时，支持一键转入批量全选清理） */}
      {!isSelectionMode && isCustomRuleActive && state.filteredSessions.length > 0 && (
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

function useActiveSessionMap() {
  const { language } = useTranslation();
  const activeSessions = useInFlightSessionStore((st) => st.activeSessions);
  const prevMapRef = useRef<Map<string, string>>(new Map());

  const activeSessionMap = useMemo(() => {
    const map = new Map<string, string>();
    const en = language === 'en-US';
    for (const raw of activeSessions) {
      if (raw.is_retiring || raw.phase === 'completed') continue;
      const rawSid = String(raw.session_id || raw.id || '').trim();
      const sid = rawSid.includes('::') ? rawSid.split('::')[0].trim() : rawSid;
      if (!sid) continue;
      const label = resolveLiveSessionActionLabel(
        {
          phase: raw.flow_phase || raw.phase,
          actionKind: raw.action_kind || ('actionKind' in raw && typeof raw.actionKind === 'string' ? raw.actionKind : undefined),
          toolCallName: raw.tool_call_name || ('toolCallName' in raw && typeof raw.toolCallName === 'string' ? raw.toolCallName : undefined),
          actionLabel: raw.action_label || ('actionLabel' in raw && typeof raw.actionLabel === 'string' ? raw.actionLabel : undefined),
          backgroundTaskCount:
            typeof raw.background_task_count === 'number'
              ? raw.background_task_count
              : 'backgroundTaskCount' in raw && typeof raw.backgroundTaskCount === 'number'
                ? raw.backgroundTaskCount
                : undefined,
        },
        en,
      );
      map.set(sid, label);
    }
    const prev = prevMapRef.current;
    if (prev.size === map.size) {
      let identical = true;
      for (const [k, v] of map) {
        if (prev.get(k) !== v) {
          identical = false;
          break;
        }
      }
      if (identical) return prev;
    }
    prevMapRef.current = map;
    return map;
  }, [activeSessions, language]);

  return activeSessionMap;
}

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

  return { batchBarRef, cleanupBannerRef, emptyIconRef, listRef };
}

function useSessionRowRenderer({
  state,
  onToggleSelectSession,
  onRename,
  onMove,
  onReveal,
  onDelete,
  onTogglePin,
}: SessionMasterListProps) {
  const activeSessionMap = useActiveSessionMap();
  // 列表内只保留一份回调，避免给每张卡片现造闭包（否则 memo 永远失效）
  const handleToggleSelect = useCallback(
    (session: SessionSummary) => onToggleSelectSession(session.id),
    [onToggleSelectSession]
  );
  const handleTogglePin = useMemo(
    () => (onTogglePin ? (session: SessionSummary) => onTogglePin(session.id) : undefined),
    [onTogglePin]
  );

  return (session: SessionSummary, grouped: boolean) => (
    <CompactSessionCard
      key={session.id}
      session={session}
      isActive={activeSessionMap.has(session.id)}
      activeActionLabel={activeSessionMap.get(session.id)}
      isSelectionMode={state.isSelectionMode}
      isSelected={state.selectedSessionIds.has(session.id)}
      isGeneratingTitle={state.generatingTitleSessionIds?.has(session.id)}
      isGroupedChild={grouped}
      showWorkspaceBadge={!grouped}
      onToggleSelect={handleToggleSelect}
      onRename={onRename}
      onMove={onMove}
      onReveal={onReveal}
      onDelete={onDelete}
      onTogglePin={handleTogglePin}
    />
  );
}
