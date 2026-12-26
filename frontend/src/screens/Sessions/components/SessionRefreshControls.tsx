import { SESSION_REFRESH_DEFAULT_SECONDS, SESSION_REFRESH_INTERVALS } from '../../../domain/session/autoRefresh';
import { surfaceControlBg, surfaceControlBorder } from './sessionHeaderStyles';
import { ChevronDown, RefreshCw, Timer } from 'lucide-react';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../../../components/ui/StudioMenu';
import { useTranslation } from '../../../i18n';
import { type SessionUiState } from '../../../domain/session/types';

interface SessionRefreshControlsProps {
  state: SessionUiState;
  isRefreshing: boolean;
  isDeleting?: boolean;
  onRefresh: () => void;
  open: boolean;
  onToggle: () => void;
  onClose: () => void;
  onAutoRefreshIntervalChange: ((seconds: number) => void) | undefined;
}

export function SessionRefreshControls({
  state,
  isRefreshing,
  isDeleting = false,
  onRefresh,
  open,
  onToggle,
  onClose,
  onAutoRefreshIntervalChange,
}: SessionRefreshControlsProps) {
  const { t } = useTranslation();
  // 自动刷新文案与状态
  const autoInterval = state.autoRefreshIntervalSeconds ?? SESSION_REFRESH_DEFAULT_SECONDS;
  const isAutoActive = autoInterval > 0;
  const refreshDisabled = isRefreshing || isDeleting;

  return (
    <div className={`flex h-8 items-center rounded-lg border ${surfaceControlBg} ${surfaceControlBorder}`}>
      <StudioTooltip text={t('sessionsRefresh')}>
        <button
          type="button"
          disabled={refreshDisabled}
          aria-label={t('sessionsRefresh')}
          onClick={() => {
            if (!refreshDisabled) onRefresh();
          }}
          className="flex h-8 w-8 items-center justify-center rounded-l-lg text-[var(--studio-text-secondary)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_5%,transparent)] disabled:opacity-50 disabled:cursor-not-allowed cursor-pointer"
        >
          <RefreshCw
            size={14}
            className={isRefreshing ? 'animate-spin text-[var(--studio-text-accent)]' : undefined}
          />
        </button>
      </StudioTooltip>

      <div className="h-4 w-px bg-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]" />

      <div className="relative">
        <StudioTooltip
          text={
            isAutoActive
              ? t('sessionsAutoRefreshActive', { seconds: autoInterval })
              : t('sessionsAutoRefreshInactive')
          }
        >
          <button
            type="button"
            onClick={() => onToggle()}
            className={`flex h-8 items-center gap-1 rounded-r-lg px-2 text-xs font-medium transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_5%,transparent)] cursor-pointer ${
              isAutoActive ? 'text-[var(--studio-text-accent)] font-semibold' : 'text-[var(--studio-text-muted)]'
            }`}
          >
            <Timer className="studio-action-icon" size={13} color={isAutoActive ? 'var(--studio-text-accent)' : 'var(--studio-icon-muted)'} />
            {isAutoActive && <span className="font-mono tabular-nums">{t('sessionsAutoRefreshSeconds', { seconds: autoInterval })}</span>}
            <ChevronDown size={11} className="opacity-70" />
          </button>
        </StudioTooltip>

        <StudioDropdownMenu
          open={open}
          onClose={() => onClose()}
          align="right"
          minWidth={140}
        >
          {SESSION_REFRESH_INTERVALS.map((sec) => (
            <StudioDropdownMenuItem
              key={sec}
              text={
                sec === 0
                  ? t('sessionsAutoRefreshOff')
                  : t('sessionsAutoRefreshSeconds', { seconds: sec })
              }
              isSelected={autoInterval === sec}
              showCheckSlot
              onClick={() => {
                onAutoRefreshIntervalChange?.(sec);
                onClose();
              }}
            />
          ))}
        </StudioDropdownMenu>
      </div>
    </div>
  );
}
