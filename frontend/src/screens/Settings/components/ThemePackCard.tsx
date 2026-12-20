import React, { useMemo, useState } from 'react';
import { clsx } from 'clsx';
import { Check, Download, FolderOpen, Send, Trash2 } from 'lucide-react';
import type { ThemePackSummary, ThemeVariantSummary } from '../../../types/ipc';
import { useTranslation } from '../../../i18n';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { ThemePreviewThumbnail } from './ThemePreviewThumbnail';

interface ThemeLabelGroup {
  label: string;
  dark?: ThemeVariantSummary;
  light?: ThemeVariantSummary;
  hasWallpaper: boolean;
}

function groupVariantsByLabel(themes: readonly ThemeVariantSummary[]): ThemeLabelGroup[] {
  const map = new Map<string, ThemeLabelGroup>();
  for (const item of themes) {
    const key = item.label.toLowerCase();
    let group = map.get(key);
    if (!group) {
      group = { label: item.label, hasWallpaper: false };
      map.set(key, group);
    }
    if (item.mode === 'light') {
      if (!group.light) group.light = item;
    } else if (!group.dark) {
      group.dark = item;
    }
    if (item.has_wallpaper) group.hasWallpaper = true;
  }
  return [...map.values()];
}

interface ThemePackCardProps {
  pack: ThemePackSummary;
  isDark: boolean;
  isPackActive: boolean;
  activeThemeLabel: string;
  busyKey: string | null;
  onApply: (pack: ThemePackSummary, label: string, variantID: string) => void;
  onExportArchive: (pack: ThemePackSummary) => void;
  onExportToApp: (pack: ThemePackSummary) => void;
  onRevealDir: (dir: string) => void;
  onUninstall: (pack: ThemePackSummary) => void;
}

function ThemePackHeader({ pack, isLocalPack }: { pack: ThemePackSummary; isLocalPack: boolean }) {
  const { s } = useTranslation();
  return (
    <div className="space-y-1">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="truncate text-[13px] font-semibold text-[var(--md-sys-color-on-surface)]">
            {pack.display_name || pack.pack_id}
          </div>
          <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px] text-[var(--studio-text-muted)]">
            {pack.author_name && <span className="truncate">{pack.author_name}</span>}
            {pack.version && <span>v{pack.version}</span>}
          </div>
        </div>
        <span
          className={clsx(
            'shrink-0 rounded-full border px-2 py-0.5 text-[10px] font-semibold',
            isLocalPack ? 'studio-badge-info' : 'studio-badge-neutral',
          )}
        >
          {isLocalPack ? s.settingsAppearanceSourceLocal : s.settingsAppearanceSourcePlugin}
        </span>
      </div>
      {pack.description && (
        <p className="line-clamp-2 text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
          {pack.description}
        </p>
      )}
    </div>
  );
}

function ThemePackFooter({
  pack,
  isLocalPack,
  modeBadge,
  hasWallpaper,
  isSelectedActive,
  busyKey,
  onApply,
  onExportArchive,
  onExportToApp,
  onRevealDir,
  onUninstall,
}: {
  pack: ThemePackSummary;
  isLocalPack: boolean;
  modeBadge: string;
  hasWallpaper: boolean;
  isSelectedActive: boolean;
  busyKey: string | null;
  onApply: () => void;
  onExportArchive: () => void;
  onExportToApp: () => void;
  onRevealDir: () => void;
  onUninstall: () => void;
}) {
  const { s } = useTranslation();
  const applyKey = `apply:${pack.source}:${pack.pack_id}`;

  return (
    <div className="flex items-center justify-between gap-2 border-t border-[var(--md-sys-color-outline-variant)]/55 pt-2.5">
      <div className="flex items-center gap-1 text-[10px] font-medium text-[var(--studio-text-muted)]">
        <span className="rounded-md bg-[var(--md-sys-color-surface-variant)] px-1.5 py-0.5">{modeBadge}</span>
        {hasWallpaper && (
          <span className="rounded-md bg-[var(--md-sys-color-surface-variant)] px-1.5 py-0.5">
            {s.settingsAppearanceHasWallpaper}
          </span>
        )}
      </div>

      <div className="flex items-center gap-1">
        <StudioIconButton
          size="xs"
          icon={<Download size={13} />}
          tooltip={s.settingsAppearanceExportArchive}
          disabled={Boolean(busyKey)}
          onClick={onExportArchive}
        />
        {isLocalPack && (
          <StudioIconButton
            size="xs"
            icon={<Send size={13} />}
            tooltip={s.settingsAppearanceExportToApp}
            disabled={Boolean(busyKey)}
            onClick={onExportToApp}
          />
        )}
        <StudioIconButton
          size="xs"
          icon={<FolderOpen size={13} />}
          tooltip={s.settingsAppearanceRevealDir}
          onClick={onRevealDir}
        />
        {isLocalPack && (
          <StudioIconButton
            size="xs"
            icon={<Trash2 size={13} />}
            tooltip={s.settingsAppearanceUninstall}
            disabled={Boolean(busyKey)}
            onClick={onUninstall}
          />
        )}
        <StudioButton
          size="xs"
          variant={isSelectedActive ? 'tonal' : 'primary'}
          loading={busyKey === applyKey}
          disabled={isSelectedActive || (Boolean(busyKey) && busyKey !== applyKey)}
          icon={isSelectedActive ? <Check size={12} /> : undefined}
          onClick={onApply}
        >
          {isSelectedActive ? s.settingsAppearanceApplied : s.settingsAppearanceApply}
        </StudioButton>
      </div>
    </div>
  );
}

