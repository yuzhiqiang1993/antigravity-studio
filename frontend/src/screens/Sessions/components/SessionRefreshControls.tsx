import { surfaceControlBg, surfaceControlBorder } from './sessionHeaderStyles';
import refresh from 'react-useanimations/lib/refresh';
import clock from 'react-useanimations/lib/clock';
import { StudioAnimatedIcon } from '../../../components/StudioAnimatedIcon';
import { ChevronDown, RefreshCw, Timer } from 'lucide-react';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../../../components/StudioMenu';
import { useTranslation } from '../../../i18n';
import { type SessionUiState } from '../types';

const AUTO_REFRESH_INTERVALS = [0, 10, 30, 60, 300];

interface SessionRefreshControlsProps {
  state: SessionUiState;
  isRefreshing: boolean;
  onRefresh: () => void;
  open: boolean;
  onToggle: () => void;
  onClose: () => void;
  onAutoRefreshIntervalChange: ((seconds: number) => void) | undefined;
}

export function SessionRefreshControls({
  state,
  isRefreshing,
  onRefresh,
  open,
  onToggle,
  onClose,
  onAutoRefreshIntervalChange,
}: SessionRefreshControlsProps) {
  const { t } = useTranslation();
  // 自动刷新文案与状态
  const autoInterval = state.autoRefreshIntervalSeconds ?? 60;
  const isAutoActive = autoInterval > 0;

  return (
    <div className={`flex h-8 items-center rounded-lg border ${surfaceControlBg} ${surfaceControlBorder}`}>
      <StudioAnimatedIcon
        animation={refresh}
        fallback={
          <RefreshCw
            size={13.5}
            className={isRefreshing ? 'animate-spin text-[var(--studio-text-accent)]' : undefined}
          />
        }
        size={15}
        disabled={isRefreshing}
        playing={isRefreshing}
        strokeColor={
          isRefreshing
            ? 'var(--studio-text-accent)'
            : 'var(--studio-text-secondary)'
        }
        render={(events, animatedIcon) => (
          <StudioTooltip text={t('sessionsRefresh' as never) || '刷新会话'}>
            <button
              type="button"
              disabled={isRefreshing}
              aria-label={t('sessionsRefresh' as never) || '刷新会话'}
              {...events}
              onClick={(e) => {
                events.onClick?.(e);
                if (!isRefreshing) onRefresh();
              }}
              className="flex h-8 w-8 items-center justify-center rounded-l-lg text-[var(--studio-text-secondary)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_5%,transparent)] disabled:opacity-50 cursor-pointer"
            >
              {animatedIcon}
            </button>
          </StudioTooltip>
        )}
      />

      <div className="h-4 w-px bg-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]" />

      <div className="relative">
        <StudioAnimatedIcon
          animation={clock}
          fallback={<Timer size={13} />}
          size={13}
          strokeColor={
            isAutoActive
              ? 'var(--studio-text-accent)'
              : 'var(--studio-icon-muted)'
          }
          render={(events, animatedIcon) => (
            <StudioTooltip
              text={
                isAutoActive
                  ? t('sessionsAutoRefreshActive' as never, { seconds: autoInterval }) || `自动刷新：每${autoInterval}秒（点击修改）`
                  : t('sessionsAutoRefreshInactive' as never) || '自动刷新：已关闭（点击设置）'
              }
            >
              <button
                type="button"
                {...events}
                onClick={(e) => {
                  events.onClick?.(e);
                  onToggle();
                }}
                className={`flex h-8 items-center gap-1 rounded-r-lg px-2 text-xs font-medium transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_5%,transparent)] cursor-pointer ${
                  isAutoActive ? 'text-[var(--studio-text-accent)] font-semibold' : 'text-[var(--studio-text-muted)]'
                }`}
              >
                {animatedIcon}
                {isAutoActive && <span className="font-mono tabular-nums">{autoInterval}s</span>}
                <ChevronDown size={11} className="opacity-70" />
              </button>
            </StudioTooltip>
          )}
        />

        <StudioDropdownMenu
          open={open}
          onClose={() => onClose()}
          align="right"
          minWidth={140}
        >
          {AUTO_REFRESH_INTERVALS.map((sec) => (
            <StudioDropdownMenuItem
              key={sec}
              text={
                sec === 0
                  ? t('sessionsAutoRefreshOff' as never) || '关闭自动刷新'
                  : t('sessionsAutoRefreshSeconds' as never, { seconds: sec }) || `${sec}秒`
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
