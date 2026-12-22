import { useEffect, useRef, useState } from 'react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import { normalizePetStageThresholds } from '../../domain/host/cdpLogic';

/** 将用户配置收口为两个升序节点（对应三形态：初阶 → 二阶 → 三阶）。 */
export function resolveStagePair(raw?: readonly number[] | null): [number, number] | null {
  const norm = normalizePetStageThresholds(raw);
  if (!norm || norm.length === 0) return null;
  if (norm.length === 1) {
    const first = Math.min(98, norm[0]);
    return [first, Math.min(99, Math.max(first + 1, Math.round((first + 100) / 2)))];
  }
  return [norm[0], norm[1]];
}

export function updateStagePairAt(
  pair: readonly [number, number],
  index: 0 | 1,
  raw: number,
): [number, number] {
  const val = Math.round(raw);
  if (index === 0) {
    return [Math.max(1, Math.min(pair[1] - 1, val)), pair[1]];
  }
  return [pair[0], Math.max(pair[0] + 1, Math.min(99, val))];
}

export function DualStageSlider({
  pair,
  disabled,
  onChange,
  onCommit,
}: {
  pair: [number, number];
  disabled: boolean;
  onChange: (next: [number, number]) => void;
  onCommit: (next: [number, number]) => void;
}) {
  const { s } = useTranslation();
  const trackRef = useRef<HTMLDivElement>(null);
  const draggingRef = useRef<0 | 1 | null>(null);
  const latestRef = useRef<[number, number]>(pair);
  latestRef.current = pair;

  const [p1, p2] = pair;
  const pctFromX = (x: number) => {
    const rect = trackRef.current?.getBoundingClientRect();
    return rect && rect.width > 0 ? Math.max(1, Math.min(99, Math.round(((x - rect.left) / rect.width) * 100))) : 50;
  };
  const segments = [
    { label: s.composerHudPetStage1Label, range: `0–${p1}%`, width: p1, tint: 18 },
    { label: s.composerHudPetStage2Label, range: `${p1}–${p2}%`, width: p2 - p1, tint: 46 },
    { label: s.composerHudPetStage3Label, range: `${p2}–100%`, width: 100 - p2, tint: 84 },
  ] as const;

  return (
    <div className="space-y-1.5">
      <div
        ref={trackRef}
        className="relative flex h-6 w-full items-center select-none"
        onPointerMove={(e) => {
          const idx = draggingRef.current;
          if (idx === null || disabled) return;
          const next = updateStagePairAt(latestRef.current, idx, pctFromX(e.clientX));
          latestRef.current = next;
          onChange(next);
        }}
        onPointerUp={(e) => {
          if (draggingRef.current === null) return;
          draggingRef.current = null;
          if (e.currentTarget.hasPointerCapture?.(e.pointerId)) e.currentTarget.releasePointerCapture(e.pointerId);
          onCommit(latestRef.current);
        }}
        onPointerCancel={() => { draggingRef.current = null; }}
      >
        <div className="flex h-2.5 w-full overflow-hidden rounded-full bg-[var(--md-sys-color-surface-container-highest)]">
          {segments.map((seg, idx) => (
            <div
              key={seg.label}
              style={{
                width: `${Math.max(0, seg.width)}%`,
                backgroundColor: `color-mix(in srgb, var(--md-sys-color-primary) ${seg.tint}%, transparent)`,
              }}
              className={clsx('h-full transition-[width] duration-75', idx > 0 && 'border-l border-[var(--md-sys-color-surface)]')}
              title={`${seg.label} (${seg.range})`}
            />
          ))}
        </div>

        {([[0, p1, s.composerHudPetStage2Label], [1, p2, s.composerHudPetStage3Label]] as const).map(([idx, value, label]) => (
          <button
            key={idx}
            type="button"
            disabled={disabled}
            aria-label={`${label} ${value}%`}
            title={`${label} · ${value}%`}
            style={{ left: `${value}%` }}
            onPointerDown={(e) => {
              if (disabled) return;
              e.preventDefault();
              draggingRef.current = idx;
              trackRef.current?.setPointerCapture?.(e.pointerId);
            }}
            onKeyDown={(e) => {
              const delta = e.key === 'ArrowLeft' ? -1 : e.key === 'ArrowRight' ? 1 : 0;
              if (!delta || disabled) return;
              e.preventDefault();
              const next = updateStagePairAt(pair, idx, value + delta);
              onChange(next);
              onCommit(next);
            }}
            className="absolute top-1/2 z-10 h-4 w-4 -translate-x-1/2 -translate-y-1/2 cursor-ew-resize rounded-full border-2 border-[var(--md-sys-color-primary)] bg-white shadow-sm transition-transform hover:scale-115 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--md-sys-color-primary)] active:scale-125 disabled:cursor-not-allowed disabled:opacity-45"
          />
        ))}
      </div>

      <div className="grid grid-cols-3 gap-1 text-[10.5px] tabular-nums text-[var(--studio-text-muted)]">
        <span>{s.composerHudPetStage1Label} · 0–{p1}%</span>
        <span className="text-center">{s.composerHudPetStage2Label} · {p1}–{p2}%</span>
        <span className="text-right">{s.composerHudPetStage3Label} · {p2}–100%</span>
      </div>
    </div>
  );
}

export function StageNumberInput({
  label,
  value,
  disabled,
  onCommit,
}: {
  label: string;
  value: number;
  disabled: boolean;
  onCommit: (next: number) => void;
}) {
  const [text, setText] = useState(String(value));
  useEffect(() => {
    setText(String(value));
  }, [value]);

  const commit = () => {
    const parsed = Number(text.trim());
    if (!Number.isFinite(parsed)) {
      setText(String(value));
      return;
    }
    onCommit(parsed);
  };

  return (
    <label className="flex items-center justify-between gap-2 rounded-lg bg-[var(--md-sys-color-surface-container-low)] px-2.5 py-1.5 text-[11.5px] shadow-[inset_0_0_0_1px_color-mix(in_srgb,var(--md-sys-color-outline-variant)_55%,transparent)]">
      <span className="font-medium text-[var(--studio-text-secondary)]">{label}</span>
      <span className="inline-flex items-center gap-1">
        <input
          type="number"
          min={1}
          max={99}
          value={text}
          disabled={disabled}
          aria-label={label}
          onChange={(e) => setText(e.target.value)}
          onBlur={commit}
          onKeyDown={(e) => {
            if (e.key === 'Enter') e.currentTarget.blur();
          }}
          className="w-11 rounded bg-[var(--md-sys-color-surface)] px-1 py-0.5 text-center font-mono text-[11.5px] font-semibold tabular-nums text-[var(--studio-text-primary)] outline-none focus:ring-1 focus:ring-[var(--md-sys-color-primary)] disabled:opacity-50"
        />
        <span className="font-mono text-[11px] text-[var(--studio-text-muted)]">%</span>
      </span>
    </label>
  );
}