export const ThemePackCard: React.FC<ThemePackCardProps> = ({
  pack,
  isDark,
  isPackActive,
  activeThemeLabel,
  busyKey,
  onApply,
  onExportArchive,
  onExportToApp,
  onRevealDir,
  onUninstall,
}) => {
  const { s } = useTranslation();
  const groups = useMemo(() => groupVariantsByLabel(pack.themes ?? []), [pack.themes]);
  const [selectedLabel, setSelectedLabel] = useState<string>(() =>
    isPackActive && activeThemeLabel ? activeThemeLabel : (groups[0]?.label ?? ''),
  );

  const activeGroup =
    groups.find((g) => g.label.toLowerCase() === selectedLabel.toLowerCase()) ?? groups[0];
  const preferredVariant = isDark
    ? (activeGroup?.dark ?? activeGroup?.light)
    : (activeGroup?.light ?? activeGroup?.dark);
  const secondaryVariant =
    activeGroup?.dark && activeGroup?.light ? (isDark ? activeGroup.light : activeGroup.dark) : undefined;

  const isSelectedActive =
    isPackActive &&
    (!activeThemeLabel || activeThemeLabel.toLowerCase() === (activeGroup?.label ?? '').toLowerCase());
  const isLocalPack = pack.source === 'pack';
  const modeBadge =
    activeGroup?.dark && activeGroup?.light
      ? s.settingsAppearanceModeDual
      : activeGroup?.light
        ? s.settingsAppearanceModeLight
        : s.settingsAppearanceModeDark;

  return (
    <div
      className={clsx(
        'flex flex-col justify-between gap-3 rounded-2xl border p-3.5 transition-all duration-150',
        isSelectedActive
          ? 'border-[var(--md-sys-color-primary)] bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_24%,var(--md-sys-color-surface))] shadow-xs'
          : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] hover:border-[var(--md-sys-color-outline)]',
      )}
    >
      <div className="space-y-2.5">
        {preferredVariant && (
          <ThemePreviewThumbnail
            primary={preferredVariant.preview}
            secondary={secondaryVariant?.preview}
            hasWallpaper={activeGroup?.hasWallpaper}
          />
        )}
        <ThemePackHeader pack={pack} isLocalPack={isLocalPack} />

        {groups.length > 1 && (
          <div className="flex flex-wrap gap-1 pt-0.5">
            {groups.map((group) => {
              const selected = group.label.toLowerCase() === (activeGroup?.label ?? '').toLowerCase();
              return (
                <button
                  key={group.label}
                  type="button"
                  onClick={() => setSelectedLabel(group.label)}
                  className={clsx(
                    'cursor-pointer rounded-full border px-2 py-0.5 text-[10px] font-medium transition-colors',
                    selected
                      ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
                      : 'border-[var(--md-sys-color-outline-variant)] bg-transparent text-[var(--md-sys-color-on-surface-variant)] hover:border-[var(--md-sys-color-outline)]',
                  )}
                >
                  {group.label}
                </button>
              );
            })}
          </div>
        )}
      </div>

      <ThemePackFooter
        pack={pack}
        isLocalPack={isLocalPack}
        modeBadge={modeBadge}
        hasWallpaper={Boolean(activeGroup?.hasWallpaper)}
        isSelectedActive={isSelectedActive}
        busyKey={busyKey}
        onApply={() =>
          preferredVariant && onApply(pack, activeGroup?.label ?? preferredVariant.label, preferredVariant.id)
        }
        onExportArchive={() => onExportArchive(pack)}
        onExportToApp={() => onExportToApp(pack)}
        onRevealDir={() => onRevealDir(pack.directory)}
        onUninstall={() => onUninstall(pack)}
      />
    </div>
  );
};
