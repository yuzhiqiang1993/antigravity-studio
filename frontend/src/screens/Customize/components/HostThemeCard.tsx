import React from 'react';
import { Check, Download, FolderOpen, SlidersHorizontal, Trash2 } from 'lucide-react';
import type { ThemePackSummary } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { parseHexColor, relativeLuminance } from '../../../theme/colorMath';

interface HostThemeCardProps {
  pack: ThemePackSummary;
  busyKey: string | null;
  onPreview: (pack: ThemePackSummary) => void;
  onInstallToHost: (pack: ThemePackSummary) => void;
  onExportArchive: (pack: ThemePackSummary) => void;
  onRevealDir: (dir: string) => void;
  onUninstall: (pack: ThemePackSummary) => void;
}

function isLightHex(hex: string): boolean {
  const rgba = parseHexColor(hex);
  return rgba ? relativeLuminance(rgba) > 0.45 : false;
}

function CoverFooterBar({
  title,
  packId,
  fg,
  swatches,
  lightCover,
}: {
  title: string;
  packId: string;
  fg: string;
  swatches: string[];
  lightCover: boolean;
}) {
  return (
    <div className="absolute right-4 bottom-3 left-4 flex items-end justify-between gap-3">
      <div className="min-w-0">
        <h3 className="truncate text-[15px] font-semibold tracking-tight" style={{ color: fg }}>
          {title}
        </h3>
        <div className="mt-0.5 truncate font-mono text-[10.5px] opacity-70" style={{ color: fg }}>
          {packId}
        </div>
      </div>
      <div
        className={
          lightCover
            ? 'flex shrink-0 items-center gap-1 rounded-full border border-black/10 bg-white/72 px-2 py-1 backdrop-blur-xs'
            : 'flex shrink-0 items-center gap-1 rounded-full bg-black/32 px-2 py-1 backdrop-blur-xs'
        }
      >
        {swatches.map((hex, i) => (
          <span
            key={i}
            className={
              lightCover
                ? 'h-2.5 w-2.5 rounded-full border border-black/15'
                : 'h-2.5 w-2.5 rounded-full border border-white/30'
            }
            style={{ backgroundColor: hex }}
          />
        ))}
      </div>
    </div>
  );
}

function ThemeArtworkCover({ pack }: { pack: ThemePackSummary }) {
  const { s } = useTranslation();
  const coverVariant =
    pack.themes.find((t) => pack.cover_background && t.preview.background.toLowerCase() === pack.cover_background.toLowerCase()) ??
    pack.themes.find((t) => t.mode === 'light') ??
    pack.themes[0];
  const preview = coverVariant?.preview;
  const bg = pack.cover_background || preview?.background || '#0d111a';
  const primary = preview?.primary || '#38bdf8';
  const fg = preview?.foreground || '#f8fafc';
  const surface = preview?.surface || '#151b29';
  const lightCover = coverVariant ? coverVariant.mode === 'light' : isLightHex(bg);

  const modeLabel =
    pack.has_dark && pack.has_light
      ? s.hostThemeModeDual
      : pack.has_light
        ? s.hostThemeModeLight
        : s.hostThemeModeDark;
  const swatches = [bg, surface, primary, fg];

  return (
    <div
      className="relative h-[140px] w-full overflow-hidden border-b border-[var(--md-sys-color-outline-variant)]/55"
      style={{ backgroundColor: bg }}
    >
      {pack.cover_data_url ? (
        <img
          src={pack.cover_data_url}
          alt=""
          draggable={false}
          className="h-full w-full object-cover object-center transition-transform duration-500 ease-out group-hover:scale-[1.03]"
          style={{ imageRendering: pack.cover_rendering === 'pixelated' ? 'pixelated' : 'auto' }}
        />
      ) : (
        <div
          className="h-full w-full"
          style={{
            backgroundImage: `radial-gradient(circle at 80% 18%, color-mix(in srgb, ${primary} 36%, transparent) 0%, transparent 56%), radial-gradient(circle at 20% 88%, color-mix(in srgb, ${surface} 75%, transparent) 0%, transparent 64%)`,
          }}
        />
      )}

      <div
        className="pointer-events-none absolute inset-0"
        style={{
          backgroundImage: `linear-gradient(180deg, transparent 0%, transparent 24%, color-mix(in srgb, ${bg} 28%, transparent) 54%, color-mix(in srgb, ${bg} 82%, transparent) 82%, ${bg} 100%)`,
        }}
      />

      {pack.source === 'preset' && (
        <div className="absolute top-2.5 left-3">
          <span className="inline-flex items-center rounded-full bg-[var(--md-sys-color-primary)]/90 px-2 py-0.5 text-[10.5px] font-semibold text-white shadow-2xs backdrop-blur-xs">
            {s.hostThemeBuiltinBadge}
          </span>
        </div>
      )}

      <div className="absolute top-2.5 right-3 flex items-center gap-1.5">
        {pack.installed_in_app && pack.source !== 'antigravity_plugin' && (
          <span className="inline-flex items-center gap-1 rounded-full bg-emerald-600/90 px-2 py-0.5 text-[10.5px] font-semibold text-white shadow-2xs backdrop-blur-xs">
            <Check size={10} />
            {s.hostThemeInstalledBadge}
          </span>
        )}
        <span
          className={
            lightCover
              ? 'rounded-full border border-black/10 bg-white/75 px-2.5 py-0.5 text-[10.5px] font-medium text-slate-800 backdrop-blur-xs'
              : 'rounded-full bg-black/50 px-2.5 py-0.5 text-[10.5px] font-medium text-white/95 backdrop-blur-xs'
          }
        >
          {modeLabel}
        </span>
      </div>

      <CoverFooterBar title={pack.display_name || pack.pack_id} packId={pack.pack_id} fg={fg} swatches={swatches} lightCover={lightCover} />
    </div>
  );
}

