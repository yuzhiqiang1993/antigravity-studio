import React, { useCallback, useEffect, useState } from 'react';
import { clsx } from 'clsx';
import {
  Check,
  Image as ImageIcon,
  Layers,
  Palette,
  SlidersHorizontal,
  Sparkles,
  Zap,
} from 'lucide-react';
import type { AppConfig, ApplyThemeRequest, ThemePackSummary, ThemePreviewPalette } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import { useConfigStore } from '../../../stores/useConfigStore';
import { notify } from '../../../stores/useNotificationStore';
import { useThemeStore } from '../../../stores/useThemeStore';
import { useIsDarkTheme } from '../../../hooks/useIsDarkTheme';
import { Palettes } from '../../../theme/palettes';
import type { ThemePaletteId } from '../../../theme/tokens';
import { SettingRow, SettingsCard, SettingsDivider } from '../../../components/ui/SettingRow';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { StudioSlider } from '../../../components/ui/StudioSlider';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { ThemePreviewThumbnail } from '../components/ThemePreviewThumbnail';
import { ThemeLibraryCard } from '../components/ThemeLibraryCard';

const BUILTIN_PALETTE_IDS: ThemePaletteId[] = ['white', 'red', 'green', 'blue'];

function readErr(err: unknown): string {
  return err instanceof Error ? err.message : String(err || 'unknown error');
}

function builtinPreview(id: ThemePaletteId, dark: boolean): ThemePreviewPalette {
  const scheme = dark ? Palettes[id].dark : Palettes[id].light;
  return {
    background: scheme.background,
    surface: scheme.surfaceContainer,
    sidebar: scheme.surfaceContainerLow,
    primary: scheme.primary,
    foreground: scheme.onSurface,
  };
}

function useThemeActions() {
  const { t, s } = useTranslation();
  const [busyKey, setBusyKey] = useState<string | null>(null);

  const commitThemeRequest = useCallback(async (req: ApplyThemeRequest, toastName?: string) => {
    const nextCfg = await StudioApi.applyThemeConfig(req);
    useConfigStore.getState().applyConfig(nextCfg);
    if (toastName) notify.success(t('settingsAppearanceApplySuccess', { name: toastName }));
  }, [t]);

  const importFromPath = useCallback(async (picker: () => Promise<string>, key: string) => {
    setBusyKey(key);
    try {
      const picked = await picker();
      if (!picked) return;
      const res = await StudioApi.installThemeFromPath(picked);
      await useThemeStore.getState().fetchCatalog();
      notify.success(t('settingsAppearanceInstallSuccess', { pack: res.pack_id, count: String(res.theme_count) }));
    } catch (err) {
      notify.error(t('settingsAppearanceInstallFailed', { error: readErr(err) }));
    } finally {
      setBusyKey(null);
    }
  }, [t]);

  const applyPack = useCallback(async (pack: ThemePackSummary, label: string, variantID: string) => {
    setBusyKey(`apply:${pack.source}:${pack.pack_id}`);
    try {
      await commitThemeRequest(
        { source: pack.source, pack_id: pack.pack_id, theme_label: label, theme_id: variantID },
        label || pack.display_name,
      );
    } catch (err) {
      notify.error(t('settingsAppearanceApplyFailed', { error: readErr(err) }));
    } finally {
      setBusyKey(null);
    }
  }, [commitThemeRequest, t]);

  const exportArchive = useCallback(async (pack: ThemePackSummary) => {
    setBusyKey(`export:${pack.pack_id}`);
    try {
      const res = await StudioApi.exportThemeArchive(pack.source, pack.pack_id, s.settingsAppearanceExportArchive);
      if (res?.output_path) notify.success(t('settingsAppearanceExportSuccess', { path: res.output_path }));
    } catch (err) {
      notify.error(t('settingsAppearanceExportFailed', { error: readErr(err) }));
    } finally {
      setBusyKey(null);
    }
  }, [s.settingsAppearanceExportArchive, t]);

  const exportToApp = useCallback(async (pack: ThemePackSummary) => {
    setBusyKey(`export-app:${pack.pack_id}`);
    try {
      await StudioApi.exportThemeToAntigravity(pack.source, pack.pack_id);
      await useThemeStore.getState().fetchCatalog();
      notify.success(s.settingsAppearanceExportAppSuccess);
    } catch (err) {
      notify.error(t('settingsAppearanceExportAppFailed', { error: readErr(err) }));
    } finally {
      setBusyKey(null);
    }
  }, [s.settingsAppearanceExportAppSuccess, t]);

  const uninstallPack = useCallback((pack: ThemePackSummary) => {
    const label = pack.display_name || pack.pack_id;
    notify.confirm({
      title: s.settingsAppearanceUninstallTitle,
      message: t('settingsAppearanceUninstallMsg', { name: label }),
      confirmLabel: s.settingsAppearanceUninstall,
      isDestructive: true,
      onConfirm: async () => {
        setBusyKey(`uninstall:${pack.pack_id}`);
        try {
          await StudioApi.uninstallThemePack(pack.pack_id);
          await useThemeStore.getState().fetchCatalog();
          await useConfigStore.getState().fetchConfig();
          notify.success(t('settingsAppearanceUninstallSuccess', { name: label }));
        } catch (err) {
          notify.error(t('settingsAppearanceUninstallFailed', { error: readErr(err) }));
        } finally {
          setBusyKey(null);
        }
      },
    });
  }, [s.settingsAppearanceUninstall, s.settingsAppearanceUninstallTitle, t]);

  return { busyKey, commitThemeRequest, importFromPath, applyPack, exportArchive, exportToApp, uninstallPack };
}

