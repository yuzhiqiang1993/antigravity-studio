import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from '../../../../i18n';
import { createPortal } from 'react-dom';
import { Check, Copy, Pipette, RotateCcw } from 'lucide-react';
import { formatHex, parseHexColor } from '../../../../theme/colorMath';
import {
  buildToneRamp,
  clamp01,
  CURATED_SWATCHES,
  hsvaToRgba,
  hueToHex,
  rgbaToHsva,
  type HSVA,
} from '../lib/colorPickerMath';

interface EyeDropperCtor {
  new (): { open: () => Promise<{ sRGBHex: string }> };
}

interface StudioColorPickerPopoverProps {
  anchorEl: HTMLElement | null;
  hex: string;
  initialHex: string;
  allowAlpha: boolean;
  onChange: (nextHex: string, recordUndo?: boolean) => void;
  onClose: () => void;
}

const POPOVER_W = 264;
const CHECKER_BG = 'repeating-conic-gradient(rgba(128,128,128,0.22) 0% 25%, transparent 0% 50%)';

function computePopoverPosition(anchor: HTMLElement, allowAlpha: boolean): { left: number; top: number } {
  const rect = anchor.getBoundingClientRect();
  const estH = allowAlpha ? 336 : 306;
  const pad = 12;
  const vw = window.innerWidth;
  const vh = window.innerHeight;

  let left = rect.left - POPOVER_W - 12;
  let top = rect.top - 24;
  if (left < pad) {
    left = Math.min(vw - POPOVER_W - pad, Math.max(pad, rect.left));
    top = rect.bottom + 8;
    if (top + estH > vh - pad) top = Math.max(pad, rect.top - estH - 8);
  } else {
    top = Math.min(vh - estH - pad, Math.max(pad, top));
  }
  return { left, top };
}

function usePopoverLifecycle(
  anchorEl: HTMLElement | null,
  panelRef: React.RefObject<HTMLDivElement | null>,
  allowAlpha: boolean,
  onClose: () => void,
) {
  const [pos, setPos] = useState<{ left: number; top: number } | null>(null);

  useLayoutEffect(() => {
    if (!anchorEl) return;
    const sync = () => setPos(computePopoverPosition(anchorEl, allowAlpha));
    sync();
    window.addEventListener('resize', sync);
    window.addEventListener('scroll', sync, true);
    return () => {
      window.removeEventListener('resize', sync);
      window.removeEventListener('scroll', sync, true);
    };
  }, [allowAlpha, anchorEl]);

  useEffect(() => {
    const onPointerDown = (e: MouseEvent) => {
      const target = e.target as Node | null;
      if (!target || panelRef.current?.contains(target) || anchorEl?.contains(target)) return;
      onClose();
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.stopPropagation();
        onClose();
      }
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown, true);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown, true);
    };
  }, [anchorEl, onClose, panelRef]);

  return pos;
}

function SaturationCanvas({
  hsva,
  onPickSV,
}: {
  hsva: HSVA;
  onPickSV: (s: number, v: number, recordUndo: boolean) => void;
}) {
  const { s } = useTranslation();
  const boxRef = useRef<HTMLDivElement>(null);

  const pickAt = (e: React.PointerEvent<HTMLDivElement>, recordUndo: boolean) => {
    const rect = boxRef.current?.getBoundingClientRect();
    if (!rect || rect.width <= 0 || rect.height <= 0) return;
    const s = clamp01((e.clientX - rect.left) / rect.width);
    const v = 1 - clamp01((e.clientY - rect.top) / rect.height);
    onPickSV(s, v, recordUndo);
  };

  return (
    <div
      ref={boxRef}
      role="slider"
      aria-label={s.themeColorSaturationBrightness}
      aria-valuenow={Math.round(hsva.s * 100)}
      tabIndex={0}
      onPointerDown={(e) => {
        e.currentTarget.setPointerCapture(e.pointerId);
        pickAt(e, true);
      }}
      onPointerMove={(e) => {
        if (e.buttons === 1) pickAt(e, false);
      }}
      className="relative h-[148px] w-full cursor-crosshair touch-none overflow-hidden rounded-xl border border-black/15 select-none dark:border-white/15"
      style={{ backgroundColor: hueToHex(hsva.h) }}
    >
      <div className="pointer-events-none absolute inset-0 bg-gradient-to-r from-white to-transparent" />
      <div className="pointer-events-none absolute inset-0 bg-gradient-to-t from-black to-transparent" />
      <span
        className="pointer-events-none absolute h-4 w-4 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-white shadow-[0_0_0_1px_rgba(0,0,0,0.45),0_2px_6px_rgba(0,0,0,0.35)]"
        style={{
          left: `${hsva.s * 100}%`,
          top: `${(1 - hsva.v) * 100}%`,
          backgroundColor: formatHex(hsvaToRgba({ ...hsva, a: 1 }), false),
        }}
      />
    </div>
  );
}