/**
 * 宿主主题画册卡片：直接呈现真实壁纸封面（轻量 WebP / 动态 SVG）与核心色板。
 */
export const HostThemeCard: React.FC<HostThemeCardProps> = ({
  pack,
  busyKey,
  onPreview,
  onInstallToHost,
  onExportArchive,
  onRevealDir,
  onUninstall,
}) => {
  const { s } = useTranslation();
  const isInstalledPlugin = pack.source === 'antigravity_plugin';
  const installKey = `install:${pack.source}:${pack.pack_id}`;
  const openKey = `open:${pack.source}:${pack.pack_id}`;

  return (
    <article className="group flex flex-col overflow-hidden rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] shadow-2xs transition-[border-color,box-shadow] duration-200 hover:border-[var(--md-sys-color-outline)] hover:shadow-sm">
      <div
        role="button"
        tabIndex={0}
        onClick={() => onPreview(pack)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            onPreview(pack);
          }
        }}
        className="cursor-pointer outline-none"
      >
        <ThemeArtworkCover pack={pack} />
      </div>

      <div className="flex flex-1 flex-col justify-between gap-2.5 px-3.5 py-2.5">
        {pack.description && (
          <p className="line-clamp-2 text-[12px] leading-relaxed text-[var(--studio-text-secondary)]">
            {pack.description}
          </p>
        )}

        <div className="flex items-center justify-between gap-2 pt-0.5">
          <div className="flex items-center gap-1">
            <StudioIconButton
              size="xs"
              icon={<Download size={13} />}
              tooltip={s.hostThemeExportArchive}
              disabled={Boolean(busyKey)}
              onClick={() => onExportArchive(pack)}
            />
            {Boolean(pack.directory) && (
              <StudioIconButton
                size="xs"
                icon={<FolderOpen size={13} />}
                tooltip={s.hostThemeRevealDir}
                onClick={() => onRevealDir(pack.directory)}
              />
            )}
            {pack.can_uninstall && (
              <StudioIconButton
                size="xs"
                icon={<Trash2 size={13} />}
                tooltip={s.hostThemeUninstall}
                disabled={Boolean(busyKey)}
                onClick={() => onUninstall(pack)}
              />
            )}
          </div>

          <div className="flex items-center gap-1.5">
            <StudioButton
              size="xs"
              variant="outlined"
              loading={busyKey === openKey}
              disabled={Boolean(busyKey) && busyKey !== openKey}
              icon={<SlidersHorizontal size={12} />}
              onClick={() => onPreview(pack)}
            >
              {s.hostThemePreviewBtn}
            </StudioButton>
            {!isInstalledPlugin && (
              <StudioButton
                size="xs"
                variant={pack.installed_in_app ? 'tonal' : 'primary'}
                loading={busyKey === installKey}
                disabled={Boolean(busyKey) && busyKey !== installKey}
                onClick={() => onInstallToHost(pack)}
              >
                {pack.installed_in_app ? s.hostThemeReinstallBtn : s.hostThemeInstallBtn}
              </StudioButton>
            )}
          </div>
        </div>
      </div>
    </article>
  );
};
