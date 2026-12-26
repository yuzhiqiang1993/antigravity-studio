import React, { useLayoutEffect, useRef, useState } from 'react';
import { ArrowUpCircle, Check, Download, FolderOpen, SlidersHorizontal, Trash2 } from 'lucide-react';
import type { CommunityThemeItem, ThemePackSummary } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { resolveLocalizedThemeText } from '../../../domain/theme/locale';
import { formatThemeUpdatedDate } from '../../../domain/theme/gallery';
import { ThemeCoverFooter, ThemeCoverStatus, resolveCoverPalette } from './ThemeCoverFooter';
import { ThemeAuthorRow } from './ThemeAuthorRow';
import { HostThemeApplyButton, type HostThemeApplyMode } from './HostThemeApplyButton';

interface HostThemeCardProps {
  pack: ThemePackSummary;
  communityUpdate?: CommunityThemeItem;
  busyKey: string | null;
  eager?: boolean;
  selectionMode?: boolean;
  selected?: boolean;
  selectionDisabled?: boolean;
  onToggleSelect?: () => void;
  onPreview: (pack: ThemePackSummary) => void;
  onInstallToHost: (pack: ThemePackSummary) => void;
  onActivateHostTheme?: (pack: ThemePackSummary, mode: HostThemeApplyMode) => void;
  onUpdateFromCommunity?: (item: CommunityThemeItem) => void;
  onExportArchive: (pack: ThemePackSummary) => void;
  onRevealDir: (dir: string) => void;
  onUninstall: (pack: ThemePackSummary) => void;
  onOpenExternal?: (url: string) => void;
}

function HostCoverBadges({
  pack,
  hasUpdate,
  lightCover,
  modeLabel,
  selectionMode,
  selected,
  selectionDisabled,
}: {
  pack: ThemePackSummary;
  hasUpdate: boolean;
  lightCover: boolean;
  modeLabel: string;
  selectionMode?: boolean;
  selected?: boolean;
  selectionDisabled?: boolean;
}) {
  const { s } = useTranslation();
  return (
    <>
      <div className="absolute top-2.5 left-3 flex items-center gap-1.5">
        {selectionMode && (
          <span
            title={selectionDisabled ? s.hostThemeBatchNotUninstallable : undefined}
            className={
              selectionDisabled
                ? 'inline-flex h-5 w-5 items-center justify-center rounded-md border border-white/40 bg-black/25 opacity-45'
                : selected
                  ? 'inline-flex h-5 w-5 items-center justify-center rounded-md bg-[var(--md-sys-color-primary)] text-white shadow-sm'
                  : 'inline-flex h-5 w-5 items-center justify-center rounded-md border border-white/80 bg-black/35 backdrop-blur-xs'
            }
          >
            {selected && <Check size={13} strokeWidth={3} />}
          </span>
        )}
      </div>
      <ThemeCoverStatus
        hasUpdate={hasUpdate}
        active={pack.active_in_host}
        installed={pack.installed_in_app && pack.source !== 'antigravity_plugin'}
        lightCover={lightCover}
        modeLabel={modeLabel}
      />
    </>
  );
}

