import React from 'react';
import { Feather, Power } from 'lucide-react';
import { StudioSwitch } from '../components/ui/StudioSwitch';
import type { TrayCopy } from './trayTokens';

export const TrayAmbientGlow: React.FC<{ roundedClass?: string }> = ({
  roundedClass = 'rounded-[18px]',
}) => (
  <div
    aria-hidden="true"
    className={`pointer-events-none absolute inset-0 ${roundedClass}`}
    style={{
      backgroundImage:
        'radial-gradient(120% 48% at 50% -8%, color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent), transparent 72%)',
    }}
  />
);

export interface TrayGatewayStatusPillProps {
  isOnline: boolean;
  proxyPort: number;
  inFlightCount: number;
  offlineLabel: string;
  title?: string;
}

export const TrayGatewayStatusPill: React.FC<TrayGatewayStatusPillProps> = ({
  isOnline,
  proxyPort,
  inFlightCount,
  offlineLabel,
  title,
}) => (
  <span
    title={title}
    className="inline-flex items-center gap-1.5 pl-2 pr-1.5 py-0.5 rounded-full text-[11px] font-medium tabular-nums select-none whitespace-nowrap shrink-0"
    style={{
      background: isOnline
        ? 'color-mix(in srgb, var(--md-sys-color-surface-variant) 64%, var(--md-sys-color-surface))'
        : 'color-mix(in srgb, var(--md-sys-color-error-container) 65%, transparent)',
      border: '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
    }}
  >
    <span
      className={`w-1.5 h-1.5 rounded-full shrink-0 ${
        isOnline && inFlightCount > 0 ? 'studio-dot-gentle' : ''
      }`}
      style={{
        backgroundColor: isOnline
          ? 'var(--studio-badge-success-dot, #065F46)'
          : 'var(--studio-badge-error-dot, #B91C1C)',
      }}
    />
    {isOnline ? (
      <>
        <span className="text-[var(--studio-text-secondary)] font-semibold tracking-tight tabular-nums">
          :{proxyPort}
        </span>
        {inFlightCount > 0 && (
          <span
            className="px-1.5 py-[0.5px] rounded-full text-[11px] font-bold leading-tight tabular-nums"
            style={{
              background: 'var(--studio-badge-active-bg)',
              color: 'var(--studio-badge-active-fg)',
            }}
          >
            {inFlightCount}
          </span>
        )}
      </>
    ) : (
      <span className="pr-0.5" style={{ color: 'var(--studio-text-error)' }}>
        {offlineLabel}
      </span>
    )}
  </span>
);

export interface TrayFooterBarProps {
  isDark: boolean;
  paddingClass?: string;
  lightweightMode: boolean;
  lightweightSaving: boolean;
  lightweightLabel: string;
  lightweightHint: string;
  onToggleLightweight: (nextEnabled: boolean) => void | Promise<void>;
  quitLabel: string;
  quitTitle?: string;
  onQuit: () => void;
  extraActions?: React.ReactNode;
}

export function trayFooterControls(
  core: {
    lightweightMode: boolean;
    lightweightSaving: boolean;
    handleToggleLightweight: (nextEnabled: boolean) => void | Promise<void>;
    handleQuitApp: () => void;
  },
  footer: TrayCopy['footer'],
): Pick<
  TrayFooterBarProps,
  | 'lightweightMode'
  | 'lightweightSaving'
  | 'lightweightLabel'
  | 'lightweightHint'
  | 'onToggleLightweight'
  | 'quitLabel'
  | 'onQuit'
> {
  return {
    lightweightMode: core.lightweightMode,
    lightweightSaving: core.lightweightSaving,
    lightweightLabel: footer.lightweightMode,
    lightweightHint: footer.lightweightHint,
    onToggleLightweight: core.handleToggleLightweight,
    quitLabel: footer.quit,
    onQuit: core.handleQuitApp,
  };
}

export const TrayFooterBar: React.FC<TrayFooterBarProps> = ({
  isDark,
  paddingClass = 'px-3.5',
  lightweightMode,
  lightweightSaving,
  lightweightLabel,
  lightweightHint,
  onToggleLightweight,
  quitLabel,
  quitTitle,
  onQuit,
  extraActions,
}) => (
  <footer
    className={`relative z-10 shrink-0 ${paddingClass} h-[40px] border-t flex items-center justify-between gap-2`}
    style={{
      background: isDark
        ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 65%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 22%, var(--md-sys-color-surface))',
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
    }}
  >
    <div className="flex items-center gap-2 min-w-0">
      <button
        type="button"
        title={lightweightHint}
        disabled={lightweightSaving}
        onClick={() => {
          void onToggleLightweight(!lightweightMode);
        }}
        className="inline-flex items-center gap-1.5 min-w-0 cursor-pointer disabled:cursor-not-allowed disabled:opacity-50"
      >
        <Feather
          size={12.5}
          strokeWidth={2}
          className="shrink-0 transition-colors"
          style={{
            color: lightweightMode ? 'var(--studio-text-accent)' : 'var(--studio-text-secondary)',
          }}
        />
        <span className="text-[11.5px] font-medium text-[var(--studio-text-primary)] whitespace-nowrap">
          {lightweightLabel}
        </span>
      </button>

      <StudioSwitch
        checked={lightweightMode}
        disabled={lightweightSaving}
        onChange={onToggleLightweight}
        size="sm"
      />
    </div>

    <div className="flex items-center gap-1 shrink-0">
      {extraActions}
      <button
        type="button"
        onClick={onQuit}
        title={quitTitle}
        className="inline-flex items-center gap-1 px-2 py-1 -mr-1.5 rounded-lg text-[11.5px] font-medium transition-colors cursor-pointer text-[var(--studio-text-secondary)] hover:text-[var(--md-sys-color-error)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-error)_10%,transparent)] whitespace-nowrap shrink-0"
      >
        <Power size={12.5} strokeWidth={1.9} />
        <span>{quitLabel}</span>
      </button>
    </div>
  </footer>
);

/** 托盘里的内联分段按钮，选中项使用表面底色和强调字色。 */
export function TrayInlineSegment<T extends string>({
  ariaLabel,
  options,
  value,
  onChange,
}: {
  ariaLabel: string;
  options: readonly { value: T; label: string }[];
  value: T;
  onChange: (value: T) => void;
}) {
  return (
    <div
      role="group"
      aria-label={ariaLabel}
      className="inline-flex items-center gap-0.5 p-0.5 rounded-lg shrink-0"
      style={{
        background:
          'color-mix(in srgb, var(--md-sys-color-surface-container-highest) 55%, transparent)',
        border:
          '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
      }}
    >
      {options.map((opt) => {
        const active = value === opt.value;
        return (
          <button
            key={opt.value}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(opt.value)}
            className={`px-1.5 py-0.5 rounded-[5px] text-[11px] font-medium tabular-nums transition-colors cursor-pointer whitespace-nowrap ${
              active
                ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-accent)] font-semibold shadow-2xs'
                : 'text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)]'
            }`}
          >
            {opt.label}
          </button>
        );
      })}
    </div>
  );
}
