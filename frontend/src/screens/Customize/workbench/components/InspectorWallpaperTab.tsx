import React, { useState } from 'react';
import { ImagePlus, Trash2 } from 'lucide-react';
import type { EditableThemeVariant } from '../../../../types/ipc';
import { useTranslation } from '../../../../i18n';
import { StudioButton } from '../../../../components/ui/StudioButton';
import { StudioSegmented } from '../../../../components/ui/StudioSegmented';
import { StudioSlider } from '../../../../components/ui/StudioSlider';
import type { WallpaperSlotKey } from '../lib/draftUtils';
import type { ThemeWorkbenchController } from '../hooks/useThemeWorkbench';
import { ImageBackdropStudio } from './ImageBackdropStudio';
import { WallpaperSurface } from './WallpaperSurface';

function ActiveSlotPreviewCard({
  src,
  previewUrl,
  opacityPct,
  rendering,
  onOpacityChange,
  onRenderingChange,
}: {
  src: string;
  previewUrl: string;
  opacityPct: number;
  rendering: 'auto' | 'pixelated';
  onOpacityChange: (pct: number) => void;
  onRenderingChange: (mode: 'auto' | 'pixelated') => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="space-y-2.5 rounded-xl border border-[var(--md-sys-color-outline-variant)]/70 p-2.5">
      <div className="relative h-20 overflow-hidden rounded-lg border border-[var(--md-sys-color-outline-variant)]/60">
        <WallpaperSurface
          src={previewUrl}
          opacity={opacityPct / 100}
          rendering={rendering}
          objectFit="cover"
          className="h-full w-full"
        />
        <span className="absolute right-1.5 bottom-1 rounded bg-black/60 px-1.5 py-0.5 font-mono text-[10px] text-white">
          {src}
        </span>
      </div>

      <div className="space-y-1">
        <div className="flex items-center justify-between text-[11.5px]">
          <span className="text-[var(--studio-text-secondary)]">{s.themeWorkbenchWallpaperOpacity}</span>
          <span className="font-mono font-semibold tabular-nums text-[var(--studio-text-primary)]">{opacityPct}%</span>
        </div>
        <StudioSlider
          min={5}
          max={100}
          step={1}
          value={opacityPct}
          ariaLabel={s.themeWorkbenchWallpaperOpacity}
          formatValue={(v) => `${v}%`}
          onChange={onOpacityChange}
        />
      </div>

      <div className="flex items-center justify-between gap-2">
        <span className="text-[11.5px] text-[var(--studio-text-secondary)]">{s.themeWorkbenchWallpaperRendering}</span>
        <StudioSegmented<'auto' | 'pixelated'>
          size="sm"
          value={rendering}
          onChange={onRenderingChange}
          options={[
            { value: 'auto', label: s.themeWorkbenchRenderSmooth },
            { value: 'pixelated', label: s.themeWorkbenchRenderPixel },
          ]}
        />
      </div>
    </div>
  );
}

/** 严格对应 Antigravity App 官方 3 个壁纸槽位：home / chat / chatColumn。 */
export const InspectorWallpaperTab: React.FC<{
  variant: EditableThemeVariant;
  wallpaperUrls: Record<string, string>;
  controller: ThemeWorkbenchController;
}> = ({ variant, wallpaperUrls, controller }) => {
  const { s } = useTranslation();
  const [slot, setSlot] = useState<WallpaperSlotKey>('home');

  const spec = variant.wallpapers[slot];
  const previewUrl = spec?.src ? wallpaperUrls[spec.src] : undefined;
  const opacityPct = Math.round((spec?.opacity && spec.opacity > 0 ? spec.opacity : 0.85) * 100);
  const rendering = (spec?.rendering === 'pixelated' ? 'pixelated' : 'auto') as 'auto' | 'pixelated';

  const slotHint =
    slot === 'home'
      ? s.themeWorkbenchSlotHomeHint
      : slot === 'chat'
        ? s.themeWorkbenchSlotChatHint
        : s.themeWorkbenchSlotColumnHint;

  const updateSlotSpec = (patch: Partial<{ opacity: number; rendering: string }>) => {
    if (!spec?.src) return;
    controller.updateActiveVariant((prev) => ({
      ...prev,
      wallpapers: { ...prev.wallpapers, [slot]: { ...spec, ...patch } },
    }));
  };

  return (
    <div className="space-y-4">
      <div className="space-y-2.5">
        <StudioSegmented<WallpaperSlotKey>
          size="sm"
          value={slot}
          onChange={setSlot}
          options={[
            { value: 'home', label: 'home' },
            { value: 'chat', label: 'chat' },
            { value: 'chatColumn', label: 'chatColumn' },
          ]}
        />

        <p className="text-[11.5px] leading-relaxed text-[var(--studio-text-muted)]">{slotHint}</p>

        <div className="flex items-center gap-2">
          <StudioButton
            size="sm"
            variant="outlined"
            loading={controller.busyKey === `pick-wp:${slot}`}
            icon={<ImagePlus size={13} />}
            onClick={() => void controller.pickWallpaperForSlot(slot)}
          >
            {s.themeWorkbenchPickWallpaper}
          </StudioButton>
          {spec?.src && (
            <StudioButton
              size="sm"
              variant="text"
              icon={<Trash2 size={13} />}
              onClick={() =>
                controller.updateActiveVariant((prev) => ({
                  ...prev,
                  wallpapers: { ...prev.wallpapers, [slot]: undefined },
                }))
              }
            >
              {s.themeWorkbenchClearWallpaper}
            </StudioButton>
          )}
        </div>

        {previewUrl && spec?.src && (
          <ActiveSlotPreviewCard
            src={spec.src}
            previewUrl={previewUrl}
            opacityPct={opacityPct}
            rendering={rendering}
            onOpacityChange={(v) => updateSlotSpec({ opacity: v / 100 })}
            onRenderingChange={(v) => updateSlotSpec({ rendering: v })}
          />
        )}
      </div>

      <ImageBackdropStudio slot={slot} variant={variant} controller={controller} />
    </div>
  );
};
