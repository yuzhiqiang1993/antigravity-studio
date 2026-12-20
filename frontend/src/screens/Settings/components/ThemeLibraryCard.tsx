import React, { useMemo, useState } from 'react';
import {
  FolderArchive,
  FolderOpen,
  FolderPlus,
  Palette,
  RefreshCw,
  Search,
  X,
} from 'lucide-react';
import type { ThemePackSummary } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { useThemeStore } from '../../../stores/useThemeStore';
import { SettingsCard } from '../../../components/ui/SettingRow';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { ThemePackCard } from './ThemePackCard';

type LibraryFilter = 'all' | 'pack' | 'antigravity_plugin';

function readErr(err: unknown): string {
  return err instanceof Error ? err.message : String(err || 'unknown error');
}

export interface ThemeLibraryActions {
  busyKey: string | null;
  importFromPath: (picker: () => Promise<string>, key: string) => Promise<void>;
  applyPack: (pack: ThemePackSummary, label: string, variantID: string) => Promise<void>;
  exportArchive: (pack: ThemePackSummary) => Promise<void>;
  exportToApp: (pack: ThemePackSummary) => Promise<void>;
  uninstallPack: (pack: ThemePackSummary) => void;
}

function ThemeLibraryToolbar({
  busyKey,
  themesDir,
  catalogLoading,
  onImportArchive,
  onImportFolder,
  onOpenDir,
  onRefresh,
}: {
  busyKey: string | null;
  themesDir: string;
  catalogLoading: boolean;
  onImportArchive: () => void;
  onImportFolder: () => void;
  onOpenDir: () => void;
  onRefresh: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <StudioButton
        size="xs"
        variant="primary"
        loading={busyKey === 'import-archive'}
        icon={<FolderArchive size={13} />}
        onClick={onImportArchive}
      >
        {s.settingsAppearanceImportArchive}
      </StudioButton>
      <StudioButton
        size="xs"
        variant="neutral"
        loading={busyKey === 'import-folder'}
        icon={<FolderPlus size={13} />}
        onClick={onImportFolder}
      >
        {s.settingsAppearanceImportFolder}
      </StudioButton>
      {themesDir && (
        <StudioButton size="xs" variant="outlined" icon={<FolderOpen size={13} />} onClick={onOpenDir}>
          {s.settingsAppearanceOpenDir}
        </StudioButton>
      )}
      <StudioIconButton
        size="xs"
        icon={<RefreshCw size={13} className={catalogLoading ? 'animate-spin' : ''} />}
        tooltip={s.commonRefresh}
        onClick={onRefresh}
      />
    </div>
  );
}

function ThemeLibraryFilterBar({
  query,
  filter,
  totalCount,
  localCount,
  pluginCount,
  onQueryChange,
  onFilterChange,
}: {
  query: string;
  filter: LibraryFilter;
  totalCount: number;
  localCount: number;
  pluginCount: number;
  onQueryChange: (q: string) => void;
  onFilterChange: (f: LibraryFilter) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="mb-3 flex flex-wrap items-center justify-between gap-2.5">
      <label className="flex h-8 min-w-[200px] flex-1 items-center gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_32%,transparent)] px-3 focus-within:border-[var(--md-sys-color-primary)]">
        <Search size={13} className="shrink-0 text-[var(--md-sys-color-on-surface-variant)]" />
        <input
          type="text"
          value={query}
          onChange={(e) => onQueryChange(e.target.value)}
          placeholder={s.settingsAppearanceSearchPlaceholder}
          className="w-full min-w-0 bg-transparent text-xs text-[var(--md-sys-color-on-surface)] outline-none placeholder:text-[var(--md-sys-color-on-surface-variant)]/75"
        />
        {query && (
          <button
            type="button"
            onClick={() => onQueryChange('')}
            className="cursor-pointer text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--md-sys-color-on-surface)]"
          >
            <X size={13} />
          </button>
        )}
      </label>
      <StudioSegmented<LibraryFilter>
        size="sm"
        value={filter}
        onChange={onFilterChange}
        options={[
          { value: 'all', label: s.settingsAppearanceFilterAll, count: totalCount },
          { value: 'pack', label: s.settingsAppearanceFilterLocal, count: localCount },
          { value: 'antigravity_plugin', label: s.settingsAppearanceFilterPlugin, count: pluginCount },
        ]}
      />
    </div>
  );
}