function WallpaperControlRows({
  wallpaperEnabled,
  opacityDraft,
  onToggle,
  onOpacityChange,
}: {
  wallpaperEnabled: boolean;
  opacityDraft: number;
  onToggle: (checked: boolean) => void;
  onOpacityChange: (pct: number) => void;
}) {
  const { s } = useTranslation();
  return (
    <>
      <div className="py-1">
        <SettingRow
          icon={<ImageIcon size={18} />}
          title={s.settingsAppearanceWallpaperTitle}
          description={s.settingsAppearanceWallpaperDesc}
        >
          <StudioSwitch checked={wallpaperEnabled} onChange={onToggle} />
        </SettingRow>
      </div>
      {wallpaperEnabled && (
        <div className="py-1">
          <SettingRow
            icon={<SlidersHorizontal size={18} />}
            title={s.settingsAppearanceWallpaperOpacity}
            description={s.settingsAppearanceWallpaperOpacityDesc}
          >
            <div className="flex w-[200px] items-center gap-3">
              <StudioSlider
                min={10}
                max={100}
                step={5}
                value={opacityDraft}
                onChange={onOpacityChange}
                ariaLabel={s.settingsAppearanceWallpaperOpacity}
                formatValue={(val) => `${val}%`}
              />
              <span className="w-10 text-right text-xs font-semibold tabular-nums text-[var(--studio-text-secondary)]">
                {opacityDraft}%
              </span>
            </div>
          </SettingRow>
        </div>
      )}
    </>
  );
}

function BasicAppearanceCard({
  onUpdateConfig,
  commitThemeRequest,
  onRefreshCatalog,
}: {
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
  commitThemeRequest: (req: ApplyThemeRequest, toastName?: string) => Promise<void>;
  onRefreshCatalog: () => Promise<unknown>;
}) {
  const { t, s } = useTranslation();
  const themeMode = useThemeStore((st) => st.themeMode);
  const themeProfile = useThemeStore((st) => st.themeProfile);
  const reduceMotion = useThemeStore((st) => st.reduceMotion);
  const setReduceMotion = useThemeStore((st) => st.setReduceMotion);

  const [opacityDraft, setOpacityDraft] = useState<number>(() =>
    Math.round((themeProfile.wallpaper_opacity ?? 0.85) * 100),
  );
  useEffect(() => {
    if (typeof themeProfile.wallpaper_opacity === 'number') {
      setOpacityDraft(Math.round(themeProfile.wallpaper_opacity * 100));
    }
  }, [themeProfile.wallpaper_opacity]);

  const wallpaperEnabled = themeProfile.wallpaper_enabled !== false;
  const discoverPlugins = themeProfile.discover_app_plugins !== false;
  const saveSilent = (req: ApplyThemeRequest) =>
    void commitThemeRequest(req).catch((err) =>
      notify.error(t('settingsAppearanceApplyFailed', { error: readErr(err) })),
    );

  return (
    <SettingsCard title={s.settingsAppearanceCardTitle} icon={<Palette size={18} />}>
      <div className="py-1">
        <SettingRow icon={<Palette size={18} />} title={s.settingsTheme} description={s.settingsThemeDescription}>
          <StudioSegmented<'system' | 'light' | 'dark'>
            size="sm"
            value={themeMode}
            onChange={(mode) => saveSilent({ theme_mode: mode })}
            options={[
              { value: 'system', label: s.settingsThemeSystem },
              { value: 'light', label: s.settingsThemeLight },
              { value: 'dark', label: s.settingsThemeDark },
            ]}
          />
        </SettingRow>
      </div>
      <SettingsDivider />
      <WallpaperControlRows
        wallpaperEnabled={wallpaperEnabled}
        opacityDraft={opacityDraft}
        onToggle={(checked) => saveSilent({ wallpaper_enabled: checked })}
        onOpacityChange={(pct) => {
          setOpacityDraft(pct);
          saveSilent({ wallpaper_opacity: Math.max(0.05, Math.min(1, pct / 100)) });
        }}
      />
      <SettingsDivider />
      <div className="py-1">
        <SettingRow
          icon={<Layers size={18} />}
          title={s.settingsAppearanceDiscoverPlugins}
          description={s.settingsAppearanceDiscoverPluginsDesc}
        >
          <StudioSwitch
            checked={discoverPlugins}
            onChange={async (checked) => {
              await commitThemeRequest({ discover_app_plugins: checked });
              await onRefreshCatalog();
            }}
          />
        </SettingRow>
      </div>
      <SettingsDivider />
      <div className="py-1">
        <SettingRow icon={<Zap size={18} />} title={s.settingsReduceMotion} description={s.settingsReduceMotionDescription}>
          <StudioSwitch
            checked={reduceMotion}
            onChange={(checked) => {
              setReduceMotion(checked);
              onUpdateConfig({ reduce_motion: checked });
            }}
          />
        </SettingRow>
      </div>
    </SettingsCard>
  );
}

