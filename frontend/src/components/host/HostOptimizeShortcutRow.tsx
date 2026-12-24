import React, { useEffect, useState } from 'react';
import { Keyboard, RotateCcw, X } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import {
  DISABLED_OPTIMIZE_SHORTCUT,
  captureOptimizeShortcutFromEvent,
  formatOptimizeShortcutTokens,
  hasSoftConflictOptimizeShortcut,
  normalizeOptimizeShortcut,
} from '../../domain/host/optimizeShortcut';

type ShortcutErrorReason = 'needModifier' | 'unsupportedKey' | 'reservedKey';

function resolveShortcutErrorText(
  reason: ShortcutErrorReason | null,
  s: ReturnType<typeof useTranslation>['s'],
): string {
  if (reason === 'needModifier') return s.composerHudOptimizeShortcutErrNeedModifier;
  if (reason === 'unsupportedKey') return s.composerHudOptimizeShortcutErrUnsupported;
  if (reason === 'reservedKey') return s.composerHudOptimizeShortcutErrReserved;
  return '';
}

function ShortcutKeycaps({ tokens, disabledText }: { tokens: readonly string[]; disabledText: string }) {
  if (tokens.length === 0) {
    return <span className="text-[11.5px] font-medium text-[var(--studio-text-muted)]">{disabledText}</span>;
  }
  return (
    <span className="inline-flex items-center gap-1">
      {tokens.map((tok, idx) => (
        <kbd
          key={`${tok}-${idx}`}
          className="inline-flex min-w-[20px] items-center justify-center rounded-md border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-1.5 py-0.5 font-mono text-[11px] font-semibold leading-none text-[var(--studio-text-primary)] shadow-[0_1px_0_rgba(0,0,0,0.06)]"
        >
          {tok}
        </kbd>
      ))}
    </span>
  );
}

function useShortcutKeyCapture(
  recording: boolean,
  disabled: boolean,
  onRecordingChange: (recording: boolean) => void,
  onChange: (nextShortcut: string) => void,
  onError: (reason: ShortcutErrorReason | null) => void,
) {
  useEffect(() => {
    if (disabled && recording) onRecordingChange(false);
  }, [disabled, recording, onRecordingChange]);

  useEffect(() => {
    if (!recording) return;
    const onKeyDown = (ev: KeyboardEvent) => {
      const outcome = captureOptimizeShortcutFromEvent(ev);
      if (outcome.status === 'ignore') return;
      ev.preventDefault();
      ev.stopPropagation();
      if (outcome.status === 'cancel') {
        onError(null);
        onRecordingChange(false);
        return;
      }
      if (outcome.status === 'disable') {
        onError(null);
        onChange(DISABLED_OPTIMIZE_SHORTCUT);
        onRecordingChange(false);
        return;
      }
      if (outcome.status === 'error') {
        onError(outcome.reason);
        return;
      }
      onError(null);
      onChange(outcome.stored);
      onRecordingChange(false);
    };
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [recording, onChange, onRecordingChange, onError]);
}

function ShortcutActionControls({
  recording,
  disabled,
  isDisabled,
  isCustom,
  tokens,
  onToggleRecord,
  onBlurRecord,
  onDisable,
  onReset,
}: {
  recording: boolean;
  disabled: boolean;
  isDisabled: boolean;
  isCustom: boolean;
  tokens: readonly string[];
  onToggleRecord: () => void;
  onBlurRecord: () => void;
  onDisable: () => void;
  onReset: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex shrink-0 items-center gap-1.5">
      <button
        type="button"
        data-testid="optimize-shortcut-recorder"
        aria-pressed={recording}
        disabled={disabled}
        onClick={onToggleRecord}
        onBlur={onBlurRecord}
        className={clsx(
          'inline-flex h-7 min-w-[92px] cursor-pointer items-center justify-center rounded-lg border px-2.5 transition-colors disabled:cursor-not-allowed disabled:opacity-45',
          recording
            ? 'border-[var(--md-sys-color-primary)] bg-[var(--studio-badge-active-bg)] text-[11px] font-medium text-[var(--studio-badge-active-fg)] ring-2 ring-[var(--md-sys-color-primary)]/20'
            : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-container-high)]',
        )}
      >
        {recording ? (
          <span className="whitespace-nowrap">{s.composerHudOptimizeShortcutRecording}</span>
        ) : (
          <ShortcutKeycaps tokens={tokens} disabledText={s.composerHudOptimizeShortcutDisabled} />
        )}
      </button>

      {!isDisabled && (
        <button
          type="button"
          data-testid="optimize-shortcut-disable"
          title={s.composerHudOptimizeShortcutDisableBtn}
          disabled={disabled}
          onClick={onDisable}
          className="inline-flex h-7 cursor-pointer items-center gap-0.5 rounded-lg px-1.5 text-[11px] font-medium text-[var(--studio-text-muted)] transition-colors hover:bg-[var(--md-sys-color-surface-container-high)] hover:text-[var(--studio-text-primary)] disabled:opacity-45"
        >
          <X size={11.5} className="shrink-0" />
          <span>{s.composerHudOptimizeShortcutDisableBtn}</span>
        </button>
      )}

      {isCustom && (
        <button
          type="button"
          data-testid="optimize-shortcut-reset"
          title={s.composerHudOptimizeShortcutResetBtn}
          disabled={disabled}
          onClick={onReset}
          className="inline-flex h-7 cursor-pointer items-center gap-0.5 rounded-lg px-1.5 text-[11px] font-medium text-[var(--studio-text-accent)] transition-colors hover:bg-[var(--md-sys-color-surface-container-high)] disabled:opacity-45"
        >
          <RotateCcw size={11} className="shrink-0" />
          <span>{s.composerHudOptimizeShortcutResetBtn}</span>
        </button>
      )}
    </div>
  );
}

