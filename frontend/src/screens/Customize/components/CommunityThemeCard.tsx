import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { ArrowUpCircle, ArrowUpRight, Cat, Check, Download, SlidersHorizontal, Sparkles, Trash2 } from 'lucide-react';
import type { CommunityThemeItem } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { formatThemeUpdatedDate, isNewCommunityTheme } from '../../../domain/theme/gallery';
import { resolveLocalizedThemeText } from '../../../domain/theme/locale';
import { parseHexColor, relativeLuminance } from '../../../theme/colorMath';
import { formatCompactCount } from './AuthorAvatar';
import { ThemeAuthorRow } from './ThemeAuthorRow';
import { HostThemeApplyButton, type HostThemeApplyMode } from './HostThemeApplyButton';

interface CommunityThemeCardProps {
  item: CommunityThemeItem;
  busyKey: string | null;
  eager?: boolean;
  selectionMode?: boolean;
  selected?: boolean;
  onToggleSelect?: () => void;
  onPreview: (item: CommunityThemeItem) => void;
  onInstall: (item: CommunityThemeItem) => void;
  onActivate?: (item: CommunityThemeItem, mode: HostThemeApplyMode) => void;
  onUninstall?: (item: CommunityThemeItem) => void;
  onOpenExternal: (url: string) => void;
  onFilterByAuthor?: (authorId: string) => void;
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

function formatVersionBadge(version?: string): string {
  const clean = (version ?? '').trim().replace(/^v/i, '');
  return clean ? `v${clean}` : '';
}

function CommunityCoverFooter({
  title,
  id,
  version,
  updatedDate,
  themeUrl,
  fg,
  swatches,
  lightCover,
  onOpenExternal,
}: {
  title: string;
  id: string;
  version: string;
  updatedDate: string;
  themeUrl: string;
  fg: string;
  swatches: string[];
  lightCover: boolean;
  onOpenExternal: (url: string) => void;
}) {
  const { s, t } = useTranslation();
  const verLabel = formatVersionBadge(version);

  return (
    <div className="absolute right-4 bottom-3 left-4 flex items-end justify-between gap-3">
      <div className="min-w-0">
        <div className="flex items-center gap-1.5">
          <h3 className="truncate text-[15px] font-semibold tracking-tight" style={{ color: fg }}>
            {title}
          </h3>
          {verLabel && (
            <span
              className={
                lightCover
                  ? 'shrink-0 rounded-md border border-black/10 bg-white/65 px-1.5 py-0 font-mono text-[10px] leading-[16px] font-medium text-slate-700'
                  : 'shrink-0 rounded-md bg-black/35 px-1.5 py-0 font-mono text-[10px] leading-[16px] font-medium text-white/85'
              }
            >
              {verLabel}
            </span>
          )}
          {updatedDate && (
            <span
              title={t('hostThemeUpdatedAtTooltip', { date: updatedDate })}
              className="shrink-0 font-mono text-[10px] leading-[16px] opacity-70 tabular-nums"
              style={{ color: fg }}
            >
              {updatedDate}
            </span>
          )}
        </div>
        {themeUrl ? (
          <button
            type="button"
            title={s.hostThemeOpenThemeRepo}
            onClick={(e) => {
              e.stopPropagation();
              onOpenExternal(themeUrl);
            }}
            className="mt-0.5 inline-flex max-w-full cursor-pointer items-center gap-0.5 truncate font-mono text-[10.5px] opacity-75 transition-opacity hover:underline hover:opacity-100"
            style={{ color: fg }}
          >
            <span className="truncate">{id}</span>
            <ArrowUpRight size={10} className="shrink-0" />
          </button>
        ) : (
          <div className="mt-0.5 truncate font-mono text-[10.5px] opacity-70" style={{ color: fg }}>
            {id}
          </div>
        )}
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

function CommunityCoverBadges({
  item,
  lightCover,
  modeLabel,
  selectionMode,
  selected,
}: {
  item: CommunityThemeItem;
  lightCover: boolean;
  modeLabel: string;
  selectionMode?: boolean;
  selected?: boolean;
}) {
  const { s } = useTranslation();
  const isNew = isNewCommunityTheme(item);
  return (
    <>
      {selectionMode ? (
        <div className="pointer-events-none absolute top-2.5 left-3">
          <span
            className={
              selected
                ? 'inline-flex h-5 w-5 items-center justify-center rounded-md bg-[var(--md-sys-color-primary)] text-white shadow-sm'
                : 'inline-flex h-5 w-5 items-center justify-center rounded-md border border-white/80 bg-black/35 backdrop-blur-xs'
            }
          >
            {selected && <Check size={13} strokeWidth={3} />}
          </span>
        </div>
      ) : (isNew || item.has_composer_pet) ? (
        <div className="pointer-events-none absolute top-2.5 left-3 flex items-center gap-1.5">
          {isNew && (
            <span className="inline-flex items-center gap-1 rounded-full bg-teal-600/92 px-2 py-0.5 text-[10.5px] font-semibold text-white shadow-2xs backdrop-blur-xs">
              <Sparkles size={10} />
              {s.hostThemeBadgeNew}
            </span>
          )}
          {item.has_composer_pet && (
            <span
              className={
                lightCover
                  ? 'inline-flex items-center gap-1 rounded-full border border-black/10 bg-white/78 px-2 py-0.5 text-[10.5px] font-medium text-slate-800 backdrop-blur-xs'
                  : 'inline-flex items-center gap-1 rounded-full bg-black/52 px-2 py-0.5 text-[10.5px] font-medium text-white/95 backdrop-blur-xs'
              }
            >
              <Cat size={10} />
              {s.hostThemeBadgePet}
            </span>
          )}
        </div>
      ) : null}
      <div className="absolute top-2.5 right-3 flex items-center gap-1.5">
        {item.has_update ? (
          <span
            title={
              item.installed_version
                ? `v${item.installed_version.replace(/^v/i, '')} → ${formatVersionBadge(item.version)}`
                : formatVersionBadge(item.version)
            }
            className="inline-flex items-center gap-1 rounded-full bg-amber-500/95 px-2 py-0.5 text-[10.5px] font-semibold text-white shadow-2xs backdrop-blur-xs"
          >
            <ArrowUpCircle size={10} />
            {s.hostThemeUpdateBadge}
          </span>
        ) : item.active_in_host ? (
          <span className="inline-flex items-center gap-1 rounded-full bg-[var(--md-sys-color-primary)]/95 px-2 py-0.5 text-[10.5px] font-semibold text-white shadow-2xs backdrop-blur-xs">
            <Check size={10} strokeWidth={2.75} />
            {s.hostThemeActiveBadge}
          </span>
        ) : (
          item.installed_in_app && (
            <span className="inline-flex items-center gap-1 rounded-full bg-emerald-600/90 px-2 py-0.5 text-[10.5px] font-semibold text-white shadow-2xs backdrop-blur-xs">
              <Check size={10} />
              {s.hostThemeInstalledBadge}
            </span>
          )
        )}
        {modeLabel && (
          <span
            className={
              lightCover
                ? 'rounded-full border border-black/10 bg-white/75 px-2.5 py-0.5 text-[10.5px] font-medium text-slate-800 backdrop-blur-xs'
                : 'rounded-full bg-black/50 px-2.5 py-0.5 text-[10.5px] font-medium text-white/95 backdrop-blur-xs'
            }
          >
            {modeLabel}
          </span>
        )}
      </div>
    </>
  );
}

function resolveCoverPalette(item: CommunityThemeItem) {
  const coverVariant =
    item.variants.find(
      (v) => item.cover_background && v.preview.background.toLowerCase() === item.cover_background.toLowerCase(),
    ) ??
    item.variants.find((v) => v.mode === 'light') ??
    item.variants[0];
  const preview = coverVariant?.preview;
  const bg = item.cover_background || preview?.background || '#0d111a';
  return {
    bg,
    primary: preview?.primary || '#38bdf8',
    fg: preview?.foreground || '#f8fafc',
    surface: preview?.surface || '#151b29',
    lightCover: coverVariant ? coverVariant.mode === 'light' : isLightHex(bg),
  };
}

function useCommunityCoverImage(primaryUrl?: string, fallbackUrl?: string) {
  const imgRef = useRef<HTMLImageElement>(null);
  const [stage, setStage] = useState<'primary' | 'fallback' | 'none'>(primaryUrl ? 'primary' : 'none');
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    setStage(primaryUrl ? 'primary' : fallbackUrl ? 'fallback' : 'none');
  }, [primaryUrl, fallbackUrl]);

  const activeSrc = stage === 'primary' ? primaryUrl : stage === 'fallback' ? fallbackUrl : '';
  useLayoutEffect(() => {
    const el = imgRef.current;
    setLoaded(Boolean(activeSrc && el && el.complete && el.naturalWidth > 0));
  }, [activeSrc]);

  const onError = () => {
    if (stage === 'primary' && fallbackUrl && fallbackUrl !== primaryUrl) setStage('fallback');
    else setStage('none');
  };
  return { imgRef, activeSrc, loaded, onLoad: () => setLoaded(true), onError };
}

function CommunityArtworkCover({
  item,
  displayTitle,
  eager = false,
  selectionMode,
  selected,
  onOpenExternal,
}: {
  item: CommunityThemeItem;
  displayTitle: string;
  eager?: boolean;
  selectionMode?: boolean;
  selected?: boolean;
  onOpenExternal: (url: string) => void;
}) {
  const { s } = useTranslation();
  const { bg, primary, fg, surface, lightCover } = resolveCoverPalette(item);
  const modeLabel =
    item.has_dark && item.has_light ? '' : item.has_light ? s.hostThemeModeLight : s.hostThemeModeDark;
  const { imgRef, activeSrc, loaded: imgLoaded, onLoad, onError: handleImgError } = useCommunityCoverImage(
    item.cover_url,
    item.cover_fallback_url,
  );

  return (
    <div
      className="relative h-[176px] w-full overflow-hidden border-b border-[var(--md-sys-color-outline-variant)]/55"
      style={{ backgroundColor: bg }}
    >
      {activeSrc ? (
        <>
          {!imgLoaded && (
            <div aria-hidden="true" className="studio-skeleton-shimmer pointer-events-none absolute inset-0 opacity-25" />
          )}
          <img
            ref={imgRef}
            src={activeSrc}
            alt=""
            loading={eager ? 'eager' : 'lazy'}
            decoding="async"
            fetchPriority={eager ? 'high' : undefined}
            draggable={false}
            onLoad={onLoad}
            onError={handleImgError}
            className={`h-full w-full origin-top object-cover object-top transition-[opacity,transform] duration-300 ease-out group-hover:scale-[1.03] ${imgLoaded ? 'opacity-100' : 'opacity-0'}`}
            style={{ imageRendering: item.cover_rendering === 'pixelated' ? 'pixelated' : 'auto' }}
          />
        </>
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
          backgroundImage: `linear-gradient(180deg, transparent 0%, transparent 46%, color-mix(in srgb, ${bg} 36%, transparent) 66%, color-mix(in srgb, ${bg} 86%, transparent) 84%, ${bg} 100%)`,
        }}
      />

      <CommunityCoverBadges
        item={item}
        lightCover={lightCover}
        modeLabel={modeLabel}
        selectionMode={selectionMode}
        selected={selected}
      />

      <CommunityCoverFooter
        title={displayTitle}
        id={item.uid || item.id}
        version={item.version || ''}
        updatedDate={formatThemeUpdatedDate(item)}
        themeUrl={selectionMode ? '' : item.homepage || item.repository || ''}
        fg={fg}
        swatches={[bg, surface, primary, fg]}
        lightCover={lightCover}
        onOpenExternal={onOpenExternal}
      />
    </div>
  );
}

function CommunityCardActions({
  item,
  busyKey,
  onPreview,
  onInstall,
  onActivate,
  onUninstall,
}: {
  item: CommunityThemeItem;
  busyKey: string | null;
  onPreview: (item: CommunityThemeItem) => void;
  onInstall: (item: CommunityThemeItem) => void;
  onActivate?: (item: CommunityThemeItem, mode: HostThemeApplyMode) => void;
  onUninstall?: (item: CommunityThemeItem) => void;
}) {
  const { s, t } = useTranslation();
  const openKey = `community-open:${item.id}`;
  const installKey = `community-install:${item.id}`;
  const activateKey = `activate:antigravity_plugin:${item.installed_pack_id || item.id}`;
  const uninstallKey = `uninstall:${item.installed_pack_id || item.id}`;
  const cleanVer = (item.version ?? '').trim().replace(/^v/i, '');
  const sizeLabel = formatByteSize(item.size_bytes);
  const count = formatCompactCount(item.downloads);
  const canActivate = Boolean(onActivate && item.installed_in_app && item.installed_pack_id && !item.has_update);
  const installActionLabel = item.has_update
    ? t('hostThemeUpdateBtn', { version: cleanVer || 'new' })
    : item.installed_in_app
      ? s.hostThemeReinstallBtn
      : s.hostThemeInstallBtn;

  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex min-w-0 flex-1 items-center gap-1.5">
        <div
          title={sizeLabel ? `${s.hostThemeDownloadsLabel} · ${sizeLabel}` : s.hostThemeDownloadsLabel}
          className="@container inline-flex min-w-10 flex-1 items-center gap-1 font-mono text-[11.5px] text-[var(--studio-text-muted)] tabular-nums"
        >
          <Download size={12} className="shrink-0 opacity-75" />
          <span aria-hidden="true" className="@min-[104px]:hidden">{count}</span>
          <span className="@max-[104px]:sr-only">{t('hostThemeDownloadsCount', { count })}</span>
        </div>
        {onUninstall && item.installed_in_app && (
          <StudioIconButton
            size="xs"
            icon={<Trash2 size={13} />}
            tooltip={s.hostThemeUninstall}
            loading={busyKey === uninstallKey}
            disabled={Boolean(busyKey) && busyKey !== uninstallKey}
            onClick={() => onUninstall(item)}
          />
        )}
      </div>

      <div className="ml-auto flex shrink-0 items-center gap-1.5">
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
        {canActivate && onActivate ? (
          <HostThemeApplyButton
            hasLight={item.has_light}
            hasDark={item.has_dark}
            activeInHost={Boolean(item.active_in_host)}
            activeHostMode={item.active_host_mode}
            loading={busyKey === activateKey}
            disabled={Boolean(busyKey) && busyKey !== activateKey}
            onApply={(mode) => onActivate(item, mode)}
          />
        ) : (
          <StudioButton
            size="xs"
            variant={item.has_update || !item.installed_in_app ? 'primary' : 'tonal'}
            loading={busyKey === installKey}
            disabled={Boolean(busyKey) && busyKey !== installKey}
            icon={item.has_update ? <ArrowUpCircle size={12} /> : undefined}
            onClick={() => onInstall(item)}
          >
            {installActionLabel}
          </StudioButton>
        )}
      </div>
    </div>
  );
}

