import { Check, Play, Square } from 'lucide-react';
import { StudioButton } from '../../../../components/ui/StudioButton';
import type { ClaudeScreeningProgress } from '../../../../types/ipc';
import { useTranslation } from '../../../../i18n';
import type { useScreeningActions } from './useScreeningActions';

export function ScreeningProgressBar({ progress }: { progress: ClaudeScreeningProgress }) {
  const { t } = useTranslation();
  if (!progress.is_running && progress.finished_count <= 0) return null;
  const percent = progress.total_count > 0 ? (progress.finished_count / progress.total_count) * 100 : 0;
  return (
    <div
      className="flex flex-col gap-1.5 rounded-xl border p-3.5"
      style={{
        borderColor: 'var(--studio-badge-active-border)',
        backgroundColor: 'var(--studio-badge-active-bg)',
      }}
    >
      <div className="flex items-center justify-between text-[12px]">
        <span className="font-semibold text-[var(--studio-badge-active-fg)]">
          {t('claudeScreeningProgressOverview', {
            finished: progress.finished_count,
            total: progress.total_count,
            success: progress.success_count,
            failed: progress.failed_count,
          })}
        </span>
        <span className="font-mono font-bold text-[var(--studio-badge-active-fg)]">
          {Math.round(percent)}%
        </span>
      </div>
      <div className="h-2 w-full overflow-hidden rounded-full bg-[var(--md-sys-color-surface-container-highest)]">
        <div
          className="h-full rounded-full bg-[var(--md-sys-color-primary)] transition-all duration-300 ease-out"
          style={{ width: `${percent}%` }}
        />
      </div>
    </div>
  );
}

interface ScreeningFooterProps {
  progress: ClaudeScreeningProgress;
  actions: ReturnType<typeof useScreeningActions>;
  accountCount: number;
  modelCount: number;
}

export function ScreeningFooter({ progress, actions, accountCount, modelCount }: ScreeningFooterProps) {
  const { t } = useTranslation();
  return (
    <div
      className="flex shrink-0 items-center justify-between border-t px-6 py-3.5 select-none"
      style={{
        borderColor: 'var(--md-sys-color-outline-variant)',
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 75%, transparent)',
      }}
    >
      <div className="text-xs text-[var(--studio-text-secondary)]">
        <span>{t('claudeScreeningSelected')} </span>
        <span className="font-semibold text-[var(--studio-text-accent)]">
          {actions.selectedCount}
        </span>
        <span> / {accountCount} {t('claudeScreeningAccountUnit')}</span>
      </div>

      <div className="flex items-center gap-2.5">
        {progress.is_running ? (
          <StudioButton
            type="button"
            variant="destructive"
            size="sm"
            icon={<Square className="h-3.5 w-3.5 fill-current" />}
            onClick={actions.stop}
          >
            <span>{t('claudeScreeningStop')}</span>
          </StudioButton>
        ) : progress.finished_count > 0 ? (
          <>
            <StudioButton
              type="button"
              variant="outlined"
              size="sm"
              onClick={actions.close}
            >
              {t('claudeScreeningClose')}
            </StudioButton>
            <StudioButton
              type="button"
              size="sm"
              loading={actions.isApplying}
              icon={<Check className="h-4 w-4 stroke-[3]" />}
              onClick={actions.apply}
            >
              <span>{t('claudeScreeningApplyAndClose')}</span>
            </StudioButton>
          </>
        ) : (
          <>
            <StudioButton
              type="button"
              variant="outlined"
              size="sm"
              onClick={actions.close}
            >
              {t('commonCancel')}
            </StudioButton>
            <StudioButton
              type="button"
              size="sm"
              disabled={actions.selectedCount === 0 || modelCount === 0}
              onClick={actions.start}
              icon={<Play className="h-3.5 w-3.5 fill-current" />}
            >
              <span>{t('claudeScreeningStart')}</span>
            </StudioButton>
          </>
        )}
      </div>
    </div>
  );
}