/** 提示词优化快捷键录入与复位行（支持跨平台键帽渲染、禁用与冲突提示）。 */
export const HostOptimizeShortcutRow: React.FC<{
  shortcut: string;
  disabled: boolean;
  recording: boolean;
  onRecordingChange: (recording: boolean) => void;
  onChange: (nextShortcut: string) => void;
}> = ({ shortcut, disabled, recording, onRecordingChange, onChange }) => {
  const { s } = useTranslation();
  const [errorReason, setErrorReason] = useState<ShortcutErrorReason | null>(null);
  const normalized = normalizeOptimizeShortcut(shortcut);
  const isDisabled = normalized === DISABLED_OPTIMIZE_SHORTCUT;
  const isCustom = normalized !== '';
  const tokens = formatOptimizeShortcutTokens(normalized);
  const softConflict = !isDisabled && hasSoftConflictOptimizeShortcut(normalized);

  useShortcutKeyCapture(recording, disabled, onRecordingChange, onChange, setErrorReason);
  const errorText = resolveShortcutErrorText(errorReason, s);

  return (
    <section
      data-testid="optimize-shortcut-section"
      className="flex flex-col gap-1.5 border-t border-[var(--md-sys-color-outline-variant)]/55 pt-3.5"
    >
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)]/55 px-3.5 py-2.5">
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-1.5">
            <Keyboard size={13} className="shrink-0 text-[var(--studio-text-secondary)]" />
            <span className="text-[12.5px] font-semibold text-[var(--studio-text-primary)]">
              {s.composerHudOptimizeShortcutLabel}
            </span>
          </div>
          <p className="mt-0.5 text-[11px] leading-snug text-[var(--studio-text-muted)]">
            {s.composerHudOptimizeShortcutDesc}
          </p>
        </div>

        <ShortcutActionControls
          recording={recording}
          disabled={disabled}
          isDisabled={isDisabled}
          isCustom={isCustom}
          tokens={tokens}
          onToggleRecord={() => {
            setErrorReason(null);
            onRecordingChange(!recording);
          }}
          onBlurRecord={() => {
            if (recording) onRecordingChange(false);
          }}
          onDisable={() => {
            setErrorReason(null);
            onRecordingChange(false);
            onChange(DISABLED_OPTIMIZE_SHORTCUT);
          }}
          onReset={() => {
            setErrorReason(null);
            onRecordingChange(false);
            onChange('');
          }}
        />
      </div>

      {errorText && (
        <p data-testid="optimize-shortcut-error" className="px-1 text-[11px] leading-snug text-[var(--md-sys-color-error)]">
          {errorText}
        </p>
      )}
      {!errorText && softConflict && (
        <p data-testid="optimize-shortcut-warning" className="px-1 text-[11px] leading-snug text-[var(--studio-text-muted)]">
          {s.composerHudOptimizeShortcutWarnConflict}
        </p>
      )}
    </section>
  );
};
