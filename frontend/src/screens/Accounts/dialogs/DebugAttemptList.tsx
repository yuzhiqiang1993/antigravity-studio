import React from 'react';
import { Loader2, ShieldAlert, TriangleAlert } from 'lucide-react';
import type { AccountAPIDebugAttempt, AccountAPIDebugResult } from '../../../types/ipc';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { useTranslation } from '../../../i18n';

export type StatusTone = 'success' | 'warning' | 'error' | 'neutral';

export function statusTone(code: number): StatusTone {
  if (!code) return 'neutral';
  if (code < 300) return 'success';
  if (code < 400 || code === 401 || code === 429) return 'warning';
  return 'error';
}

const toneStyle: Record<StatusTone, React.CSSProperties> = {
  success: {
    backgroundColor: 'var(--studio-badge-success-bg, #E6F2EC)',
    color: 'var(--studio-badge-success-fg, #064E3B)',
  },
  warning: {
    backgroundColor: 'var(--studio-badge-warning-bg, #FBF0D9)',
    color: 'var(--studio-badge-warning-fg, #78350F)',
  },
  error: {
    backgroundColor: 'var(--studio-badge-error-bg, #FDECEC)',
    color: 'var(--studio-badge-error-fg, #7F1D1D)',
  },
  neutral: {
    backgroundColor: 'var(--studio-badge-neutral-bg, #F1F5F9)',
    color: 'var(--studio-badge-neutral-fg, #334155)',
  },
};

export const StatusChip: React.FC<{ code: number }> = ({ code }) => {
  const { t } = useTranslation();
  return (
    <span
      className="inline-flex h-4.5 shrink-0 items-center rounded-full px-1.5 font-mono text-[10px] font-semibold leading-none"
      style={toneStyle[statusTone(code)]}
    >
      {code ? `HTTP ${code}` : t('accountsDebugApiNoHttp')}
    </span>
  );
};

export const DEBUG_PANEL_STYLE: React.CSSProperties = {
  backgroundColor: 'var(--md-sys-color-surface-container-low, #F8FAFC)',
  borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
};

export const DEBUG_DIVIDER_STYLE: React.CSSProperties = {
  borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
};

export interface DebugAttemptListProps {
  result: AccountAPIDebugResult | null;
  loading: boolean;
  attemptIndex: number;
  isBannedAttempt: (attempt?: AccountAPIDebugAttempt) => boolean;
  onSelectAttempt: (index: number) => void;
}

export const DebugAttemptList: React.FC<DebugAttemptListProps> = ({
  result,
  loading,
  attemptIndex,
  isBannedAttempt,
  onSelectAttempt,
}) => {
  const { t } = useTranslation();

  return (
    <section
      className="flex w-66 shrink-0 flex-col overflow-hidden rounded-xl border"
      style={DEBUG_PANEL_STYLE}
      aria-label={t('accountsDebugApiAttempts')}
    >
      <header className="flex h-9 shrink-0 items-center justify-between gap-2 border-b px-3" style={DEBUG_DIVIDER_STYLE}>
        <StudioTooltip text={t('accountsDebugApiAttemptsTooltip')}>
          <span className="text-[11px] font-semibold" style={{ color: 'var(--studio-text-secondary, #334155)' }}>
            {t('accountsDebugApiAttempts')}
          </span>
        </StudioTooltip>
        {loading ? (
          <Loader2
            size={13}
            className="animate-spin motion-reduce:animate-none"
            style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
          />
        ) : (
          <span className="font-mono text-[10px]" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
            {result?.attempts.length ?? 0}
          </span>
        )}
      </header>
      <div className="studio-scroll-visible min-h-0 flex-1 overflow-y-auto p-1.5">
        {result && result.attempts.length > 0 ? (
          <ol className="flex flex-col gap-1">
            {result.attempts.map((item, index) => {
              const selected = index === attemptIndex;
              const preflight = item.endpoint !== result.endpoint;
              return (
                <li key={index}>
                  <button
                    type="button"
                    aria-current={selected ? 'true' : undefined}
                    aria-label={`#${index + 1} ${item.endpoint} ${item.statusCode ? `HTTP ${item.statusCode}` : t('accountsDebugApiNoHttp')} ${item.durationMs} ms`}
                    onClick={() => onSelectAttempt(index)}
                    className={`flex w-full cursor-pointer flex-col gap-1 rounded-lg border px-2 py-1.5 text-left transition-colors ${
                      selected ? 'border-transparent' : 'border-transparent hover:bg-black/3 dark:hover:bg-white/5'
                    }`}
                    style={
                      selected
                        ? {
                            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent)',
                            boxShadow: 'inset 2px 0 0 var(--md-sys-color-primary, #0284C7)',
                          }
                        : undefined
                    }
                  >
                    <span className="flex w-full items-center gap-1.5">
                      <span className="font-mono text-[10px]" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
                        #{index + 1}
                      </span>
                      <span
                        className="min-w-0 flex-1 truncate font-mono text-[11px]"
                        style={{ color: 'var(--studio-text-primary, #0F172A)' }}
                        title={item.endpoint}
                      >
                        {item.endpoint}
                      </span>
                      {preflight && (
                        <span
                          className="shrink-0 rounded px-1 py-0.5 text-[9px] font-semibold leading-none"
                          style={{
                            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 85%, transparent)',
                            color: 'var(--studio-text-tertiary, #475569)',
                          }}
                        >
                          {t('accountsDebugApiPreflight')}
                        </span>
                      )}
                    </span>
                    <span className="flex w-full items-center gap-1.5">
                      <StatusChip code={item.statusCode} />
                      {isBannedAttempt(item) ? (
                        <ShieldAlert size={12} style={{ color: 'var(--studio-status-error, #B91C1C)' }} />
                      ) : item.truncated || (item.error && !item.error.startsWith('HTTP ')) ? (
                        <TriangleAlert size={11} style={{ color: 'var(--studio-status-warning, #92400E)' }} />
                      ) : null}
                      <span className="ml-auto font-mono text-[10px]" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
                        {item.durationMs} ms
                      </span>
                    </span>
                  </button>
                </li>
              );
            })}
          </ol>
        ) : (
          <p className="px-2 py-8 text-center text-[11px]" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
            {t('accountsDebugApiIdle')}
          </p>
        )}
      </div>
    </section>
  );
};
