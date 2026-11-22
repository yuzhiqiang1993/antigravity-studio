import { useSyncExternalStore } from 'react';
import { Timer } from 'lucide-react';
import type { QuotaRefreshState } from '../../types/ipc';
import { StudioTooltip } from '../../components/StudioTooltip';
import { usePageVisibility } from '../../hooks/usePageVisibility';
import { useTranslation } from '../../i18n';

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

/** Display-only clock: deadlines and retry timing always come from the backend. */
export function QuotaRefreshCountdown({ state, isRefreshing }: {
  state?: QuotaRefreshState;
  isRefreshing: boolean;
}) {
  const { t, language } = useTranslation();
  const isVisible = usePageVisibility();
  const deadline = state?.autoRefreshEnabled && !isRefreshing ? state.nextRefreshAt : 0;
  const activeTick = Boolean(isVisible && deadline && deadline > Date.now());
  const now = useSyncExternalStore(
    activeTick ? subscribeSecondTick : noopSubscribe,
    () => (activeTick ? sharedSecondNow : Date.now()),
    () => Date.now(),
  );

  const seconds = Math.max(0, Math.ceil(((deadline || 0) - now) / 1000));
  const countdown = seconds >= 3600
    ? `${Math.floor(seconds / 3600)}:${String(Math.floor(seconds / 60) % 60).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`
    : `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;
  const label = isRefreshing ? t('accountsQuotaRefreshRunning')
    : !state ? '—'
    : !state.autoRefreshEnabled ? t('accountsQuotaRefreshOff')
    : seconds === 0 ? t('accountsQuotaRefreshDue')
    : countdown;
  const tooltip = !state ? t('accountsQuotaRefreshUnknown') : [
    t(state.isActive ? 'accountsQuotaRefreshActive' : 'accountsQuotaRefreshBackground', { seconds: state.intervalSeconds }),
    isRefreshing ? t('accountsRefreshingTooltip')
      : !state.autoRefreshEnabled ? t('accountsAutoRefreshDisabledTooltip')
      : t('accountsQuotaRefreshNext', { time: new Date(state.nextRefreshAt).toLocaleTimeString(language) }),
    state.lastError ? t('accountsQuotaRefreshLastError', { error: state.lastError }) : '',
  ].filter(Boolean).join('\n');

  return (
    <StudioTooltip text={tooltip} className="shrink-0">
      <span
        className="inline-flex items-center gap-1 whitespace-nowrap font-mono text-[10px] tabular-nums"
        style={{ color: state?.lastError ? 'var(--studio-text-warning)'
          : isRefreshing || state?.isActive ? 'var(--studio-text-accent)'
          : 'var(--md-sys-color-on-surface-variant)' }}
        aria-label={tooltip}
      >
        <Timer size={11} aria-hidden="true" />
        {label}
      </span>
    </StudioTooltip>
  );
}