function ThemeArtworkCover({
  pack,
  displayTitle,
  communityUpdate,
  eager = false,
  selectionMode,
  selected,
  selectionDisabled,
  onOpenExternal,
}: {
  pack: ThemePackSummary;
  displayTitle: string;
  communityUpdate?: CommunityThemeItem;
  eager?: boolean;
  selectionMode?: boolean;
  selected?: boolean;
  selectionDisabled?: boolean;
  onOpenExternal?: (url: string) => void;
}) {
  const { s } = useTranslation();
  const imgRef = useRef<HTMLImageElement>(null);
  const [imgLoaded, setImgLoaded] = useState(false);
  const coverSrc = pack.cover_data_url || '';

  useLayoutEffect(() => {
    const el = imgRef.current;
    setImgLoaded(Boolean(coverSrc && el && el.complete && el.naturalWidth > 0));
  }, [coverSrc]);

  const { bg, primary, fg, surface, lightCover } = resolveCoverPalette(pack.themes, pack.cover_background);
  const modeLabel =
    pack.has_dark && pack.has_light
      ? ''
      : pack.has_light
        ? s.hostThemeModeLight
        : s.hostThemeModeDark;
  const hasUpdate = Boolean(pack.has_update || communityUpdate?.has_update);
  const themeUrl = pack.homepage || pack.repository || communityUpdate?.homepage || communityUpdate?.repository || '';

  return (
    <div
      className="relative isolate h-[176px] w-full overflow-hidden border-b border-[var(--md-sys-color-outline-variant)]/55"
      style={{ backgroundColor: bg }}
    >
      {coverSrc ? (
        <img
          ref={imgRef}
          src={coverSrc}
          loading={eager ? 'eager' : 'lazy'}
          decoding="async"
          alt=""
          draggable={false}
          onLoad={() => setImgLoaded(true)}
          className={`studio-theme-cover-img h-full w-full object-cover object-top ${imgLoaded ? 'opacity-100' : 'opacity-0'}`}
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
          backgroundImage: `linear-gradient(180deg, transparent 0%, transparent 46%, color-mix(in srgb, ${bg} 36%, transparent) 66%, color-mix(in srgb, ${bg} 86%, transparent) 84%, ${bg} 100%)`,
        }}
      />

      <HostCoverBadges
        pack={pack}
        hasUpdate={hasUpdate}
        lightCover={lightCover}
        modeLabel={modeLabel}
        selectionMode={selectionMode}
        selected={selected}
        selectionDisabled={selectionDisabled}
      />

      <ThemeCoverFooter
        title={displayTitle}
        packId={pack.uid || pack.pack_id}
        version={pack.version || ''}
        updatedDate={formatThemeUpdatedDate(communityUpdate)}
        themeUrl={selectionMode ? '' : themeUrl}
        fg={fg}
        swatches={[bg, surface, primary, fg]}
        lightCover={lightCover}
        onOpenExternal={onOpenExternal}
      />
    </div>
  );
}

function HostThemeCardActions({
  pack,
  communityUpdate,
  busyKey,
  onPreview,
  onInstallToHost,
  onActivateHostTheme,
  onUpdateFromCommunity,
  onExportArchive,
  onRevealDir,
  onUninstall,
}: Omit<HostThemeCardProps, 'onOpenExternal'>) {
  const { s, t } = useTranslation();
  const isInstalledPlugin = pack.source === 'antigravity_plugin';
  const installKey = `install:${pack.source}:${pack.pack_id}`;
  const activateSource = pack.installed_in_app ? 'antigravity_plugin' : pack.source;
  const activateKey = `activate:${activateSource}:${pack.pack_id}`;
  const openKey = `open:${pack.source}:${pack.pack_id}`;
  const updateKey = communityUpdate ? `community-install:${communityUpdate.id}` : '';
  const cleanPackVer = (pack.version ?? '').trim().replace(/^v/i, '');
  const cleanCommunityVer = (communityUpdate?.version ?? '').trim().replace(/^v/i, '');
  const showActivatePrimary = Boolean(onActivateHostTheme) && (isInstalledPlugin || pack.installed_in_app) && !pack.has_update && !communityUpdate?.has_update;

  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex shrink-0 items-center gap-1">
        <StudioIconButton size="xs" icon={<Download size={13} />} tooltip={s.hostThemeExportArchive} disabled={Boolean(busyKey)} onClick={() => onExportArchive(pack)} />
        {Boolean(pack.directory) && (
          <StudioIconButton size="xs" icon={<FolderOpen size={13} />} tooltip={s.hostThemeRevealDir} onClick={() => onRevealDir(pack.directory)} />
        )}
        {pack.can_uninstall && (
          <StudioIconButton size="xs" icon={<Trash2 size={13} />} tooltip={s.hostThemeUninstall} disabled={Boolean(busyKey)} onClick={() => onUninstall(pack)} />
        )}
      </div>

      <div className="ml-auto flex shrink-0 items-center gap-1.5">
        <StudioButton size="xs" variant="outlined" loading={busyKey === openKey} disabled={Boolean(busyKey) && busyKey !== openKey} icon={<SlidersHorizontal size={12} />} onClick={() => onPreview(pack)}>
          {s.hostThemePreviewBtn}
        </StudioButton>
        {isInstalledPlugin && communityUpdate?.has_update && onUpdateFromCommunity && (
          <StudioButton size="xs" variant="primary" loading={busyKey === updateKey} disabled={Boolean(busyKey) && busyKey !== updateKey} icon={<ArrowUpCircle size={12} />} onClick={() => onUpdateFromCommunity(communityUpdate)}>
            {t('hostThemeUpdateBtn', { version: cleanCommunityVer || 'new' })}
          </StudioButton>
        )}
        {showActivatePrimary && onActivateHostTheme && (
          <HostThemeApplyButton
            hasLight={pack.has_light}
            hasDark={pack.has_dark}
            activeInHost={Boolean(pack.active_in_host)}
            activeHostMode={pack.active_host_mode}
            loading={busyKey === activateKey}
            disabled={Boolean(busyKey) && busyKey !== activateKey}
            onApply={(mode) => onActivateHostTheme(pack, mode)}
          />
        )}
        {!isInstalledPlugin && !showActivatePrimary && (
          <StudioButton
            size="xs"
            variant={pack.has_update || !pack.installed_in_app ? 'primary' : 'tonal'}
            loading={busyKey === installKey}
            disabled={Boolean(busyKey) && busyKey !== installKey}
            icon={pack.has_update ? <ArrowUpCircle size={12} /> : undefined}
            onClick={() => onInstallToHost(pack)}
          >
            {pack.has_update
              ? t('hostThemeUpdateBtn', { version: cleanPackVer || 'new' })
              : pack.installed_in_app
                ? s.hostThemeReinstallBtn
                : s.hostThemeInstallBtn}
          </StudioButton>
        )}
      </div>
    </div>
  );
}

