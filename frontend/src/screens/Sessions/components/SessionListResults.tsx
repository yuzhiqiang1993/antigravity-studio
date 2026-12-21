import { useShallow } from 'zustand/react/shallow';
import React from 'react';
import { Folder, ChevronDown, Inbox } from 'lucide-react';
import { StudioCheckbox } from '../../../components/ui/StudioCheckbox';
import { WorkspacePathActions } from '../../../components/shared/WorkspacePathActions';
import { useTranslation, type TranslationContext } from '../../../i18n';
import { useInFlightSessionStore } from '../../../stores/useInFlightSessionStore';
import { resolveLiveSessionActionLabel } from '../../../utils/actionLabels.ts';
import { formatBytes } from '../../../utils/format';
import { INITIAL_SESSION_ROWS } from '../motion/useSessionListReveal';
import {
  UNCATEGORIZED_WORKSPACE_KEY,
  type SessionGroup,
  type SessionSummary,
  type SessionUiState,
} from '../../../domain/session/types';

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

interface SessionGroupHeadingProps {
  group: SessionGroup;
  t: TranslationContext['t'];
  isGroupAllSelected: boolean;
  onToggleGroupExpanded: (groupKey: string) => void;
  isSelectionMode: boolean;
  isDeleting: boolean;
  onToggleSelectGroup: (groupKey: string) => void;
}

const SessionGroupHeading = React.memo(function SessionGroupHeading({
  group,
  t,
  isGroupAllSelected,
  onToggleGroupExpanded,
  isSelectionMode,
  isDeleting,
  onToggleSelectGroup,
}: SessionGroupHeadingProps) {
  const parentPath = formatGroupParentPath(group.fullPath, group.label);

  return (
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
          aria-label={t(group.isExpanded ? 'sessionsGroupCollapse' : 'sessionsGroupExpand')}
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
              disabled={isDeleting}
              onChange={() => onToggleSelectGroup(group.groupKey)}
              size={16}
              aria-label={t('sessionsSelectGroup', { group: group.label })}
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

      {group.fullPath && group.fullPath !== UNCATEGORIZED_WORKSPACE_KEY && (
        <div className="flex min-w-0 max-w-[50%] items-center gap-1 shrink">
          {parentPath && (
            <span
              className="min-w-0 truncate font-mono text-[11px] text-[var(--studio-text-muted)]"
              title={group.fullPath}
            >
              {parentPath}
            </span>
          )}
          <WorkspacePathActions workspacePath={group.fullPath} iconSize={12} />
        </div>
      )}
    </div>
  );
});

interface SessionEmptyStateProps {
  emptyIconRef: React.RefObject<SVGSVGElement | null>;
  sessionsError: string | null;
  state: SessionUiState;
  sourceDetectionIncomplete: boolean;
}

function SessionEmptyState({
  emptyIconRef,
  sessionsError,
  state,
  sourceDetectionIncomplete,
}: SessionEmptyStateProps) {
  const { t } = useTranslation();

  return (
    <div className="flex h-64 flex-col items-center justify-center gap-2.5 text-center text-[var(--studio-text-muted)]">
      <Inbox ref={emptyIconRef} size={42} strokeWidth={1.5} className="opacity-60" />
      <div className="text-sm font-semibold text-[var(--studio-text-primary)]">
        {sessionsError && state.sessions.length === 0
          ? t('sessionsLoadFailed')
          : sourceDetectionIncomplete && state.sessions.length === 0
          ? t('sessionsSourceIncompleteEmpty')
          : state.currentFilter.query || state.activeSourceTab || state.currentFilter.selectedWorkspace
          ? t('sessionsNoMatchingSessions')
          : t('sessionsNoSessions')}
      </div>
      <p className="max-w-md text-xs text-[var(--studio-text-muted)]">
        {sessionsError && state.sessions.length === 0
          ? sessionsError
          : sourceDetectionIncomplete && state.sessions.length === 0
          ? t('sessionsSourceIncompleteNotice')
          : t('sessionsSearchNoResultsDesc')}
      </p>
    </div>
  );
}

function useActiveSessionMap(en: boolean, visible: () => ReadonlySet<string>) {
  // 仅比较展示用的会话 ID 和动作标签，忽略 Token 和时延心跳。
  return useInFlightSessionStore(useShallow((st) => {
    const active = new Map<string, string>();
    for (const raw of st.activeSessions) {
      if (raw.is_retiring || raw.phase === 'completed') continue;
      const rawSid = String(raw.session_id || raw.id || '').trim();
      const sid = rawSid.includes('::') ? rawSid.split('::')[0].trim() : rawSid;
      if (!sid || !visible().has(sid)) continue;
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
      active.set(sid, label);
    }
    return active;
  }));
}

interface SessionListResultsProps {
  isRefreshing: boolean;
  isDeleting?: boolean;
  state: SessionUiState;
  deferredSessions: SessionSummary[];
  emptyIconRef: React.RefObject<SVGSVGElement | null>;
  sessionsError: string | null;
  sourceDetectionIncomplete: boolean;
  listRef: React.RefObject<HTMLDivElement | null>;
  deferredGroups: SessionGroup[];
  onToggleGroupExpanded: (groupKey: string) => void;
  isSelectionMode: boolean;
  onToggleSelectGroup: (groupKey: string) => void;
  renderSession: (session: SessionSummary, grouped: boolean, initiallyVisible: boolean, activeActionLabel?: string) => React.JSX.Element;
}

