import { clsx } from 'clsx';
import { Bell, Check, Download, Languages, Palette, RefreshCw, Zap } from 'lucide-react';
import type { AppConfig } from '../../../types';
import { useTranslation } from '../../../i18n';
import { LANGUAGE_OPTIONS, type SupportedLanguage } from '../../../i18n/language';
import { useConfigStore } from '../../../stores/useConfigStore';
import { notify } from '../../../stores/useNotificationStore';
import { useThemeStore } from '../../../stores/useThemeStore';
import { type ThemePaletteId, normalizePaletteId } from '../../../theme/tokens';
import { Palettes } from '../../../theme/palettes';
import { configSaveErrorMessage, runConfigSave } from '../../../utils/configSave';
import { SettingsDivider, SettingsPanel, SettingTile } from '../../../components/ui/SettingRow';
import { StudioSelect } from '../../../components/ui/StudioMenu';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';

/** Studio 内置四款主题色：极简白 / 绯红 / 翡翠绿 / 海蓝。 */
const PALETTE_IDS: ThemePaletteId[] = ['white', 'red', 'green', 'blue'];
type ThemeModeOption = 'system' | 'light' | 'dark';

function useAppearancePreferences() {
  const { t } = useTranslation();

  const saveAppearancePatch = (
    patch: Partial<AppConfig>,
    errorKey: 'settingsConfigSaveFailed' | 'storeSaveLanguageFailed',
  ) => {
    void runConfigSave(
      () => useConfigStore.getState().patchAndSave(patch),
      () => {},
      (error) => notify.error(t(errorKey, { error: configSaveErrorMessage(error, t('commonUnknownError')) })),
    );
  };

  return {
    setThemeMode: (theme_mode: ThemeModeOption) =>
      saveAppearancePatch({ theme_mode }, 'settingsConfigSaveFailed'),
    setPalette: (palette: ThemePaletteId) =>
      saveAppearancePatch({ theme_palette: normalizePaletteId(palette) }, 'settingsConfigSaveFailed'),
    setLanguage: (language: SupportedLanguage) =>
      saveAppearancePatch({ language }, 'storeSaveLanguageFailed'),
  };
}

/** 微缩窗口预览片：一眼区分浅色、深色与跟随系统。 */
function ThemeModeThumbnail({ mode, accent }: { mode: ThemeModeOption; accent: string }) {
  if (mode === 'system') {
    return (
      <div className="relative h-14 w-full overflow-hidden rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]">
        <div className="grid h-full grid-cols-2">
          <div className="flex h-full bg-[#F8FAFC] p-1.5">
            <div className="w-3.5 rounded-[3px] bg-[#E2E8F0]" />
            <div className="ml-1.5 flex flex-1 flex-col gap-1 pt-0.5">
              <div className="h-1.5 w-3/4 rounded-full" style={{ backgroundColor: accent }} />
              <div className="h-1 w-full rounded-full bg-[#CBD5E1]" />
              <div className="mt-auto h-4 rounded-[3px] border border-[#E2E8F0] bg-white" />
            </div>
          </div>
          <div className="flex h-full bg-[#0D131F] p-1.5">
            <div className="flex flex-1 flex-col gap-1 pt-0.5">
              <div className="h-1.5 w-2/3 rounded-full" style={{ backgroundColor: accent }} />
              <div className="h-1 w-full rounded-full bg-[#334155]" />
              <div className="mt-auto h-4 rounded-[3px] border border-[#1E293B] bg-[#111827]" />
            </div>
          </div>
        </div>
      </div>
    );
  }

  const dark = mode === 'dark';
  return (
    <div
      className="flex h-14 w-full overflow-hidden rounded-lg border p-1.5"
      style={{
        backgroundColor: dark ? '#0D131F' : '#F8FAFC',
        borderColor: dark ? '#1E293B' : '#E2E8F0',
      }}
    >
      <div
        className="flex w-5 shrink-0 flex-col gap-1 rounded-[4px] p-1"
        style={{ backgroundColor: dark ? '#111827' : '#FFFFFF' }}
      >
        <span className="h-1.5 w-full rounded-full" style={{ backgroundColor: accent }} />
        <span className="h-1 w-3/4 rounded-full" style={{ backgroundColor: dark ? '#334155' : '#CBD5E1' }} />
        <span className="h-1 w-2/3 rounded-full" style={{ backgroundColor: dark ? '#334155' : '#E2E8F0' }} />
      </div>
      <div className="ml-1.5 flex min-w-0 flex-1 flex-col gap-1 pt-0.5">
        <div className="flex items-center gap-1">
          <span className="h-1.5 w-10 rounded-full" style={{ backgroundColor: dark ? '#94A3B8' : '#64748B' }} />
          <span className="ml-auto h-1.5 w-4 rounded-full" style={{ backgroundColor: accent }} />
        </div>
        <div
          className="mt-0.5 flex flex-1 items-center gap-1.5 rounded-[4px] border px-1.5"
          style={{
            backgroundColor: dark ? '#111827' : '#FFFFFF',
            borderColor: dark ? '#1E293B' : '#E2E8F0',
          }}
        >
          <span className="h-2.5 w-2.5 rounded-full" style={{ backgroundColor: accent, opacity: 0.85 }} />
          <span className="h-1 flex-1 rounded-full" style={{ backgroundColor: dark ? '#334155' : '#CBD5E1' }} />
        </div>
      </div>
    </div>
  );
}

