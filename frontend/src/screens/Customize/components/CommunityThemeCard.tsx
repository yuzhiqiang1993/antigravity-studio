import React, { useEffect, useState } from 'react';
import { Check, ExternalLink, SlidersHorizontal } from 'lucide-react';
import type { CommunityThemeItem } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { parseHexColor, relativeLuminance } from '../../../theme/colorMath';

interface CommunityThemeCardProps {
  item: CommunityThemeItem;
  busyKey: string | null;
  onPreview: (item: CommunityThemeItem) => void;
  onInstall: (item: CommunityThemeItem) => void;
  onOpenExternal: (url: string) => void;
}

function isLightHex(hex: string): boolean {
  const rgba = parseHexColor(hex);
  return rgba ? relativeLuminance(rgba) > 0.45 : false;
}

function formatByteSize(bytes?: number): string {
  if (!bytes || bytes <= 0) return '';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function CommunityCoverFooter({
  title,
  id,
  fg,
  swatches,
  lightCover,
}: {
  title: string;
  id: string;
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
          {id}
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

function CommunityArtworkCover({ item }: { item: CommunityThemeItem }) {
  const { s } = useTranslation();
  const [imgStage, setImgStage] = useState<'primary' | 'fallback' | 'none'>(item.cover_url ? 'primary' : 'none');

  useEffect(() => {
    setImgStage(item.cover_url ? 'primary' : item.cover_fallback_url ? 'fallback' : 'none');
  }, [item.cover_url, item.cover_fallback_url]);

  const coverVariant =
    item.variants.find(
      (v) => item.cover_background && v.preview.background.toLowerCase() === item.cover_background.toLowerCase(),
    ) ??
    item.variants.find((v) => v.mode === 'light') ??
    item.variants[0];
  const preview = coverVariant?.preview;
  const bg = item.cover_background || preview?.background || '#0d111a';
  const primary = preview?.primary || '#38bdf8';
  const fg = preview?.foreground || '#f8fafc';
  const surface = preview?.surface || '#151b29';
  const lightCover = coverVariant ? coverVariant.mode === 'light' : isLightHex(bg);
  const modeLabel =
    item.has_dark && item.has_light
      ? s.hostThemeModeDual
      : item.has_light
        ? s.hostThemeModeLight
        : s.hostThemeModeDark;
  const activeSrc = imgStage === 'primary' ? item.cover_url : imgStage === 'fallback' ? item.cover_fallback_url : '';

  const handleImgError = () => {
    if (imgStage === 'primary' && item.cover_fallback_url && item.cover_fallback_url !== item.cover_url) {
      setImgStage('fallback');
      return;
    }
    setImgStage('none');
  };

  return (
    <div
      className="relative h-[140px] w-full overflow-hidden border-b border-[var(--md-sys-color-outline-variant)]/55"
      style={{ backgroundColor: bg }}
    >
      {activeSrc ? (
        <img
          src={activeSrc}
          alt=""
          loading="lazy"
          draggable={false}
          onError={handleImgError}
          className="h-full w-full object-cover object-center transition-transform duration-500 ease-out group-hover:scale-[1.03]"
          style={{ imageRendering: item.cover_rendering === 'pixelated' ? 'pixelated' : 'auto' }}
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

      <div className="absolute top-2.5 right-3 flex items-center gap-1.5">
        {item.installed_in_app && (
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

      <CommunityCoverFooter
        title={item.display_name || item.id}
        id={item.id}
        fg={fg}
        swatches={[bg, surface, primary, fg]}
        lightCover={lightCover}
      />
    </div>
  );
}

/**
 * 社区主题广场卡片：支持远程封面懒加载+双源容灾、按需预览编辑与一键校验安装。
 */
export const CommunityThemeCard: React.FC<CommunityThemeCardProps> = ({
  item,
  busyKey,
  onPreview,
  onInstall,
  onOpenExternal,
}) => {
  const { s } = useTranslation();
  const openKey = `community-open:${item.id}`;
  const installKey = `community-install:${item.id}`;
  const sizeLabel = formatByteSize(item.size_bytes);
  const linkTarget = item.homepage || item.repository;

  return (
    <article className="group flex flex-col overflow-hidden rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] shadow-2xs transition-[border-color,box-shadow] duration-200 hover:border-[var(--md-sys-color-outline)] hover:shadow-sm">
      <div
        role="button"
        tabIndex={0}
        onClick={() => onPreview(item)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            onPreview(item);
          }
        }}
        className="cursor-pointer outline-none"
      >
        <CommunityArtworkCover item={item} />
      </div>

      <div className="flex flex-1 flex-col justify-between gap-2.5 px-3.5 py-2.5">
        {item.description && (
          <p className="line-clamp-2 text-[12px] leading-relaxed text-[var(--studio-text-secondary)]">
            {item.description}
          </p>
        )}

        <div className="flex items-center justify-between gap-2 pt-0.5">
          <div className="flex min-w-0 items-center gap-1.5 text-[11px] text-[var(--studio-text-muted)]">
            {item.author_name && (
              <span className="truncate font-medium text-[var(--studio-text-secondary)]">{item.author_name}</span>
            )}
            {item.author_name && sizeLabel && <span aria-hidden="true">·</span>}
            {sizeLabel && <span className="shrink-0 font-mono">{sizeLabel}</span>}
            {linkTarget && (
              <StudioIconButton
                size="xs"
                icon={<ExternalLink size={12} />}
                tooltip={s.hostThemeCommunityOpenHomepage}
                onClick={() => onOpenExternal(linkTarget)}
              />
            )}
          </div>

          <div className="flex shrink-0 items-center gap-1.5">
            <StudioButton
              size="xs"
              variant="outlined"
              loading={busyKey === openKey}
              disabled={Boolean(busyKey) && busyKey !== openKey}
              icon={<SlidersHorizontal size={12} />}
              onClick={() => onPreview(item)}
            >
              {s.hostThemePreviewBtn}
            </StudioButton>
            <StudioButton
              size="xs"
              variant={item.installed_in_app ? 'tonal' : 'primary'}
              loading={busyKey === installKey}
              disabled={Boolean(busyKey) && busyKey !== installKey}
              onClick={() => onInstall(item)}
            >
              {item.installed_in_app ? s.hostThemeReinstallBtn : s.hostThemeInstallBtn}
            </StudioButton>
          </div>
        </div>
      </div>
    </article>
  );
};