function BuiltinThemesCard({
  isDark,
  commitThemeRequest,
}: {
  isDark: boolean;
  commitThemeRequest: (req: ApplyThemeRequest, toastName?: string) => Promise<void>;
}) {
  const { t, s } = useTranslation();
  const palette = useThemeStore((st) => st.palette);
  const themeProfile = useThemeStore((st) => st.themeProfile);
  const isBuiltinActive = themeProfile.source !== 'pack' && themeProfile.source !== 'antigravity_plugin';

  return (
    <SettingsCard title={s.settingsAppearanceBuiltinTitle} icon={<Sparkles size={18} />}>
      <p className="mb-2 text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
        {s.settingsAppearanceBuiltinDesc}
      </p>
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        {BUILTIN_PALETTE_IDS.map((paletteId) => {
          const def = Palettes[paletteId];
          const label = s[def.labelKey] ?? paletteId;
          const selected = isBuiltinActive && palette === paletteId;
          return (
            <button
              key={paletteId}
              type="button"
              onClick={() =>
                void commitThemeRequest({ source: 'builtin', theme_palette: paletteId }, label).catch((err) =>
                  notify.error(t('settingsAppearanceApplyFailed', { error: readErr(err) })),
                )
              }
              className={clsx(
                'group flex cursor-pointer flex-col gap-2 rounded-2xl border p-2.5 text-left transition-all duration-150',
                selected
                  ? 'border-[var(--md-sys-color-primary)] bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_26%,var(--md-sys-color-surface))] shadow-xs'
                  : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] hover:border-[var(--md-sys-color-outline)]',
              )}
            >
              <ThemePreviewThumbnail
                primary={builtinPreview(paletteId, isDark)}
                secondary={builtinPreview(paletteId, !isDark)}
              />
              <div className="flex items-center justify-between gap-1.5 px-0.5">
                <span className="truncate text-xs font-semibold text-[var(--md-sys-color-on-surface)]">{label}</span>
                {selected && (
                  <span className="inline-flex items-center gap-0.5 text-[10px] font-bold text-[var(--studio-text-accent)]">
                    <Check size={12} />
                    {s.settingsAppearanceActiveBadge}
                  </span>
                )}
              </div>
            </button>
          );
        })}
      </div>
    </SettingsCard>
  );
}

interface AppearanceSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

export const AppearanceSettingsSection: React.FC<AppearanceSettingsSectionProps> = ({
  onUpdateConfig,
}) => {
  const isDark = useIsDarkTheme();
  const fetchCatalog = useThemeStore((st) => st.fetchCatalog);
  const actions = useThemeActions();

  useEffect(() => {
    void fetchCatalog();
  }, [fetchCatalog]);

  return (
    <div className="flex w-full flex-col gap-4">
      <BasicAppearanceCard
        onUpdateConfig={onUpdateConfig}
        commitThemeRequest={actions.commitThemeRequest}
        onRefreshCatalog={fetchCatalog}
      />
      <BuiltinThemesCard isDark={isDark} commitThemeRequest={actions.commitThemeRequest} />
      <ThemeLibraryCard isDark={isDark} actions={actions} />
    </div>
  );
};