function ThemeModePicker({
  themeMode,
  setThemeMode,
  accent,
}: {
  themeMode: ThemeModeOption;
  setThemeMode: (mode: ThemeModeOption) => void;
  accent: string;
}) {
  const { s } = useTranslation();
  const options: { value: ThemeModeOption; label: string }[] = [
    { value: 'system', label: s.settingsThemeSystem },
    { value: 'light', label: s.settingsThemeLight },
    { value: 'dark', label: s.settingsThemeDark },
  ];

  return (
    <div className="flex min-w-0 flex-col gap-2.5">
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-[13px] font-medium text-[var(--studio-text-primary)]">
          {s.settingsTheme}
        </span>
      </div>
      <div role="radiogroup" aria-label={s.settingsTheme} className="grid grid-cols-1 gap-3 @[480px]:grid-cols-3">
        {options.map((opt) => {
          const selected = themeMode === opt.value;
          return (
            <button
              key={opt.value}
              type="button"
              role="radio"
              aria-checked={selected}
              onClick={() => setThemeMode(opt.value)}
              className={clsx(
                'group flex h-[102px] cursor-pointer flex-col justify-between rounded-xl border p-2.5 text-left',
                'transition-[border-color,background-color] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
              )}
              style={{
                backgroundColor: selected
                  ? 'color-mix(in srgb, var(--md-sys-color-primary-container) 34%, var(--md-sys-color-surface))'
                  : 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 75%, var(--md-sys-color-surface))',
                borderColor: selected
                  ? 'var(--md-sys-color-primary)'
                  : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
              }}
            >
              <ThemeModeThumbnail mode={opt.value} accent={accent} />
              <div className="flex items-center justify-between gap-2 px-0.5">
                <span
                  className={clsx(
                    'text-[12px] leading-none',
                    selected
                      ? 'font-semibold text-[var(--studio-text-accent)]'
                      : 'font-medium text-[var(--studio-text-primary)]',
                  )}
                >
                  {opt.label}
                </span>
                <span
                  className="flex h-4 w-4 shrink-0 items-center justify-center rounded-full border transition-[background-color,border-color] duration-150"
                  style={{
                    backgroundColor: selected ? 'var(--md-sys-color-primary)' : 'transparent',
                    borderColor: selected
                      ? 'var(--md-sys-color-primary)'
                      : 'color-mix(in srgb, var(--md-sys-color-outline) 55%, transparent)',
                    color: 'var(--md-sys-color-on-primary)',
                  }}
                >
                  {selected && <Check size={10} strokeWidth={3} />}
                </span>
              </div>
            </button>
          );
        })}
      </div>
    </div>
  );
}

