import React from 'react';
import { CheckSquare, Filter, X, FolderInput, Trash2, Loader2 } from 'lucide-react';
import { StudioButton } from '../../../components/ui/StudioButton';
import { useTranslation, type I18nKey } from '../../../i18n';
import { type SessionSummary, type SessionUiState } from '../../../domain/session/types';
import { sessionTitleOrFallback } from '../../../domain/session/filterAndSorter';
import {
  resolveSessionDeletePercent,
  type SessionDeletePhase,
} from '../../../domain/session/deleteProgress';
import { useSessionStore } from '../../../stores/useSessionStore';
import { formatBytes } from '../../../utils/format';

const DELETE_PHASE_LABEL_KEYS: Record<SessionDeletePhase, I18nKey> = {
  preparing: 'sessionsDeletePhasePreparing',
  deleting_files: 'sessionsDeletePhaseFiles',
  syncing_hosts: 'sessionsDeletePhaseSyncing',
  notifying_hosts: 'sessionsDeletePhaseNotifying',
  refreshing: 'sessionsDeletePhaseRefreshing',
};

function useDeleteProgressView() {
  const { t } = useTranslation();
  const task = useSessionStore((s) => s.deleteTask);
  if (!task?.active) return null;

  const phaseText = t(DELETE_PHASE_LABEL_KEYS[task.phase]);
  const id = !task.batch && task.targetIds.values().next().value;
  const title = id && sessionTitleOrFallback({ id, title: task.targetTitle ?? '' }, t);
  const summaryText = title
    ? t('sessionsDeleteSingleProgress', { title, phase: phaseText })
    : phaseText;
  const percent = resolveSessionDeletePercent(task.phase, task.completed, task.total);
  const counterText = task.batch || task.total > 1 ? `${task.completed} / ${task.total}` : null;

  return { task, summaryText, percent, counterText };
}

function DeleteProgressTrack({ percent }: { percent: number | null }) {
  return (
    <div
      aria-hidden="true"
      className="pointer-events-none absolute inset-x-0 bottom-0 h-[3px] overflow-hidden bg-[color-mix(in_srgb,var(--studio-status-destructive)_14%,transparent)]"
    >
      {percent === null ? (
        <div className="studio-progress-indeterminate h-full w-1/3 rounded-full bg-[var(--studio-status-destructive)]" />
      ) : (
        <div
          className="h-full rounded-full bg-[var(--studio-status-destructive)] transition-[width] duration-200 ease-out"
          style={{ width: `${percent}%` }}
        />
      )}
    </div>
  );
}

function DeleteProgressSummary({
  summaryText,
  counterText,
  percent,
}: {
  summaryText: string;
  counterText: string | null;
  percent: number | null;
}) {
  return (
    <div className="flex min-w-0 items-center gap-2">
      <Loader2 size={14} className="shrink-0 animate-spin text-[var(--studio-status-destructive)]" />
      <span className="truncate text-xs font-semibold">{summaryText}</span>
      {counterText && (
        <span className="shrink-0 rounded-full border border-[color-mix(in_srgb,var(--studio-status-destructive)_28%,transparent)] bg-[color-mix(in_srgb,var(--studio-status-destructive)_12%,transparent)] px-2 py-0.5 font-mono text-[11px] font-semibold tabular-nums">
          {counterText}
        </span>
      )}
      {percent !== null && (
        <span className="shrink-0 font-mono text-[11px] font-semibold tabular-nums opacity-80">
          {percent}%
        </span>
      )}
    </div>
  );
}

interface SessionBatchBarProps {
  batchBarRef: React.RefObject<HTMLDivElement | null>;
  state: SessionUiState;
  isCustomRuleActive: boolean;
  onResetCleanupRule: (() => void) | undefined;
  onOpenCleanupRuleDialog: () => void;
  onSelectAllVisible: () => void;
  onBatchMove: (sessions: SessionSummary[]) => void;
  selectedSessions: SessionSummary[];
  onBatchDelete: (sessionIds: string[]) => void;
}

