import React from 'react';
import { CheckSquare, Filter, X, FolderInput, Trash2 } from 'lucide-react';
import { StudioButton } from '../../../components/StudioButton';
import { useTranslation } from '../../../i18n';
import { type SessionSummary, type SessionUiState } from '../types';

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
  );
}