function HorizontalGradientTrack({
  label,
  ratio,
  background,
  thumbColor,
  checker = false,
  onPickRatio,
}: {
  label: string;
  ratio: number;
  background: string;
  thumbColor: string;
  checker?: boolean;
  onPickRatio: (ratio: number, recordUndo: boolean) => void;
}) {
  const trackRef = useRef<HTMLDivElement>(null);
  const pickAt = (e: React.PointerEvent<HTMLDivElement>, recordUndo: boolean) => {
    const rect = trackRef.current?.getBoundingClientRect();
    if (!rect || rect.width <= 0) return;
    onPickRatio(clamp01((e.clientX - rect.left) / rect.width), recordUndo);
  };

  return (
    <div
      ref={trackRef}
      role="slider"
      aria-label={label}
      aria-valuenow={Math.round(ratio * 100)}
      tabIndex={0}
      onPointerDown={(e) => {
        e.currentTarget.setPointerCapture(e.pointerId);
        pickAt(e, true);
      }}
      onPointerMove={(e) => {
        if (e.buttons === 1) pickAt(e, false);
      }}
      className="relative h-3.5 w-full cursor-pointer touch-none rounded-full border border-black/15 select-none dark:border-white/15"
      style={checker ? { backgroundImage: CHECKER_BG, backgroundSize: '8px 8px' } : undefined}
    >
      <div className="pointer-events-none absolute inset-0 rounded-full" style={{ background }} />
      <span
        className="pointer-events-none absolute top-1/2 h-4 w-4 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-white shadow-[0_0_0_1px_rgba(0,0,0,0.38),0_1px_4px_rgba(0,0,0,0.3)]"
        style={{ left: `${ratio * 100}%`, backgroundColor: thumbColor }}
      />
    </div>
  );
}

function getEyeDropperCtor(): EyeDropperCtor | undefined {
  return typeof window !== 'undefined' ? (window as unknown as { EyeDropper?: EyeDropperCtor }).EyeDropper : undefined;
}

async function pickWithEyeDropper(ctor: EyeDropperCtor, onApply: (hex: string) => void): Promise<void> {
  try {
    const res = await new ctor().open();
    if (res?.sRGBHex) onApply(res.sRGBHex.toLowerCase());
  } catch {
    // 用户取消吸管取色
  }
}

function PickerHeaderRow({
  hex,
  initialHex,
  allowAlpha,
  onApplyHex,
}: {
  hex: string;
  initialHex: string;
  allowAlpha: boolean;
  onApplyHex: (next: string, recordUndo?: boolean) => void;
}) {
  const [draft, setDraft] = useState(hex);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    setDraft(hex);
  }, [hex]);

  const eyeDropperCtor = getEyeDropperCtor();
  const iconBtnCls =
    'inline-flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-lg border border-[var(--md-sys-color-outline-variant)]/80 text-[var(--studio-text-muted)] transition-colors hover:text-[var(--studio-text-primary)]';

  const handleCopy = () => {
    void navigator.clipboard?.writeText(hex).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1200);
    });
  };

  const handleInputChange = (raw: string) => {
    setDraft(raw);
    const cleaned = raw.trim().startsWith('#') ? raw.trim() : `#${raw.trim()}`;
    const parsed = parseHexColor(cleaned);
    if (parsed && (allowAlpha || cleaned.length !== 9)) onApplyHex(cleaned.toLowerCase(), true);
  };

  return (
    <div className="flex items-center gap-2">
      <div
        className="flex h-7 w-11 shrink-0 overflow-hidden rounded-lg border border-[var(--md-sys-color-outline-variant)]"
        style={{ backgroundImage: CHECKER_BG, backgroundSize: '8px 8px' }}
      >
        <button
          type="button"
          title={initialHex}
          onClick={() => onApplyHex(initialHex, true)}
          className="h-full w-1/2 cursor-pointer transition-opacity hover:opacity-85"
          style={{ backgroundColor: initialHex }}
        />
        <span className="h-full w-1/2" style={{ backgroundColor: hex }} />
      </div>

      <input
        type="text"
        value={draft}
        onChange={(e) => handleInputChange(e.target.value)}
        onBlur={() => setDraft(hex)}
        spellCheck={false}
        className="h-7 min-w-0 flex-1 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] px-2 font-mono text-[11.5px] text-[var(--studio-text-primary)] outline-none focus:border-[var(--md-sys-color-primary)]"
      />

      {hex.toLowerCase() !== initialHex.toLowerCase() && (
        <button type="button" onClick={() => onApplyHex(initialHex, true)} title={initialHex} className={iconBtnCls}>
          <RotateCcw size={12} />
        </button>
      )}
      <button type="button" onClick={handleCopy} title={hex} className={iconBtnCls}>
        {copied ? <Check size={12} className="text-emerald-500" /> : <Copy size={12} />}
      </button>
      {eyeDropperCtor && (
        <button type="button" onClick={() => void pickWithEyeDropper(eyeDropperCtor, (c) => onApplyHex(c, true))} className={iconBtnCls}>
          <Pipette size={12} />
        </button>
      )}
    </div>
  );
}