function resolveCommunityCardClass(selectionMode: boolean, selected: boolean, activeInHost: boolean): string {
  const base =
    'group flex flex-col overflow-hidden rounded-2xl border bg-[var(--md-sys-color-surface)] shadow-2xs transition-[border-color,box-shadow] duration-200';
  if (!selectionMode) {
    return activeInHost
      ? `${base} border-[var(--md-sys-color-primary)]/55 shadow-xs hover:border-[var(--md-sys-color-primary)]`
      : `${base} border-[var(--md-sys-color-outline-variant)] hover:border-[var(--md-sys-color-outline)] hover:shadow-sm`;
  }
  return selected
    ? `${base} cursor-pointer border-[var(--md-sys-color-primary)] ring-2 ring-[var(--md-sys-color-primary)]/35`
    : `${base} cursor-pointer border-[var(--md-sys-color-outline-variant)] hover:border-[var(--md-sys-color-primary)]/60`;
}

/**
 * 广场主题卡片支持按作者筛选、查看源码、安装和更新。
 */
export const CommunityThemeCard: React.FC<CommunityThemeCardProps> = ({
  item,
  busyKey,
  eager = false,
  selectionMode = false,
  selected = false,
  onToggleSelect,
  onPreview,
  onInstall,
  onActivate,
  onUninstall,
  onOpenExternal,
  onFilterByAuthor,
}) => {
  const { language } = useTranslation();
  const localized = resolveLocalizedThemeText(item, language, item.id);
  return (
    <article
      onClick={selectionMode ? onToggleSelect : undefined}
      className={resolveCommunityCardClass(selectionMode, selected, Boolean(item.active_in_host))}
    >
      <div
        role="button"
        tabIndex={0}
        onClick={(e) => {
          if (selectionMode) return;
          e.stopPropagation();
          onPreview(item);
        }}
        onKeyDown={(e) => {
          if (e.key !== 'Enter' && e.key !== ' ') return;
          e.preventDefault();
          if (selectionMode) onToggleSelect?.();
          else onPreview(item);
        }}
        className="cursor-pointer outline-none"
      >
        <CommunityArtworkCover
          item={item}
          displayTitle={localized.displayName}
          eager={eager}
          selectionMode={selectionMode}
          selected={selected}
          onOpenExternal={onOpenExternal}
        />
      </div>

      <div inert={selectionMode} className="flex flex-1 flex-col justify-between gap-2.5 px-3.5 py-2.5">
        {localized.description && (
          <p className="line-clamp-2 text-[12px] leading-relaxed text-[var(--studio-text-secondary)]">
            {localized.description}
          </p>
        )}
        <div className="space-y-2.5">
          <ThemeAuthorRow theme={item} onOpenExternal={onOpenExternal} onFilterByAuthor={onFilterByAuthor} />
          <CommunityCardActions
            item={item}
            busyKey={busyKey}
            onPreview={onPreview}
            onInstall={onInstall}
            onActivate={onActivate}
            onUninstall={onUninstall}
          />
        </div>
      </div>
    </article>
  );
};
