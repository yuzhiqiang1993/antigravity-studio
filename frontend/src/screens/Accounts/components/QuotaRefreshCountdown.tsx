import { useSyncExternalStore } from 'react';
import { Timer, TimerOff } from 'lucide-react';
import type { QuotaRefreshState } from '../../../types/ipc';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { usePageVisibility } from '../../../hooks/usePageVisibility';
import { useTranslation } from '../../../i18n';

let sharedSecondNow = Date.now();
let sharedSecondTimer: ReturnType<typeof setInterval> | null = null;
const secondTickSubscribers = new Set<() => void>();

function subscribeSecondTick(listener: () => void): () => void {
  secondTickSubscribers.add(listener);
  if (secondTickSubscribers.size === 1 && sharedSecondTimer === null && typeof window !== 'undefined') {
    sharedSecondNow = Date.now();
    sharedSecondTimer = window.setInterval(() => {
      sharedSecondNow = Date.now();
      for (const fn of secondTickSubscribers) fn();
    }, 1000);
  }
  return () => {
    secondTickSubscribers.delete(listener);
    if (secondTickSubscribers.size === 0 && sharedSecondTimer !== null) {
      clearInterval(sharedSecondTimer);
      sharedSecondTimer = null;
    }
  };
}

function noopSubscribe(): () => void {
  return () => {};
}

function formatRefreshInterval(seconds: number, t: ReturnType<typeof useTranslation>['t']): string {
  if (seconds >= 3600 && seconds % 3600 === 0) {
    return `${seconds / 3600} ${t('quotaRefreshUnitHour')}`;
  }
  if (seconds >= 60 && seconds % 60 === 0) {
    return `${seconds / 60} ${t('quotaRefreshUnitMinute')}`;
  }
  if (seconds > 60) {
    return `${Math.floor(seconds / 60)} ${t('quotaRefreshUnitMinute')} ${seconds % 60} ${t('quotaRefreshUnitSecond')}`;
  }
  return `${seconds} ${t('quotaRefreshUnitSecond')}`;
}

/** Display-only clock: deadlines and retry timing always come from the backend. */
export function QuotaRefreshCountdown({ state, isRefreshing, compact = false }: {
  state?: QuotaRefreshState;
  isRefreshing: boolean;
  compact?: boolean;
}) {
  const { t, language } = useTranslation();
  const isVisible = usePageVisibility();
  const hasSchedule = Boolean(state?.autoRefreshEnabled && state.nextRefreshAt > 0);
  const deadline = hasSchedule && !isRefreshing ? state!.nextRefreshAt : 0;
  const renderNow = Date.now();
  const activeTick = isVisible && deadline > renderNow;
  const now = useSyncExternalStore(
    activeTick ? subscribeSecondTick : noopSubscribe,
    () => (activeTick ? Math.max(sharedSecondNow, renderNow) : renderNow),
    () => deadline,
  );

  if (!isRefreshing && !state) {
    return null;
  }

  const seconds = Math.max(0, Math.ceil((deadline - now) / 1000));
  const countdown = seconds >= 3600
    ? `${Math.floor(seconds / 3600)}:${String(Math.floor(seconds / 60) % 60).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`
    : `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;
  const isManualOnly = state?.autoRefreshEnabled === false;
  const label = isRefreshing
    ? t('accountsQuotaRefreshRunning')
    : !hasSchedule
      ? t(isManualOnly ? 'accountsQuotaRefreshManual' : 'accountsQuotaRefreshPaused')
      : seconds === 0 ? t('accountsQuotaRefreshDue') : countdown;
  const tooltip = !state
    ? t('accountsRefreshingTooltip')
    : !hasSchedule && !isRefreshing
      ? t(isManualOnly ? 'accountsQuotaRefreshManualHint' : 'accountsQuotaRefreshPausedHint')
      : [
        t(state.isActive ? 'accountsQuotaRefreshActive' : 'accountsQuotaRefreshBackground', {
          interval: formatRefreshInterval(state.intervalSeconds, t),
        }),
        isRefreshing
          ? t('accountsRefreshingTooltip')
          : t('accountsQuotaRefreshNext', { time: new Date(state.nextRefreshAt).toLocaleTimeString(language) }),
        state.lastError ? t('accountsQuotaRefreshLastError', { error: state.lastError }) : '',
      ].filter(Boolean).join('\n');

  const compactBg = compact
    ? state?.lastError
      ? 'color-mix(in srgb, var(--studio-status-warning-container, #FBF0D9) 55%, transparent)'
      : isRefreshing || state?.isActive
        ? 'color-mix(in srgb, var(--md-sys-color-primary-container, #E0F2FE) 50%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 75%, transparent)'
    : undefined;

  return (
    <StudioTooltip text={tooltip} className="shrink-0">
      <span
        className={
          compact
            ? 'inline-flex h-[18px] items-center gap-1 rounded-md px-1.5 whitespace-nowrap font-mono text-[10px] font-medium tabular-nums'
            : 'inline-flex items-center gap-1 whitespace-nowrap font-mono text-[10px] tabular-nums'
        }
        style={{
          backgroundColor: compactBg,
          color: state?.lastError ? 'var(--studio-text-warning)'
            : isRefreshing || state?.isActive ? 'var(--studio-text-accent)'
            : 'var(--md-sys-color-on-surface-variant)',
        }}
        aria-label={tooltip}
      >
        {!hasSchedule && !isRefreshing ? (
          <TimerOff size={compact ? 10 : 11} aria-hidden="true" />
        ) : (
          <Timer size={compact ? 10 : 11} aria-hidden="true" />
        )}
        {label}
      </span>
    </StudioTooltip>
  );
}
