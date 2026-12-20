import React from 'react';
import { ArrowUpCircle, ArrowUpRight, Check, Download, FolderOpen, ShieldCheck, SlidersHorizontal, Trash2, Zap } from 'lucide-react';
import type { CommunityThemeItem, ThemePackSummary } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { parseHexColor, relativeLuminance } from '../../../theme/colorMath';
import { AuthorAvatar, formatCompactCount } from './AuthorAvatar';

interface HostThemeCardProps {
  pack: ThemePackSummary;
  downloads?: number;
  communityUpdate?: CommunityThemeItem;
  busyKey: string | null;
  selectionMode?: boolean;
  selected?: boolean;
  selectionDisabled?: boolean;
  onToggleSelect?: () => void;
  onPreview: (pack: ThemePackSummary) => void;
  onInstallToHost: (pack: ThemePackSummary) => void;
  onActivateHostTheme?: (pack: ThemePackSummary) => void;
  onUpdateFromCommunity?: (item: CommunityThemeItem) => void;
  onExportArchive: (pack: ThemePackSummary) => void;
  onRevealDir: (dir: string) => void;
  onUninstall: (pack: ThemePackSummary) => void;
  onOpenExternal?: (url: string) => void;
}

function isLightHex(hex: string): boolean {
  const rgba = parseHexColor(hex);
  return rgba ? relativeLuminance(rgba) > 0.45 : false;
}

function formatVersionBadge(version?: string): string {
  const clean = (version ?? '').trim().replace(/^v/i, '');
  return clean ? `v${clean}` : '';
}

function extractGitHubAvatar(rawUrl?: string): string {
  const match = (rawUrl ?? '').trim().match(/^https?:\/\/(?:www\.)?github\.com\/([a-z0-9](?:[a-z0-9-]{0,37}[a-z0-9])?)(?:\/|$|\?)/i);
  return match ? `https://avatars.githubusercontent.com/${match[1]}?s=64` : '';
}