function ThemeLibraryGrid({
  totalCount,
  packs,
  isDark,
  actions,
  onRevealDir,
}: {
  totalCount: number;
  packs: ThemePackSummary[];
  isDark: boolean;
  actions: ThemeLibraryActions;
  onRevealDir: (dir: string) => void;
}) {
  const { s } = useTranslation();
  const themeProfile = useThemeStore((st) => st.themeProfile);

  if (totalCount === 0) {
    return (
      <div className="flex flex-col items-center justify-center gap-2 rounded-2xl border border-dashed border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_26%,transparent)] px-6 py-8 text-center">
        <Palette size={24} className="text-[var(--md-sys-color-primary)] opacity-80" />
        <div className="text-[13px] font-semibold text-[var(--md-sys-color-on-surface)]">
          {s.settingsAppearanceEmptyTitle}
        </div>
        <p className="max-w-md text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
          {s.settingsAppearanceEmptyDesc}
        </p>
      </div>
    );
  }
  if (packs.length === 0) {
    return (
      <div className="rounded-2xl border border-[var(--md-sys-color-outline-variant)]/60 py-6 text-center text-xs text-[var(--studio-text-muted)]">
        {s.settingsAppearanceNoMatches}
      </div>
    );
  }
  return (
    <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
      {packs.map((pack) => (
        <ThemePackCard
          key={`${pack.source}:${pack.pack_id}`}
          pack={pack}
          isDark={isDark}
          isPackActive={themeProfile.source === pack.source && themeProfile.pack_id === pack.pack_id}
          activeThemeLabel={themeProfile.theme_label ?? ''}
          busyKey={actions.busyKey}
          onApply={(p, lbl, id) => void actions.applyPack(p, lbl, id)}
          onExportArchive={(p) => void actions.exportArchive(p)}
          onExportToApp={(p) => void actions.exportToApp(p)}
          onRevealDir={onRevealDir}
          onUninstall={actions.uninstallPack}
        />
      ))}
    </div>
  );
}

export const ThemeLibraryCard: React.FC<{ isDark: boolean; actions: ThemeLibraryActions }> = ({
  isDark,
  actions,
}) => {
  const { t, s } = useTranslation();
  const catalog = useThemeStore((st) => st.catalog);
  const catalogLoading = useThemeStore((st) => st.catalogLoading);
  const fetchCatalog = useThemeStore((st) => st.fetchCatalog);

  const [filter, setFilter] = useState<LibraryFilter>('all');
  const [query, setQuery] = useState('');

  const packs = catalog?.packs ?? [];
  const filteredPacks = useMemo(() => {
    const q = query.trim().toLowerCase();
    return packs.filter((pack) => {
      if (filter !== 'all' && pack.source !== filter) return false;
      if (!q) return true;
      return (
        pack.display_name.toLowerCase().includes(q) ||
        pack.pack_id.toLowerCase().includes(q) ||
        (pack.author_name ?? '').toLowerCase().includes(q) ||
        (pack.description ?? '').toLowerCase().includes(q) ||
        (pack.tags ?? []).some((tag) => tag.toLowerCase().includes(q))
      );
    });
  }, [filter, packs, query]);

  const localCount = packs.filter((p) => p.source === 'pack').length;
  const pluginCount = packs.filter((p) => p.source === 'antigravity_plugin').length;
  const revealDirectory = (dir: string) => {
    if (!dir) return;
    void StudioApi.revealInFileManager(dir).catch((err) =>
      notify.error(t('settingsDataOpenDirFailed', { error: readErr(err) })),
    );
  };

  return (
    <SettingsCard
      title={s.settingsAppearanceLibraryTitle}
      icon={<FolderArchive size={18} />}
      trailing={
        <ThemeLibraryToolbar
          busyKey={actions.busyKey}
          themesDir={catalog?.studio_themes_dir ?? ''}
          catalogLoading={catalogLoading}
          onImportArchive={() =>
            void actions.importFromPath(
              () => StudioApi.pickThemeArchiveFile(s.settingsAppearanceImportArchive),
              'import-archive',
            )
          }
          onImportFolder={() =>
            void actions.importFromPath(
              () => StudioApi.pickThemeDirectory(s.settingsAppearanceImportFolder),
              'import-folder',
            )
          }
          onOpenDir={() => revealDirectory(catalog?.studio_themes_dir ?? '')}
          onRefresh={() => void fetchCatalog()}
        />
      }
    >
      <p className="mb-2.5 text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
        {s.settingsAppearanceLibraryDesc}
      </p>
      <ThemeLibraryFilterBar
        query={query}
        filter={filter}
        totalCount={packs.length}
        localCount={localCount}
        pluginCount={pluginCount}
        onQueryChange={setQuery}
        onFilterChange={setFilter}
      />
      {(catalog?.warnings?.length ?? 0) > 0 && (
        <StudioInlineAlert
          variant="warning"
          className="mb-3"
          title={t('settingsAppearanceWarningsTitle', { count: String(catalog?.warnings?.length ?? 0) })}
        >
          <ul className="list-disc space-y-0.5 pl-4 text-[11px]">
            {(catalog?.warnings ?? []).slice(0, 4).map((w, idx) => (
              <li key={idx}>{w}</li>
            ))}
          </ul>
        </StudioInlineAlert>
      )}
      <ThemeLibraryGrid
        totalCount={packs.length}
        packs={filteredPacks}
        isDark={isDark}
        actions={actions}
        onRevealDir={revealDirectory}
      />
    </SettingsCard>
  );
};
