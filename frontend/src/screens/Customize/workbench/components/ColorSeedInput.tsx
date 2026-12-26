import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from '../../../../i18n';
import { clsx } from 'clsx';
import { RotateCcw } from 'lucide-react';
import { formatHex, parseHexColor } from '../../../../theme/colorMath';
import { StudioColorPickerPopover } from './StudioColorPickerPopover';

interface ColorSeedInputProps {
  label: string;
  hint?: string;
  value?: string;
  fallbackHex: string;
  allowAlpha?: boolean;
  onChange: (nextHex: string | undefined, recordUndo?: boolean) => void;
}

const CHECKER_BG = 'repeating-conic-gradient(rgba(128,128,128,0.22) 0% 25%, transparent 0% 50%)';

function AlphaSliderRow({
  label,
  alphaPct,
  onChange,
}: {
  label: string;
  alphaPct: number;
  onChange: (pct: number) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex items-center gap-2 pl-9">
      <span className="text-[10px] text-[var(--studio-text-muted)]">α</span>
      <input
        type="range"
        min={5}
        max={100}
        step={1}
        value={alphaPct}
        aria-label={t('themeColorOpacityLabel', { label })}
        onChange={(e) => onChange(Number(e.target.value))}
        className="h-1 flex-1 cursor-pointer accent-[var(--md-sys-color-primary)]"
      />
      <span className="w-8 text-right font-mono text-[10px] tabular-nums text-[var(--studio-text-muted)]">
        {alphaPct}%
      </span>
    </div>
  );
}

function HexTextControls({
  textDraft,
  fallbackHex,
  hasValue,
  onTextChange,
  onBlur,
  onReset,
}: {
  textDraft: string;
  fallbackHex: string;
  hasValue: boolean;
  onTextChange: (raw: string) => void;
  onBlur: () => void;
  onReset: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex shrink-0 items-center gap-1">
      <input
        type="text"
        value={textDraft}
        placeholder={fallbackHex}
        onChange={(e) => onTextChange(e.target.value)}
        onBlur={onBlur}
        spellCheck={false}
        className="w-[88px] rounded-lg border border-[var(--md-sys-color-outline-variant)]/80 bg-[var(--md-sys-color-surface)] px-2 py-1 font-mono text-[11px] text-[var(--studio-text-primary)] outline-none focus:border-[var(--md-sys-color-primary)]"
      />
      {hasValue && (
        <button
          type="button"
          onClick={onReset}
          title={s.commonReset}
          className="inline-flex h-6 w-6 cursor-pointer items-center justify-center rounded-md text-[var(--studio-text-muted)] transition-colors hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)]"
        >
          <RotateCcw size={11} />
        </button>
      )}
    </div>
  );
}

/**
 * 颜色种子输入控件：点击色块弹出连续 2D HSV 自定义色板（实时同步舞台预览），支持 Hex 快输与透明通道滑块。
 */
export const ColorSeedInput: React.FC<ColorSeedInputProps> = ({
  label,
  hint,
  value,
  fallbackHex,
  allowAlpha = false,
  onChange,
}) => {
  const swatchRef = useRef<HTMLButtonElement>(null);
  const effectiveHex = value || fallbackHex;
  const parsed = parseHexColor(effectiveHex) ?? parseHexColor(fallbackHex) ?? { r: 30, g: 41, b: 59, a: 1 };
  const alphaPct = Math.round(parsed.a * 100);

  const [pickerOpen, setPickerOpen] = useState(false);
  const [openInitialHex, setOpenInitialHex] = useState(effectiveHex);
  const [textDraft, setTextDraft] = useState(value ?? '');

  useEffect(() => {
    setTextDraft(value ?? '');
  }, [value]);

  const handleTogglePicker = () => {
    if (!pickerOpen) setOpenInitialHex(effectiveHex);
    setPickerOpen((prev) => !prev);
  };

  const handleAlphaChange = (nextPct: number) => {
    const a = Math.max(0.05, Math.min(1, nextPct / 100));
    onChange(formatHex({ ...parsed, a }, a < 0.999));
  };

  const handleTextChange = (raw: string) => {
    setTextDraft(raw);
    const trimmed = raw.trim();
    if (trimmed === '') {
      onChange(undefined);
      return;
    }
    const normalized = trimmed.startsWith('#') ? trimmed : `#${trimmed}`;
    const check = parseHexColor(normalized);
    if (check && (allowAlpha || normalized.length !== 9)) onChange(normalized.toLowerCase());
  };

  return (
    <div
      className={clsx(
        'space-y-1.5 rounded-xl border px-2.5 py-2 transition-colors',
        pickerOpen
          ? 'border-[var(--md-sys-color-primary)] bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_18%,transparent)]'
          : 'border-[var(--md-sys-color-outline-variant)]/60 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_24%,transparent)]',
      )}
    >
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2.5">
          <button
            ref={swatchRef}
            type="button"
            aria-label={label}
            aria-expanded={pickerOpen}
            onClick={handleTogglePicker}
            className={clsx(
              'relative h-7 w-7 shrink-0 cursor-pointer overflow-hidden rounded-lg border shadow-2xs transition-transform hover:scale-105',
              pickerOpen ? 'border-[var(--md-sys-color-primary)] ring-2 ring-[var(--md-sys-color-primary)]/30' : 'border-[var(--md-sys-color-outline-variant)]',
            )}
            style={{ backgroundImage: CHECKER_BG, backgroundSize: '8px 8px' }}
          >
            <span className="absolute inset-0" style={{ backgroundColor: effectiveHex }} />
          </button>
          <div className="min-w-0">
            <div className="truncate text-[12px] font-medium text-[var(--studio-text-primary)]">{label}</div>
            {hint && <div className="truncate text-[11px] text-[var(--studio-text-muted)]">{hint}</div>}
          </div>
        </div>

        <HexTextControls
          textDraft={textDraft}
          fallbackHex={fallbackHex}
          hasValue={Boolean(value)}
          onTextChange={handleTextChange}
          onBlur={() => setTextDraft(value ?? '')}
          onReset={() => onChange(undefined)}
        />
      </div>

      {allowAlpha && <AlphaSliderRow label={label} alphaPct={alphaPct} onChange={handleAlphaChange} />}

      {pickerOpen && (
        <StudioColorPickerPopover
          anchorEl={swatchRef.current}
          hex={effectiveHex}
          initialHex={openInitialHex}
          allowAlpha={allowAlpha}
          onChange={(nextHex, recordUndo) => onChange(nextHex, recordUndo)}
          onClose={() => setPickerOpen(false)}
        />
      )}
    </div>
  );
};