function resolveHostCardClass(selectionMode: boolean, selected: boolean, selectionDisabled: boolean, activeInHost: boolean): string {
  const base =
    'group studio-theme-card flex flex-col overflow-hidden rounded-2xl border bg-[var(--md-sys-color-surface)] shadow-2xs';
  if (!selectionMode) {
    return activeInHost
      ? `${base} border-[var(--md-sys-color-primary)]/55 shadow-xs hover:border-[var(--md-sys-color-primary)]`
      : `${base} border-[var(--md-sys-color-outline-variant)] hover:border-[var(--md-sys-color-outline)] hover:shadow-sm`;
  }
  if (selectionDisabled) {
    return `${base} cursor-not-allowed border-[var(--md-sys-color-outline-variant)] opacity-60`;
  }
  return selected
    ? `${base} cursor-pointer border-[var(--md-sys-color-primary)] ring-2 ring-[var(--md-sys-color-primary)]/35`
    : `${base} cursor-pointer border-[var(--md-sys-color-outline-variant)] hover:border-[var(--md-sys-color-primary)]/60`;
}

/**
 * 宿主主题画册卡片：展示版本号、更新提示、作者直达 GitHub 与核心色板。
 */
export const HostThemeCard: React.FC<HostThemeCardProps> = (props) => {
  const { pack, communityUpdate, eager = false, selectionMode = false, selected = false, selectionDisabled = false, onToggleSelect, onPreview, onOpenExternal } = props;
  const { s, language } = useTranslation();
  const localized = resolveLocalizedThemeText(pack, language, pack.pack_id);

  return (
    <article
      title={selectionMode && selectionDisabled ? s.hostThemeBatchNotUninstallable : undefined}
      onClick={selectionMode && !selectionDisabled ? onToggleSelect : undefined}
      className={resolveHostCardClass(selectionMode, selected, selectionDisabled, Boolean(pack.active_in_host))}
    >
      <div
        role="button"
        tabIndex={0}
        onClick={(e) => {
          if (selectionMode || props.busyKey) return;
          e.stopPropagation();
          onPreview(pack);
        }}
        onKeyDown={(e) => {
          if (e.key !== 'Enter' && e.key !== ' ') return;
          e.preventDefault();
          if (selectionMode) {
            if (!selectionDisabled) onToggleSelect?.();
          } else if (!props.busyKey) {
            onPreview(pack);
          }
        }}
        className={selectionDisabled ? 'cursor-not-allowed outline-none' : 'cursor-pointer outline-none'}
      >
        <ThemeArtworkCover
          pack={pack}
          displayTitle={localized.displayName}
          communityUpdate={communityUpdate}
          eager={eager}
          selectionMode={selectionMode}
          selected={selected}
          selectionDisabled={selectionDisabled}
          onOpenExternal={onOpenExternal}
        />
      </div>

      <div inert={selectionMode} className="flex flex-1 flex-col justify-between gap-2.5 px-3.5 py-2.5">
        {localized.description && (
          <p className="line-clamp-2 text-[12px] leading-relaxed text-[var(--studio-text-secondary)]">{localized.description}</p>
        )}
        <div className="space-y-2.5">
          <ThemeAuthorRow theme={pack} community={communityUpdate} onOpenExternal={onOpenExternal} />
          <HostThemeCardActions {...props} />
        </div>
      </div>
    </article>
  );
};