function PaletteGridSelector({ setPalette }: Pick<ReturnType<typeof useAppearancePreferences>, 'setPalette'>) {
  const { s } = useTranslation();
  const palette = useThemeStore((st) => st.palette);
  const themeMode = useThemeStore((st) => st.themeMode);
  const resolvedDark =
    themeMode === 'dark' ||
    (themeMode === 'system' &&
      typeof window !== 'undefined' &&
      window.matchMedia?.('(prefers-color-scheme: dark)').matches);

  return (
    <div className="flex min-w-0 flex-col gap-2.5">
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5">
        <span className="text-[13px] font-medium text-[var(--studio-text-primary)]">
          {s.settingsThemePalette}
        </span>
        <span className="text-[12px] text-[var(--md-sys-color-on-surface-variant)]">
          {s.settingsThemePaletteDescription}
        </span>
      </div>
      <div role="radiogroup" aria-label={s.settingsThemePalette} className="grid grid-cols-2 gap-2.5">
        {PALETTE_IDS.map((paletteId) => {
          const definition = Palettes[paletteId];
          const scheme = resolvedDark ? definition.dark : definition.light;
          const label = s[definition.labelKey] ?? paletteId;
          const isSelected = palette === paletteId || (paletteId === 'white' && !palette);

          return (
            <button
              key={paletteId}
              type="button"
              role="radio"
              aria-checked={isSelected}
              onClick={() => setPalette(paletteId)}
              className={clsx(
                'flex h-[46px] cursor-pointer items-center justify-between gap-2 rounded-xl border px-3.5 text-left',
                'transition-[border-color,background-color] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
              )}
              style={{
                backgroundColor: isSelected
                  ? 'color-mix(in srgb, var(--md-sys-color-primary-container) 34%, var(--md-sys-color-surface))'
                  : 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 75%, var(--md-sys-color-surface))',
                borderColor: isSelected
                  ? 'var(--md-sys-color-primary)'
                  : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
              }}
            >
              <span className="flex min-w-0 items-center gap-2.5">
                <span className="flex shrink-0 items-center -space-x-1">
                  <span
                    className="h-4 w-4 rounded-full border"
                    style={{
                      backgroundColor: scheme.background,
                      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline) 45%, transparent)',
                    }}
                  />
                  <span
                    className="h-4 w-4 rounded-full border"
                    style={{
                      backgroundColor: definition.previewColor,
                      borderColor: 'var(--md-sys-color-surface)',
                    }}
                  />
                </span>
                <span
                  className={clsx(
                    'truncate text-[13px]',
                    isSelected
                      ? 'font-semibold text-[var(--studio-text-accent)]'
                      : 'font-medium text-[var(--studio-text-primary)]',
                  )}
                >
                  {label}
                </span>
              </span>
              {isSelected && (
                <span
                  className="flex h-4 w-4 shrink-0 items-center justify-center rounded-full"
                  style={{
                    backgroundColor: 'var(--md-sys-color-primary)',
                    color: 'var(--md-sys-color-on-primary)',
                  }}
                >
                  <Check size={10} strokeWidth={3} />
                </span>
              )}
            </button>
          );
        })}
      </div>
    </div>
  );
}

