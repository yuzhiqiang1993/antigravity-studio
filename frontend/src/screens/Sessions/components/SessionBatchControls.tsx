import React from 'react';
import { CheckSquare, Filter, X, FolderInput, Trash2 } from 'lucide-react';
import { StudioButton } from '../../../components/ui/StudioButton';
import { useTranslation } from '../../../i18n';
import { type SessionSummary, type SessionUiState } from '../../../domain/session/types';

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

  return (
    <div
      ref={batchBarRef}
      className="flex flex-wrap items-center justify-between gap-3 rounded-xl border px-3.5 py-2 bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_36%,var(--md-sys-color-surface))] border-[color-mix(in_srgb,var(--md-sys-color-primary)_30%,transparent)] text-[var(--md-sys-color-on-primary-container)] shadow-2xs"
    >
      {/* 左侧：已选计数与快速筛选徽章 */}
      <div className="flex items-center gap-2.5">
        <CheckSquare size={15} className="text-[var(--md-sys-color-on-primary-container)]" />
        <span className="text-xs font-semibold tabular-nums">
          {t('sessionsBatchSelectedCount', { count: state.selectedSessionIds.size })}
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

      {/* 右侧：快速筛选入口、全选、批量迁移、批量删除（复用共享 StudioButton，未选中时不显示 (0)） */}
      <div className="flex items-center gap-2">
        <StudioButton
          variant="neutral"
          size="xs"
          icon={<Filter size={12} />}
          onClick={onOpenCleanupRuleDialog}
        >
          {t('sessionsQuickFilter')}
        </StudioButton>

        <StudioButton variant="text" size="xs" onClick={onSelectAllVisible}>
          {t('sessionsBatchSelectAll')}
        </StudioButton>

        <StudioButton
          variant="neutral"
          size="xs"
          icon={<FolderInput size={12.5} />}
          disabled={state.selectedSessionIds.size === 0}
          onClick={() => onBatchMove(selectedSessions)}
        >
          {state.selectedSessionIds.size > 0
            ? t('sessionsBatchMoveCount', { count: state.selectedSessionIds.size })
            : t('sessionsBatchMoveShort')}
        </StudioButton>

        <StudioButton
          variant="destructive"
          size="xs"
          icon={<Trash2 size={12.5} />}
          disabled={state.selectedSessionIds.size === 0}
          onClick={() => onBatchDelete(Array.from(state.selectedSessionIds))}
        >
          {state.selectedSessionIds.size > 0
            ? t('sessionsBatchDeleteCount', { count: state.selectedSessionIds.size })
            : t('commonDelete')}
        </StudioButton>
      </div>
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
