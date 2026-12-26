import React, { useEffect, useMemo, useRef, useState } from 'react';
import { clsx } from 'clsx';
import { Layers, Moon, Palette, RotateCcw, Sun, Upload, X } from 'lucide-react';
import type { EditableThemeVariant } from '../../../../types/ipc';
import { useTranslation } from '../../../../i18n';
import { StudioButton } from '../../../../components/ui/StudioButton';
import { StudioSlider } from '../../../../components/ui/StudioSlider';
import { notify } from '../../../../stores/useNotificationStore';
import type { WallpaperSlotKey } from '../lib/draftUtils';
import {
  DEFAULT_IMAGE_SETTINGS,
  extractThemePaletteFromImage,
  loadRawImageFile,
  renderProcessedWallpaper,
  type ImageProcessSettings,
  type LoadedRawImage,
} from '../lib/imageProcessor';
import type { ThemeWorkbenchController } from '../hooks/useThemeWorkbench';

function formatKB(bytes: number): string {
  if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${Math.max(1, Math.round(bytes / 1024))} KB`;
}

function ImageAdjustSliders({
  settings,
  onChange,
}: {
  settings: ImageProcessSettings;
  onChange: (patch: Partial<ImageProcessSettings>) => void;
}) {
  const { s } = useTranslation();
  const rows: {
    label: string;
    value: number;
    min: number;
    max: number;
    step: number;
    fmt: (v: number) => string;
    onUpdate: (v: number) => void;
  }[] = [
    { label: s.themeImgFocusY, value: settings.focusY, min: 0, max: 100, step: 1, fmt: (v) => `${v}%`, onUpdate: (v) => onChange({ focusY: v }) },
    { label: s.themeImgFocusX, value: settings.focusX, min: 0, max: 100, step: 1, fmt: (v) => `${v}%`, onUpdate: (v) => onChange({ focusX: v }) },
    { label: s.themeImgZoom, value: Math.round(settings.zoom * 100), min: 100, max: 170, step: 2, fmt: (v) => `${v}%`, onUpdate: (v) => onChange({ zoom: v / 100 }) },
    { label: s.themeImgBlur, value: settings.blurPx, min: 0, max: 16, step: 1, fmt: (v) => `${v}px`, onUpdate: (v) => onChange({ blurPx: v }) },
    { label: s.themeImgWash, value: settings.washOpacity, min: 0, max: 70, step: 1, fmt: (v) => `${v}%`, onUpdate: (v) => onChange({ washOpacity: v }) },
  ];

  return (
    <div className="space-y-2">
      {rows.map((row) => (
        <div key={row.label} className="space-y-0.5">
          <div className="flex items-center justify-between text-[11px]">
            <span className="text-[var(--studio-text-secondary)]">{row.label}</span>
            <span className="font-mono font-semibold tabular-nums text-[var(--studio-text-primary)]">{row.fmt(row.value)}</span>
          </div>
          <StudioSlider min={row.min} max={row.max} step={row.step} value={row.value} ariaLabel={row.label} formatValue={row.fmt} onChange={row.onUpdate} />
        </div>
      ))}
    </div>
  );
}

function RawImageDropzone({
  dragging,
  onPickClick,
  onDropFile,
  onDragChange,
}: {
  dragging: boolean;
  onPickClick: () => void;
  onDropFile: (file: File) => void;
  onDragChange: (active: boolean) => void;
}) {
  const { s } = useTranslation();
  return (
    <div
      role="button"
      tabIndex={0}
      onClick={onPickClick}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          onPickClick();
        }
      }}
      onDragOver={(e) => {
        e.preventDefault();
        onDragChange(true);
      }}
      onDragLeave={() => onDragChange(false)}
      onDrop={(e) => {
        e.preventDefault();
        onDragChange(false);
        const file = e.dataTransfer.files?.[0];
        if (file) onDropFile(file);
      }}
      className={clsx(
        'flex cursor-pointer flex-col items-center justify-center gap-1.5 rounded-xl border border-dashed px-3 py-4 text-center transition-colors',
        dragging
          ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary-container)]/35'
          : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] hover:border-[var(--md-sys-color-primary)]/70',
      )}
    >
      <Upload size={16} className="text-[var(--studio-text-accent)]" />
      <div className="text-[12px] font-medium text-[var(--studio-text-primary)]">{s.themeImgDropTitle}</div>
      <div className="text-[11px] leading-relaxed text-[var(--studio-text-muted)]">{s.themeImgDropHint}</div>
    </div>
  );
}

function LoadedImageEditorCard({
  loaded,
  previewUrl,
  settings,
  slot,
  onSettingsChange,
  onExtractPalette,
  onApplySlot,
  onApplyBoth,
}: {
  loaded: LoadedRawImage;
  previewUrl: string | null;
  settings: ImageProcessSettings;
  slot: WallpaperSlotKey;
  onSettingsChange: (patch: Partial<ImageProcessSettings>) => void;
  onExtractPalette: (mode: 'light' | 'dark') => void;
  onApplySlot: () => void;
  onApplyBoth: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="space-y-3 rounded-xl border border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)]/55 p-2.5">
      {previewUrl && (
        <div className="relative h-[106px] overflow-hidden rounded-lg border border-[var(--md-sys-color-outline-variant)]/60">
          <img src={previewUrl} alt="" draggable={false} className="h-full w-full object-cover" />
          <div className="absolute right-1.5 bottom-1 left-1.5 flex items-center justify-between gap-1 text-[10px]">
            <span className="truncate rounded bg-black/58 px-1.5 py-0.5 text-white/95 backdrop-blur-xs">{loaded.name}</span>
            <span className="shrink-0 rounded bg-black/58 px-1.5 py-0.5 font-mono text-white/95 backdrop-blur-xs">
              {loaded.width}×{loaded.height} · {formatKB(loaded.originalBytes)}
            </span>
          </div>
        </div>
      )}

      <ImageAdjustSliders settings={settings} onChange={onSettingsChange} />

      <div className="grid grid-cols-2 gap-1.5 pt-0.5">
        <StudioButton size="xs" variant="outlined" icon={<Sun size={11} />} onClick={() => onExtractPalette('light')}>
          {s.themeImgExtractLight}
        </StudioButton>
        <StudioButton size="xs" variant="outlined" icon={<Moon size={11} />} onClick={() => onExtractPalette('dark')}>
          {s.themeImgExtractDark}
        </StudioButton>
      </div>

      <div className="flex flex-col gap-1.5">
        <StudioButton size="xs" variant="primary" onClick={onApplySlot}>
          {s.themeImgApplySlot} ({slot})
        </StudioButton>
        <StudioButton size="xs" variant="tonal" icon={<Layers size={11} />} onClick={onApplyBoth}>
          {s.themeImgApplyBoth}
        </StudioButton>
      </div>
    </div>
  );
}

function useImageBackdropState(
  slot: WallpaperSlotKey,
  variant: EditableThemeVariant,
  controller: ThemeWorkbenchController,
) {
  const { s, language } = useTranslation();
  const [loaded, setLoaded] = useState<LoadedRawImage | null>(null);
  const [settings, setSettings] = useState<ImageProcessSettings>(() => ({
    ...DEFAULT_IMAGE_SETTINGS,
    washHex: variant.seeds.background || '#faf5f2',
  }));

  useEffect(() => {
    const bg = variant.seeds.background || (variant.mode === 'light' ? '#faf5f2' : '#0f141e');
    setSettings((prev) => (prev.washHex === bg ? prev : { ...prev, washHex: bg }));
  }, [variant.mode, variant.seeds.background]);

  const previewUrl = useMemo(() => {
    if (!loaded) return null;
    try {
      return renderProcessedWallpaper(loaded.element, settings, 640, 360, language).dataUrl;
    } catch {
      return null;
    }
  }, [loaded, settings, language]);

  const handleFile = async (file: File) => {
    try {
      const img = await loadRawImageFile(file, language);
      setLoaded(img);
      setSettings({
        ...DEFAULT_IMAGE_SETTINGS,
        blurPx: slot === 'chat' ? 8 : 0,
        washOpacity: slot === 'chat' ? 38 : 10,
        washHex: variant.seeds.background || '#faf5f2',
      });
    } catch (err) {
      notify.error(err instanceof Error ? err.message : String(err));
    }
  };

  const applyToCurrentSlot = () => {
    if (!loaded) return;
    try {
      controller.applyProcessedWallpaperToSlot(slot, renderProcessedWallpaper(loaded.element, settings, 1600, 900, language), loaded.name);
      notify.success(s.themeImgAppliedSlot);
    } catch (err) {
      notify.error(err instanceof Error ? err.message : String(err));
    }
  };

  const applyHomeAndSoftChat = () => {
    if (!loaded) return;
    try {
      const homeOut = renderProcessedWallpaper(loaded.element, settings, 1600, 900, language);
      const chatOut = renderProcessedWallpaper(
        loaded.element,
        { ...settings, blurPx: Math.max(settings.blurPx, 10), washOpacity: Math.max(settings.washOpacity, 44) },
        1440,
        810,
        language,
      );
      controller.applyProcessedHomeAndChat(homeOut, chatOut, loaded.name);
      notify.success(s.themeImgAppliedBoth);
    } catch (err) {
      notify.error(err instanceof Error ? err.message : String(err));
    }
  };

  const extractPalette = (targetMode: 'light' | 'dark') => {
    if (!loaded) return;
    const palette = extractThemePaletteFromImage(loaded.element, targetMode);
    controller.applyExtractedPalette(targetMode, palette.seeds, palette.syntax);
    setSettings((prev) => ({ ...prev, washHex: palette.seeds.background || prev.washHex }));
    notify.success(targetMode === 'light' ? s.themeImgExtractedLight : s.themeImgExtractedDark);
  };

  const resetSettings = () => setSettings((prev) => ({ ...DEFAULT_IMAGE_SETTINGS, washHex: prev.washHex }));

  return {
    loaded,
    setLoaded,
    settings,
    setSettings,
    previewUrl,
    handleFile,
    applyToCurrentSlot,
    applyHomeAndSoftChat,
    extractPalette,
    resetSettings,
  };
}

/**
 * 原生图片处理工坊：支持自由载入本地任意高清图片，进行焦点裁切、柔焦、氛围雾化与压缩，并支持一键从图片提取浅色/暗色协调配色。
 */
export const ImageBackdropStudio: React.FC<{
  slot: WallpaperSlotKey;
  variant: EditableThemeVariant;
  controller: ThemeWorkbenchController;
}> = ({ slot, variant, controller }) => {
  const { s } = useTranslation();
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [dragging, setDragging] = useState(false);
  const state = useImageBackdropState(slot, variant, controller);

  return (
    <div className="space-y-3 border-t border-[var(--md-sys-color-outline-variant)]/60 pt-3.5">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-[11px] font-semibold text-[var(--studio-text-muted)] uppercase">
          <Palette size={11} className="text-[var(--studio-text-accent)]" />
          <span>{s.themeImgStudioTitle}</span>
        </div>
        {state.loaded && (
          <div className="flex items-center gap-1">
            <button
              type="button"
              onClick={state.resetSettings}
              className="inline-flex cursor-pointer items-center gap-0.5 text-[11px] text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)]"
            >
              <RotateCcw size={10} />
              <span>{s.themeImgReset}</span>
            </button>
            <button
              type="button"
              onClick={() => state.setLoaded(null)}
              className="ml-1 inline-flex cursor-pointer items-center text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)]"
              aria-label={s.commonClear}
            >
              <X size={12} />
            </button>
          </div>
        )}
      </div>

      <input
        ref={fileInputRef}
        type="file"
        accept="image/png,image/jpeg,image/webp,image/svg+xml"
        className="hidden"
        onChange={(e) => {
          const f = e.target.files?.[0];
          if (f) void state.handleFile(f);
          e.target.value = '';
        }}
      />

      {!state.loaded ? (
        <RawImageDropzone
          dragging={dragging}
          onPickClick={() => fileInputRef.current?.click()}
          onDropFile={(f) => void state.handleFile(f)}
          onDragChange={setDragging}
        />
      ) : (
        <LoadedImageEditorCard
          loaded={state.loaded}
          previewUrl={state.previewUrl}
          settings={state.settings}
          slot={slot}
          onSettingsChange={(patch) => state.setSettings((prev) => ({ ...prev, ...patch }))}
          onExtractPalette={state.extractPalette}
          onApplySlot={state.applyToCurrentSlot}
          onApplyBoth={state.applyHomeAndSoftChat}
        />
      )}
    </div>
  );
};