interface AppearancePreferenceCardProps {
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

/** 界面与外观章节：外观预览卡、4 列主题色卡、界面语言与动效对称网格。 */
export function AppearancePreferenceCard({ onUpdateConfig }: AppearancePreferenceCardProps) {
  const { s, language } = useTranslation();
  const themeMode = useThemeStore((st) => st.themeMode);
  const palette = useThemeStore((st) => st.palette);
  const reduceMotion = useThemeStore((st) => st.reduceMotion);
  const { setThemeMode, setPalette, setLanguage } = useAppearancePreferences();
  const setReduceMotion = useThemeStore((st) => st.setReduceMotion);
  const activeAccent = Palettes[palette]?.previewColor ?? '#0284C7';

  return (
    <SettingsPanel
      title={s.settingsAppearanceCardTitle}
      subtitle={s.settingsThemeDescription}
      icon={<Palette size={15} />}
      bodyClassName="gap-4"
    >
      {/* 宽屏下左 7 格外观预览卡与右 5 格 2×2 主题色板像素级等高齐平；窄屏平滑上下堆叠 */}
      <div className="grid grid-cols-1 gap-5 @[960px]:grid-cols-12">
        <div className="@[960px]:col-span-7">
          <ThemeModePicker themeMode={themeMode} setThemeMode={setThemeMode} accent={activeAccent} />
        </div>
        <div className="@[960px]:col-span-5">
          <PaletteGridSelector setPalette={setPalette} />
        </div>
      </div>

      <SettingsDivider />

      <div className="grid grid-cols-1 gap-3 @[720px]:grid-cols-2">
        <SettingTile
          icon={<Languages size={16} />}
          title={s.settingsLanguage}
          description={s.settingsLanguageDescription}
        >
          <StudioSelect<SupportedLanguage>
            size="sm"
            align="right"
            minWidth={140}
            value={language}
            onChange={(value) => void setLanguage(value)}
            options={LANGUAGE_OPTIONS}
          />
        </SettingTile>

        <SettingTile
          icon={<Zap size={16} />}
          title={s.settingsReduceMotion}
          description={s.settingsReduceMotionDescription}
          active={reduceMotion}
        >
          <StudioSwitch
            checked={reduceMotion}
            onChange={(checked) => {
              setReduceMotion(checked);
              onUpdateConfig({ reduce_motion: checked });
            }}
          />
        </SettingTile>
      </div>
    </SettingsPanel>
  );
}

interface SystemPreferenceCardProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

/** 通知与更新面板：自动检查 + 自动预下载并列，下方全宽桌面通知开关。 */
export function SystemPreferenceCard({ config, onUpdateConfig }: SystemPreferenceCardProps) {
  const { s } = useTranslation();
  const autoCheck = config?.auto_check_update !== false;
  const autoDownload = config?.auto_download_update !== false;
  const desktopNotify = config?.desktop_notifications_enabled !== false;

  return (
    <SettingsPanel
      title={s.settingsSystemCardTitle}
      icon={<Bell size={15} />}
      bodyClassName="p-4"
    >
      <div className="grid grid-cols-1 gap-3 @[720px]:grid-cols-2">
        <SettingTile
          icon={<RefreshCw size={16} />}
          title={s.settingsAutoCheckUpdate}
          description={s.settingsAutoCheckUpdateDesc}
          active={autoCheck}
        >
          <StudioSwitch
            checked={autoCheck}
            onChange={(checked) => onUpdateConfig({ auto_check_update: checked })}
          />
        </SettingTile>

        <SettingTile
          icon={<Download size={16} />}
          title={s.settingsAutoDownloadUpdate}
          description={s.settingsAutoDownloadUpdateDesc}
          active={autoCheck && autoDownload}
        >
          <StudioSwitch
            checked={autoDownload}
            disabled={!autoCheck}
            onChange={(checked) => onUpdateConfig({ auto_download_update: checked })}
          />
        </SettingTile>

        <div className="@[720px]:col-span-2">
          <SettingTile
            icon={<Bell size={16} />}
            title={s.settingsDesktopNotifications}
            description={s.settingsDesktopNotificationsDesc}
            active={desktopNotify}
          >
            <StudioSwitch
              checked={desktopNotify}
              onChange={(checked) => onUpdateConfig({ desktop_notifications_enabled: checked })}
            />
          </SettingTile>
        </div>
      </div>
    </SettingsPanel>
  );
}