function BatchSelectionSummary({
  selectedCount,
  selectedSizeBytes,
  isCustomRuleActive,
  onResetCleanupRule,
}: {
  selectedCount: number;
  selectedSizeBytes: number;
  isCustomRuleActive: boolean;
  onResetCleanupRule: (() => void) | undefined;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex items-center gap-2.5">
      <CheckSquare size={15} className="text-[var(--md-sys-color-on-primary-container)]" />
      <span className="text-xs font-semibold tabular-nums">
        {t('sessionsBatchSelectedCount', { count: selectedCount })}
        {selectedCount > 0 && selectedSizeBytes > 0 && (
          <span className="ml-1.5 font-mono font-medium opacity-80">· {formatBytes(selectedSizeBytes)}</span>
        )}
      </span>

      {/* 快速筛选生效微胶囊 */}
      {isCustomRuleActive && (
        <div className="flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] font-semibold studio-badge-active">
          <Filter size={11} />
          <span>{t('sessionsQuickFilterActiveBadge')}</span>
          {onResetCleanupRule && (
            <button
              type="button"
              onClick={onResetCleanupRule}
              className="ml-0.5 rounded-full p-0.5 hover:bg-black/10 dark:hover:bg-white/10 cursor-pointer"
              title={t('sessionsClearFilter')}
            >
              <X size={10} />
            </button>
          )}
        </div>
      )}
    </div>
  );
}

export function SessionBatchBar({
  batchBarRef,
  state,
  isCustomRuleActive,
  onResetCleanupRule,
  onOpenCleanupRuleDialog,
  onSelectAllVisible,
  onBatchMove,
  selectedSessions,
  onBatchDelete,
}: SessionBatchBarProps) {
  const { t } = useTranslation();
  const deleteProgress = useDeleteProgressView();
  const isDeleting = Boolean(deleteProgress);
  const selectedCount = state.selectedSessionIds.size;
  const selectedSizeBytes = React.useMemo(
    () => selectedSessions.reduce((sum, s) => sum + (s.sizeBytes || 0), 0),
    [selectedSessions],
  );

  return (
    <div
      ref={batchBarRef}
      role={isDeleting ? 'status' : undefined}
      aria-live={isDeleting ? 'polite' : undefined}
      className={`relative flex flex-wrap items-center justify-between gap-3 overflow-hidden rounded-xl border px-3.5 py-2 shadow-2xs transition-colors ${
        isDeleting
          ? 'bg-[color-mix(in_srgb,var(--md-sys-color-error-container)_38%,var(--md-sys-color-surface))] border-[color-mix(in_srgb,var(--md-sys-color-error)_34%,transparent)] text-[var(--md-sys-color-on-error-container)]'
          : 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_36%,var(--md-sys-color-surface))] border-[color-mix(in_srgb,var(--md-sys-color-primary)_30%,transparent)] text-[var(--md-sys-color-on-primary-container)]'
      }`}
    >
      {deleteProgress ? (
        <DeleteProgressSummary
          summaryText={deleteProgress.summaryText}
          counterText={deleteProgress.counterText}
          percent={deleteProgress.percent}
        />
      ) : (
        <BatchSelectionSummary
          selectedCount={selectedCount}
          selectedSizeBytes={selectedSizeBytes}
          isCustomRuleActive={isCustomRuleActive}
          onResetCleanupRule={onResetCleanupRule}
        />
      )}

      {/* 右侧：快速筛选入口、全选、批量迁移、批量删除（复用共享 StudioButton，未选中时不显示 (0)） */}
      <div className="flex items-center gap-2">
        <StudioButton variant="neutral" size="xs" icon={<Filter size={12} />} disabled={isDeleting} onClick={onOpenCleanupRuleDialog}>
          {t('sessionsQuickFilter')}
        </StudioButton>

        <StudioButton variant="text" size="xs" disabled={isDeleting} onClick={onSelectAllVisible}>
          {t('sessionsBatchSelectAll')}
        </StudioButton>

        <StudioButton
          variant="neutral"
          size="xs"
          icon={<FolderInput size={12.5} />}
          disabled={isDeleting || selectedCount === 0}
          onClick={() => onBatchMove(selectedSessions)}
        >
          {selectedCount > 0 ? t('sessionsBatchMoveCount', { count: selectedCount }) : t('sessionsBatchMoveShort')}
        </StudioButton>

        <StudioButton
          variant="destructive"
          size="xs"
          icon={<Trash2 size={12.5} />}
          loading={isDeleting}
          disabled={!isDeleting && selectedCount === 0}
          onClick={() => onBatchDelete(Array.from(state.selectedSessionIds))}
        >
          {isDeleting
            ? t('sessionsDeleting')
            : selectedCount > 0
              ? t('sessionsBatchDeleteCount', { count: selectedCount })
              : t('commonDelete')}
        </StudioButton>
      </div>

      {deleteProgress && <DeleteProgressTrack percent={deleteProgress.percent} />}
    </div>
  );
}