function CoverFooterBar({
  title,
  packId,
  version,
  themeUrl,
  fg,
  swatches,
  lightCover,
  onOpenExternal,
}: {
  title: string;
  packId: string;
  version: string;
  themeUrl: string;
  fg: string;
  swatches: string[];
  lightCover: boolean;
  onOpenExternal?: (url: string) => void;
}) {
  const { s } = useTranslation();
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
        </div>
        {themeUrl && onOpenExternal ? (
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
            <span className="truncate">{packId}</span>
            <ArrowUpRight size={10} className="shrink-0" />
          </button>
        ) : (
          <div className="mt-0.5 truncate font-mono text-[10.5px] opacity-70" style={{ color: fg }}>
            {packId}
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
        {pack.source === 'preset' && (
          <span className="inline-flex items-center rounded-full bg-[var(--md-sys-color-primary)]/90 px-2 py-0.5 text-[10.5px] font-semibold text-white shadow-2xs backdrop-blur-xs">
            {s.hostThemeBuiltinBadge}
          </span>
        )}
      </div>
      <div className="absolute top-2.5 right-3 flex items-center gap-1.5">
        {hasUpdate ? (
          <span className="inline-flex items-center gap-1 rounded-full bg-amber-500/95 px-2 py-0.5 text-[10.5px] font-semibold text-white shadow-2xs backdrop-blur-xs">
            <ArrowUpCircle size={10} />
            {s.hostThemeUpdateBadge}
          </span>
        ) : pack.active_in_host ? (
          <span className="inline-flex items-center gap-1 rounded-full bg-[var(--md-sys-color-primary)]/95 px-2 py-0.5 text-[10.5px] font-semibold text-white shadow-2xs backdrop-blur-xs">
            <Check size={10} strokeWidth={2.75} />
            {s.hostThemeActiveBadge}
          </span>
        ) : (
          pack.installed_in_app &&
          pack.source !== 'antigravity_plugin' && (
            <span className="inline-flex items-center gap-1 rounded-full bg-emerald-600/90 px-2 py-0.5 text-[10.5px] font-semibold text-white shadow-2xs backdrop-blur-xs">
              <Check size={10} />
              {s.hostThemeInstalledBadge}
            </span>
          )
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
    </>
  );
}

function ThemeArtworkCover({
  pack,
  communityUpdate,
  selectionMode,
  selected,
  selectionDisabled,
  onOpenExternal,
}: {
  pack: ThemePackSummary;
  communityUpdate?: CommunityThemeItem;
  selectionMode?: boolean;
  selected?: boolean;
  selectionDisabled?: boolean;
  onOpenExternal?: (url: string) => void;
}) {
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
  const hasUpdate = Boolean(pack.has_update || communityUpdate?.has_update);
  const themeUrl = pack.homepage || pack.repository || communityUpdate?.homepage || communityUpdate?.repository || '';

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

      <HostCoverBadges
        pack={pack}
        hasUpdate={hasUpdate}
        lightCover={lightCover}
        modeLabel={modeLabel}
        selectionMode={selectionMode}
        selected={selected}
        selectionDisabled={selectionDisabled}
      />

      <CoverFooterBar
        title={pack.display_name || pack.pack_id}
        packId={pack.uid || pack.pack_id}
        version={pack.version || ''}
        themeUrl={selectionMode ? '' : themeUrl}
        fg={fg}
        swatches={[bg, surface, primary, fg]}
        lightCover={lightCover}
        onOpenExternal={onOpenExternal}
      />
    </div>
  );
}

function PackAuthorStrip({
  authorName,
  profileUrl,
  isOfficial,
  onOpenExternal,
}: {
  authorName: string;
  profileUrl: string;
  isOfficial: boolean;
  onOpenExternal?: (url: string) => void;
}) {
  const { s } = useTranslation();
  const avatarUrl = extractGitHubAvatar(profileUrl) || (isOfficial ? 'https://avatars.githubusercontent.com/yuzhiqiang1993?s=64' : '');
  const canOpen = Boolean(profileUrl && onOpenExternal);

  return (
    <div className="flex items-center justify-between gap-2 rounded-xl bg-[var(--md-sys-color-surface-container-low)]/70 px-2.5 py-1.5">
      <div className="flex min-w-0 items-center gap-1.5">
        {canOpen ? (
          <button
            type="button"
            onClick={() => onOpenExternal?.(profileUrl)}
            title={s.hostThemeOpenAuthorProfile}
            className="group/author flex min-w-0 cursor-pointer items-center gap-1.5 text-left"
          >
            <AuthorAvatar name={authorName} avatarUrl={avatarUrl} size="xs" />
            <span className="truncate text-[12px] font-medium text-[var(--studio-text-primary)] group-hover/author:text-[var(--studio-text-accent)] group-hover/author:underline">
              {authorName}
            </span>
          </button>
        ) : (
          <div className="flex min-w-0 items-center gap-1.5">
            <AuthorAvatar name={authorName} avatarUrl={avatarUrl} size="xs" />
            <span className="truncate text-[12px] font-medium text-[var(--studio-text-primary)]">{authorName}</span>
          </div>
        )}
        {isOfficial && (
          <span className="inline-flex shrink-0 items-center gap-0.5 rounded-full border border-[var(--md-sys-color-primary)]/30 bg-[var(--md-sys-color-primary)]/10 px-1.5 py-0 text-[10px] leading-[17px] font-semibold text-[var(--studio-text-accent)]">
            <ShieldCheck size={10} />
            {s.hostThemeOfficialAuthorBadge}
          </span>
        )}
      </div>
      {canOpen && (
        <button
          type="button"
          onClick={() => onOpenExternal?.(profileUrl)}
          title={s.hostThemeOpenAuthorProfile}
          className="inline-flex h-5 w-5 shrink-0 cursor-pointer items-center justify-center rounded-md text-[var(--studio-text-muted)] transition-colors hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-accent)]"
        >
          <ArrowUpRight size={12} />
        </button>
      )}
    </div>
  );
}

function HostThemeCardActions({
  pack,
  downloads,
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
  const isBuiltinPreset = pack.source === 'preset';
  const installKey = `install:${pack.source}:${pack.pack_id}`;
  const activateSource = pack.installed_in_app ? 'antigravity_plugin' : pack.source;
  const activateKey = `activate:${activateSource}:${pack.pack_id}`;
  const openKey = `open:${pack.source}:${pack.pack_id}`;
  const updateKey = communityUpdate ? `community-install:${communityUpdate.id}` : '';
  const cleanPackVer = (pack.version ?? '').trim().replace(/^v/i, '');
  const cleanCommunityVer = (communityUpdate?.version ?? '').trim().replace(/^v/i, '');
  const showActivatePrimary = Boolean(onActivateHostTheme) && (isInstalledPlugin || pack.installed_in_app) && !pack.has_update && !communityUpdate?.has_update;

  return (
    <div className="flex items-center justify-between gap-2">
      <div className="flex min-w-0 items-center gap-1.5">
        {isBuiltinPreset && typeof downloads === 'number' ? (
          <div
            title={s.hostThemeDownloadsLabel}
            className="inline-flex min-w-0 items-center gap-1 text-[11.5px] text-[var(--studio-text-muted)]"
          >
            <Download size={12} className="shrink-0 opacity-75" />
            <span className="truncate font-mono tabular-nums">
              {t('hostThemeDownloadsCount', { count: formatCompactCount(downloads) })}
            </span>
          </div>
        ) : (
          <div className="flex items-center gap-1">
            <StudioIconButton size="xs" icon={<Download size={13} />} tooltip={s.hostThemeExportArchive} disabled={Boolean(busyKey)} onClick={() => onExportArchive(pack)} />
            {Boolean(pack.directory) && (
              <StudioIconButton size="xs" icon={<FolderOpen size={13} />} tooltip={s.hostThemeRevealDir} onClick={() => onRevealDir(pack.directory)} />
            )}
            {pack.can_uninstall && (
              <StudioIconButton size="xs" icon={<Trash2 size={13} />} tooltip={s.hostThemeUninstall} disabled={Boolean(busyKey)} onClick={() => onUninstall(pack)} />
            )}
          </div>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-1.5">
        <StudioButton size="xs" variant="outlined" loading={busyKey === openKey} disabled={Boolean(busyKey) && busyKey !== openKey} icon={<SlidersHorizontal size={12} />} onClick={() => onPreview(pack)}>
          {s.hostThemePreviewBtn}
        </StudioButton>
        {isInstalledPlugin && communityUpdate?.has_update && onUpdateFromCommunity && (
          <StudioButton size="xs" variant="primary" loading={busyKey === updateKey} disabled={Boolean(busyKey) && busyKey !== updateKey} icon={<ArrowUpCircle size={12} />} onClick={() => onUpdateFromCommunity(communityUpdate)}>
            {t('hostThemeUpdateBtn', { version: cleanCommunityVer || 'new' })}
          </StudioButton>
        )}
        {showActivatePrimary && onActivateHostTheme && (
          <StudioButton
            size="xs"
            variant={pack.active_in_host ? 'tonal' : 'primary'}
            loading={busyKey === activateKey}
            disabled={Boolean(busyKey) && busyKey !== activateKey}
            icon={pack.active_in_host ? <Check size={12} /> : <Zap size={12} />}
            onClick={() => onActivateHostTheme(pack)}
          >
            {pack.active_in_host ? s.hostThemeActiveBadge : s.hostThemeApplyBtn}
          </StudioButton>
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
    'group flex flex-col overflow-hidden rounded-2xl border bg-[var(--md-sys-color-surface)] shadow-2xs transition-[border-color,box-shadow] duration-200';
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
  const { pack, communityUpdate, selectionMode = false, selected = false, selectionDisabled = false, onToggleSelect, onPreview, onOpenExternal } = props;
  const { s } = useTranslation();
  const isBuiltinPreset = pack.source === 'preset';
  const isOfficial = isBuiltinPreset || Boolean(pack.uid?.startsWith('yuzhiqiang1993/'));
  const authorName = pack.author_name || (isBuiltinPreset ? 'Antigravity Studio' : '');
  const authorProfileUrl = pack.author_url || (isOfficial ? 'https://github.com/yuzhiqiang1993' : pack.repository || '');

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
          if (selectionMode) return;
          e.stopPropagation();
          onPreview(pack);
        }}
        onKeyDown={(e) => {
          if (e.key !== 'Enter' && e.key !== ' ') return;
          e.preventDefault();
          if (selectionMode) {
            if (!selectionDisabled) onToggleSelect?.();
          } else {
            onPreview(pack);
          }
        }}
        className={selectionDisabled ? 'cursor-not-allowed outline-none' : 'cursor-pointer outline-none'}
      >
        <ThemeArtworkCover
          pack={pack}
          communityUpdate={communityUpdate}
          selectionMode={selectionMode}
          selected={selected}
          selectionDisabled={selectionDisabled}
          onOpenExternal={onOpenExternal}
        />
      </div>

      <div className={selectionMode ? 'pointer-events-none flex flex-1 flex-col justify-between gap-2.5 px-3.5 py-2.5' : 'flex flex-1 flex-col justify-between gap-2.5 px-3.5 py-2.5'}>
        {pack.description && (
          <p className="line-clamp-2 text-[12px] leading-relaxed text-[var(--studio-text-secondary)]">{pack.description}</p>
        )}
        <div className="space-y-2.5">
          {authorName && (
            <PackAuthorStrip authorName={authorName} profileUrl={authorProfileUrl} isOfficial={isOfficial} onOpenExternal={onOpenExternal} />
          )}
          <HostThemeCardActions {...props} />
        </div>
      </div>
    </article>
  );
};
