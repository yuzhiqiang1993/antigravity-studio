import React, { useEffect, useState } from 'react';
import { RotateCcw } from 'lucide-react';
import { formatHex, parseHexColor } from '../../../../theme/colorMath';

interface ColorSeedInputProps {
  label: string;
  hint?: string;
  value?: string;
  fallbackHex: string;
  allowAlpha?: boolean;
  onChange: (nextHex: string | undefined) => void;
}

function AlphaSliderRow({
  label,
  alphaPct,
  onChange,
}: {
  label: string;
  alphaPct: number;
  onChange: (pct: number) => void;
}) {
  return (
    <div className="flex items-center gap-2 pl-9">
      <span className="text-[10px] text-[var(--studio-text-muted)]">α</span>
      <input
        type="range"
        min={5}
        max={100}
        step={1}
        value={alphaPct}
        aria-label={`${label} alpha`}
        onChange={(e) => onChange(Number(e.target.value))}
        className="h-1 flex-1 cursor-pointer accent-[var(--md-sys-color-primary)]"
      />
      <span className="w-8 text-right font-mono text-[10px] tabular-nums text-[var(--studio-text-muted)]">
        {alphaPct}%
      </span>
    </div>
  );
}

/**
 * 轻量原生取色器 + Hex 文本 + 可选 8 位 Alpha 透明度滑块（零第三方依赖，支持 macOS 系统吸管）。
 */
export const ColorSeedInput: React.FC<ColorSeedInputProps> = ({
  label,
  hint,
  value,
  fallbackHex,
  allowAlpha = false,
  onChange,
}) => {
  const effectiveHex = value || fallbackHex;
  const parsed = parseHexColor(effectiveHex) ?? parseHexColor(fallbackHex) ?? { r: 30, g: 41, b: 59, a: 1 };
  const rgb6 = formatHex({ ...parsed, a: 1 }, false);
  const alphaPct = Math.round(parsed.a * 100);

  const [textDraft, setTextDraft] = useState(value ?? '');
  useEffect(() => {
    setTextDraft(value ?? '');
  }, [value]);

  const handlePickerChange = (nextRgb6: string) => {
    const rgb = parseHexColor(nextRgb6);
    if (!rgb) return;
    onChange(allowAlpha && parsed.a < 0.999 ? formatHex({ ...rgb, a: parsed.a }, true) : nextRgb6.toLowerCase());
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
    const check = parseHexColor(trimmed);
    if (check && (allowAlpha || trimmed.length !== 9)) onChange(trimmed.toLowerCase());
  };

  return (
    <div className="space-y-1.5 rounded-xl border border-[var(--md-sys-color-outline-variant)]/60 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_24%,transparent)] px-2.5 py-2">
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2.5">
          <label
            className="relative h-7 w-7 shrink-0 cursor-pointer overflow-hidden rounded-lg border border-[var(--md-sys-color-outline-variant)] shadow-2xs"
            style={{ backgroundImage: 'repeating-conic-gradient(rgba(128,128,128,0.22) 0% 25%, transparent 0% 50%)', backgroundSize: '8px 8px' }}
          >
            <span className="absolute inset-0" style={{ backgroundColor: effectiveHex }} />
            <input type="color" value={rgb6} aria-label={label} onChange={(e) => handlePickerChange(e.target.value)} className="absolute inset-0 h-full w-full cursor-pointer opacity-0" />
          </label>
          <div className="min-w-0">
            <div className="truncate text-[12px] font-medium text-[var(--studio-text-primary)]">{label}</div>
            {hint && <div className="truncate text-[11px] text-[var(--studio-text-muted)]">{hint}</div>}
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-1">
          <input
            type="text"
            value={textDraft}
            placeholder={fallbackHex}
            onChange={(e) => handleTextChange(e.target.value)}
            onBlur={() => setTextDraft(value ?? '')}
            spellCheck={false}
            className="w-[88px] rounded-lg border border-[var(--md-sys-color-outline-variant)]/80 bg-[var(--md-sys-color-surface)] px-2 py-1 font-mono text-[11px] text-[var(--studio-text-primary)] outline-none focus:border-[var(--md-sys-color-primary)]"
          />
          {value && (
            <button type="button" onClick={() => onChange(undefined)} title="Reset" className="inline-flex h-6 w-6 cursor-pointer items-center justify-center rounded-md text-[var(--studio-text-muted)] transition-colors hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)]">
              <RotateCcw size={11} />
            </button>
          )}
        </div>
      </div>

      {allowAlpha && <AlphaSliderRow label={label} alphaPct={alphaPct} onChange={handleAlphaChange} />}
    </div>
  );
};
