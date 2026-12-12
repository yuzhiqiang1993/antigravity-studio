import { formatQuotaInterval } from '../../../domain/quota/refreshInterval';
import type { I18nDictionary } from '../../../i18n';

const INTERVALS = [
  { seconds: 30, active: 'quotaRefreshActiveDesc30s', background: 'quotaRefreshBgDesc30s' },
  { seconds: 60, active: 'quotaRefreshActiveDesc1m', background: 'quotaRefreshBgDesc1m' },
  { seconds: 300, active: 'quotaRefreshActiveDesc5m', background: 'quotaRefreshBgDesc5m' },
  { seconds: 900, active: 'quotaRefreshActiveDesc15m', background: 'quotaRefreshBgDesc15m' },
  { seconds: 1800, active: 'quotaRefreshActiveDesc30m', background: 'quotaRefreshBgDesc30m' },
] as const;

interface QuotaIntervalFieldProps {
  s: I18nDictionary;
  kind: 'active' | 'background';
  seconds: number;
  onChange: (seconds: number) => void;
  className?: string;
}

export function QuotaIntervalField({ s, kind, seconds, onChange, className = 'space-y-2' }: QuotaIntervalFieldProps) {
  return <div className={className}>
    <div className="flex items-center justify-between">
      <span className="text-xs font-semibold text-[var(--studio-text-primary)] dark:text-[var(--studio-text-primary)]">
        {kind === 'active' ? s.quotaRefreshActiveTitle : s.quotaRefreshBackgroundTitle}
      </span>
      <span className="text-[11px] font-mono text-[var(--studio-text-accent)] font-semibold">
        {formatQuotaInterval(seconds, s)}
      </span>
    </div>
    <p className="text-[11px] text-[var(--studio-text-secondary)] dark:text-[var(--studio-text-secondary)]">
      {kind === 'active' ? s.quotaRefreshActiveSectionDesc : s.quotaRefreshBackgroundSectionDesc}
    </p>
    <div className="grid grid-cols-5 gap-1.5 pt-1">
      {INTERVALS.map((p) => {
        const isSel = p.seconds === seconds;
        return (
          <button
            key={p.seconds}
            type="button"
            onClick={() => onChange(p.seconds)}
            className={`flex flex-col items-center justify-center py-2 px-1 rounded-xl border text-xs transition-all cursor-pointer ${isSel
              ? 'bg-[var(--md-sys-color-primary-container)] border-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary-container)] font-semibold shadow-xs'
              : 'border-[var(--md-sys-color-outline-variant,rgba(148,163,184,0.3))] hover:bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-secondary)] dark:text-[var(--studio-text-secondary)]'}`}
          >
            <span>{formatQuotaInterval(p.seconds, s)}</span>
            <span
              className={`text-[10px] mt-0.5 ${isSel
                ? 'text-[var(--md-sys-color-on-primary-container)] opacity-90'
                : 'text-[var(--studio-text-muted)]'}`}
            >
              {s[p[kind]]}
            </span>
          </button>
        );
      })}
    </div>
  </div>;
}