function PickerSwatchesFooter({
  hsva,
  onPickSwatch,
}: {
  hsva: HSVA;
  onPickSwatch: (hex: string) => void;
}) {
  const toneRamp = buildToneRamp(hsva);
  return (
    <div className="space-y-1.5 border-t border-[var(--md-sys-color-outline-variant)]/55 pt-2">
      <div className="grid grid-cols-7 gap-1">
        {toneRamp.map((tone, idx) => (
          <button
            key={`tone-${idx}`}
            type="button"
            title={tone}
            onClick={() => onPickSwatch(tone)}
            className="h-5 w-full cursor-pointer rounded-md border border-black/15 transition-transform hover:scale-105 dark:border-white/15"
            style={{ backgroundColor: tone }}
          />
        ))}
      </div>

      <div className="grid grid-cols-12 gap-1">
        {CURATED_SWATCHES.map((swatch) => (
          <button
            key={swatch}
            type="button"
            title={swatch}
            onClick={() => onPickSwatch(swatch)}
            className="h-4 w-full cursor-pointer rounded-full border border-black/15 transition-transform hover:scale-110 dark:border-white/15"
            style={{ backgroundColor: swatch }}
          />
        ))}
      </div>
    </div>
  );
}

/**
 * 自研连续 2D HSV 调色板浮层：取代 macOS 原生格子取色框，支持连续拖拽实时同步、色相/透明滑轨与明暗阶梯快捷点选。
 */
export const StudioColorPickerPopover: React.FC<StudioColorPickerPopoverProps> = ({
  anchorEl,
  hex,
  initialHex,
  allowAlpha,
  onChange,
  onClose,
}) => {
  const { s } = useTranslation();
  const panelRef = useRef<HTMLDivElement>(null);
  const lastHueRef = useRef(210);
  const pos = usePopoverLifecycle(anchorEl, panelRef, allowAlpha, onClose);

  const parsedRgba = useMemo(
    () => parseHexColor(hex) ?? parseHexColor(initialHex) ?? { r: 2, g: 132, b: 199, a: 1 },
    [hex, initialHex],
  );
  const [hsva, setHsva] = useState<HSVA>(() => rgbaToHsva(parsedRgba, lastHueRef.current));

  useEffect(() => {
    const next = rgbaToHsva(parsedRgba, lastHueRef.current);
    if (next.s > 0.01 && next.v > 0.01) lastHueRef.current = next.h;
    setHsva(next);
  }, [parsedRgba]);

  const emitHsva = useCallback(
    (next: HSVA, recordUndo: boolean) => {
      lastHueRef.current = next.h;
      setHsva(next);
      const rgba = hsvaToRgba(next);
      onChange(formatHex(rgba, allowAlpha && rgba.a < 0.999), recordUndo);
    },
    [allowAlpha, onChange],
  );

  const applySwatch = useCallback(
    (swatchHex: string) => {
      const rgb = parseHexColor(swatchHex);
      if (!rgb) return;
      const a = allowAlpha ? hsva.a : 1;
      onChange(formatHex({ ...rgb, a }, allowAlpha && a < 0.999), true);
    },
    [allowAlpha, hsva.a, onChange],
  );

  if (!anchorEl || !pos) return null;

  const opaqueHex = formatHex(hsvaToRgba({ ...hsva, a: 1 }), false);
  const portalRoot = document.getElementById('studio-dialog-root') ?? document.body;

  return createPortal(
    <div
      ref={panelRef}
      style={{ left: pos.left, top: pos.top, width: POPOVER_W }}
      className="fixed z-[120] space-y-2.5 rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] p-3 shadow-[0_14px_38px_rgba(0,0,0,0.22)] select-none"
    >
      <SaturationCanvas hsva={hsva} onPickSV={(s, v, rec) => emitHsva({ ...hsva, s, v }, rec)} />

      <div className="space-y-2">
        <HorizontalGradientTrack
          label={s.themeColorHue}
          ratio={hsva.h / 360}
          background="linear-gradient(90deg, #ff0000 0%, #ffff00 17%, #00ff00 33%, #00ffff 50%, #0000ff 67%, #ff00ff 83%, #ff0000 100%)"
          thumbColor={hueToHex(hsva.h)}
          onPickRatio={(r, rec) => emitHsva({ ...hsva, h: r * 360 }, rec)}
        />

        {allowAlpha && (
          <HorizontalGradientTrack
            label={s.themeColorOpacity}
            ratio={hsva.a}
            checker
            background={`linear-gradient(90deg, transparent 0%, ${opaqueHex} 100%)`}
            thumbColor={hex}
            onPickRatio={(r, rec) => emitHsva({ ...hsva, a: Math.max(0.05, r) }, rec)}
          />
        )}
      </div>

      <PickerHeaderRow hex={hex} initialHex={initialHex} allowAlpha={allowAlpha} onApplyHex={onChange} />
      <PickerSwatchesFooter hsva={hsva} onPickSwatch={applySwatch} />
    </div>,
    portalRoot,
  );
};