export function SessionListResults({
  isRefreshing,
  isDeleting = false,
  state,
  deferredSessions,
  emptyIconRef,
  sessionsError,
  sourceDetectionIncomplete,
  listRef,
  deferredGroups,
  onToggleGroupExpanded,
  isSelectionMode,
  onToggleSelectGroup,
  renderSession,
}: SessionListResultsProps) {
  return (
    <div className="relative flex-1 overflow-hidden">
      {/* 有数据时的刷新指示：细进度条，不挤占布局（删除进度条可见时避免双进度条叠加） */}
      {isRefreshing && !isDeleting && state.sessions.length > 0 && (
        <div className="pointer-events-none absolute inset-x-0 top-0 z-10 h-[2px] overflow-hidden">
          <div className="studio-progress-indeterminate h-full w-1/3 rounded-full bg-[var(--md-sys-color-primary)]" />
        </div>
      )}

      <div className="@container h-full overflow-y-auto pr-1">
        {deferredSessions.length === 0 && isRefreshing && state.sessions.length === 0 ? (
          <SessionListSkeleton />
        ) : deferredSessions.length === 0 ? (
          <SessionEmptyState
            emptyIconRef={emptyIconRef}
            sessionsError={sessionsError}
            state={state}
            sourceDetectionIncomplete={sourceDetectionIncomplete}
          />
        ) : (
          <SessionRows
            grouped={state.currentFilter.groupByPath}
            selectedSessionIds={state.selectedSessionIds}
            deferredSessions={deferredSessions}
            deferredGroups={deferredGroups}
            listRef={listRef}
            isSelectionMode={isSelectionMode}
            isDeleting={isDeleting}
            onToggleGroupExpanded={onToggleGroupExpanded}
            onToggleSelectGroup={onToggleSelectGroup}
            renderSession={renderSession}
          />
        )}
      </div>
    </div>
  );
}

// 刷新指示和错误提示在列表外更新，沿用相同快照时不重新创建每一行的 React 元素。
const SessionRows = React.memo(function SessionRows({
  grouped, selectedSessionIds, deferredSessions, deferredGroups, listRef, isSelectionMode, isDeleting,
  onToggleGroupExpanded, onToggleSelectGroup, renderSession,
}: Pick<SessionListResultsProps,
  'deferredSessions' | 'deferredGroups' | 'listRef' | 'isSelectionMode' |
  'onToggleGroupExpanded' | 'onToggleSelectGroup' | 'renderSession'
> & {
  grouped: boolean;
  isDeleting: boolean;
  selectedSessionIds: SessionUiState['selectedSessionIds'];
}) {
  const { t, language } = useTranslation();
  const visible = React.useMemo(() => {
    // 在途列表为空时不必为每次搜索建立整页索引。
    let ids: Set<string> | undefined;
    return () => {
      if (ids) return ids;
      ids = new Set<string>();
      if (grouped) {
        for (const group of deferredGroups) {
          if (!group.isExpanded) continue;
          for (const session of group.items) ids.add(session.id);
        }
      } else {
        for (const session of deferredSessions) ids.add(session.id);
      }
      return ids;
    };
  }, [grouped, deferredGroups, deferredSessions]);
  const activeSessionMap = useActiveSessionMap(language === 'en-US', visible);
  // 首屏直接展示，后续由滚动容器按需挂载。所有展开的分组共用这批名额。
  let rowIndex = 0;
  const renderRow = (session: SessionSummary) =>
    renderSession(session, grouped, rowIndex++ < INITIAL_SESSION_ROWS, activeSessionMap.get(session.id));

  return grouped ? (
    /* 目录分组模式：每组为一张统一承载面，组头与组内分割行层次清晰、零套娃边框 */
    <div ref={listRef} className="flex flex-col gap-3 pb-6">
      {deferredGroups.map((group: SessionGroup) => {
        const isGroupAllSelected =
          isSelectionMode &&
          group.items.length > 0 &&
          group.items.every((it) => selectedSessionIds.has(it.id));

        return (
          <section
            key={group.groupKey}
            className="flex flex-col overflow-hidden rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] bg-[var(--md-sys-color-surface)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container)_52%,var(--md-sys-color-surface))] shadow-2xs"
          >
            {/* 分组头部 */}
            <SessionGroupHeading
              group={group}
              t={t}
              isGroupAllSelected={isGroupAllSelected}
              onToggleGroupExpanded={onToggleGroupExpanded}
              isSelectionMode={isSelectionMode}
              isDeleting={isDeleting}
              onToggleSelectGroup={onToggleSelectGroup}
            />

            {/* 分组内无嵌套纯分割行列表（相对组头缩进以对齐父子层级） */}
            {group.isExpanded && (
              <div className="divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)]">
                {group.items.map(renderRow)}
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
        {deferredSessions.map(renderRow)}
      </div>
    </div>
  );
});