/** 非批量模式下（单条删除或外部触发删除）的轻量删除进度横幅。 */
export function SessionDeleteProgressBanner() {
  const deleteProgress = useDeleteProgressView();
  if (!deleteProgress) return null;

  return (
    <div
      role="status"
      aria-live="polite"
      className="relative flex items-center justify-between gap-3 overflow-hidden rounded-xl border px-3.5 py-2 bg-[color-mix(in_srgb,var(--md-sys-color-error-container)_38%,var(--md-sys-color-surface))] border-[color-mix(in_srgb,var(--md-sys-color-error)_34%,transparent)] text-[var(--md-sys-color-on-error-container)] shadow-2xs"
    >
      <DeleteProgressSummary
        summaryText={deleteProgress.summaryText}
        counterText={deleteProgress.counterText}
        percent={deleteProgress.percent}
      />
      <DeleteProgressTrack percent={deleteProgress.percent} />
    </div>
  );
}

interface SessionCleanupBannerProps {
  cleanupBannerRef: React.RefObject<HTMLDivElement | null>;
  state: SessionUiState;
  onResetCleanupRule: (() => void) | undefined;
  onApplyCleanupAndSelectAll: (() => void) | undefined;
}

export function SessionCleanupBanner({
  cleanupBannerRef,
  state,
  onResetCleanupRule,
  onApplyCleanupAndSelectAll,
}: SessionCleanupBannerProps) {
  const { t } = useTranslation();

  return (
    <div
      ref={cleanupBannerRef}
      className="flex items-center justify-between gap-3 rounded-xl border px-3.5 py-2 bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_28%,var(--md-sys-color-surface))] border-[color-mix(in_srgb,var(--md-sys-color-primary)_30%,transparent)] text-[var(--md-sys-color-on-surface)]"
    >
      <div className="flex items-center gap-2">
        <Filter size={14} className="text-[var(--studio-text-accent)]" />
        <span className="text-xs font-medium">
          {t('sessionsCleanupActiveBanner')} ({state.filteredSessions.length})
        </span>
      </div>

      <div className="flex items-center gap-2">
        {onResetCleanupRule && (
          <StudioButton variant="text" size="xs" onClick={onResetCleanupRule}>
            {t('sessionsClearFilter')}
          </StudioButton>
        )}

        {onApplyCleanupAndSelectAll && (
          <StudioButton
            variant="primary"
            size="xs"
            icon={<CheckSquare size={12.5} />}
            onClick={onApplyCleanupAndSelectAll}
          >
            {t('sessionsCleanupSelectAllPrompt')}
          </StudioButton>
        )}
      </div>
    </div>
  );
}
