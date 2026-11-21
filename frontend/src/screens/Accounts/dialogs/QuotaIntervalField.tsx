export interface IntervalPreset {
  label: string;
  seconds: number;
  desc: string;
}

const formatIntervalDisplay = (seconds: number, presets: IntervalPreset[]) => {
  const matched = presets.find((p) => p.seconds === seconds);
  if (matched) return matched.label;
  if (seconds >= 3600 && seconds % 3600 === 0) return `${seconds / 3600} 小时`;
  if (seconds >= 60 && seconds % 60 === 0) return `${seconds / 60} 分钟`;
  return `${seconds} 秒`;
};

interface QuotaIntervalFieldProps {
  title: string;
  description: string;
  seconds: number;
  presets: IntervalPreset[];
  onChange: (seconds: number) => void;
  className?: string;
}

export function QuotaIntervalField({ title, description, seconds, presets, onChange, className = 'space-y-2' }: QuotaIntervalFieldProps) {
  return <div className={className}>
    <div className="flex items-center justify-between">
      <span className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
        {title}
      </span>
      <span className="text-[11px] font-mono text-[var(--studio-text-accent)] font-semibold">
        {formatIntervalDisplay(seconds, presets)}
      </span>
    </div>
    <p className="text-[11px] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
      {description}
    </p>
    <div className="grid grid-cols-5 gap-1.5 pt-1">
      {presets.map((p) => {
        const isSel = p.seconds === seconds;
        return (
          <button
            key={p.seconds}
            type="button"
            onClick={() => onChange(p.seconds)}
            className={`flex flex-col items-center justify-center py-2 px-1 rounded-xl border text-xs transition-all cursor-pointer ${isSel
              ? 'bg-[var(--md-sys-color-primary-container)] border-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary-container)] font-semibold shadow-xs'
              : 'border-[var(--md-sys-color-outline-variant,rgba(148,163,184,0.3))] hover:bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]'}`}
          >
            <span>{p.label}</span>
            <span
              className={`text-[10px] mt-0.5 ${isSel
                ? 'text-[var(--md-sys-color-on-primary-container)] opacity-90'
                : 'text-[var(--studio-text-muted,#4B5B70)]'}`}
            >
              {p.desc}
            </span>
          </button>
        );
      })}
    </div>
  </div>;
}
