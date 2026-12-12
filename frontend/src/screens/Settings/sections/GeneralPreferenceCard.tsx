import { clsx } from 'clsx';
import {
  Palette,
  Languages,
  Sparkles,
  RefreshCw,
  Zap,
  Bell,
} from 'lucide-react';
import type { AppConfig } from '../../../types';
import { useTranslation } from '../../../i18n';
import { useConfigStore } from '../../../stores/useConfigStore';
import { notify } from '../../../stores/useNotificationStore';
import { useThemeStore } from '../../../stores/useThemeStore';
import { type ThemePaletteId, normalizePaletteId } from '../../../theme/tokens';
import { Palettes } from '../../../theme/palettes';
import { configSaveErrorMessage, runConfigSave } from '../../../utils/configSave';
import { SettingRow, SettingsCard, SettingsDivider } from '../../../components/ui/SettingRow';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';

/** 主题调色板选项：白曜 / 赤霞 / 绿岚 / 蓝海。 */
const PALETTE_IDS: ThemePaletteId[] = ['white', 'red', 'green', 'blue'];

function useAppearancePreferences() {
  const { t } = useTranslation();

  const saveAppearancePatch = (
    patch: Partial<AppConfig>,
    errorKey: 'storeSaveThemeFailed' | 'storeSavePaletteFailed' | 'storeSaveLanguageFailed',
  ) => {
    void runConfigSave(
      () => useConfigStore.getState().patchAndSave(patch),
      () => {},
      (error) => notify.error(t(errorKey, { error: configSaveErrorMessage(error) })),
    );
  };

  return {
    setThemeMode: (theme_mode: 'system' | 'light' | 'dark') =>
      saveAppearancePatch({ theme_mode }, 'storeSaveThemeFailed'),
    setPalette: (palette: ThemePaletteId) =>
      saveAppearancePatch({ theme_palette: normalizePaletteId(palette) }, 'storeSavePaletteFailed'),
    setLanguage: (language: 'zh-CN' | 'en-US') =>
      saveAppearancePatch({ language }, 'storeSaveLanguageFailed'),
  };
}

interface AppearancePreferencesProps {
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

function AppearancePreferences({ onUpdateConfig }: AppearancePreferencesProps) {
  const { s, language } = useTranslation();
  const themeMode = useThemeStore((st) => st.themeMode);
  const palette = useThemeStore((st) => st.palette);
  const reduceMotion = useThemeStore((st) => st.reduceMotion);
  const { setThemeMode, setPalette, setLanguage } = useAppearancePreferences();
  const setReduceMotion = useThemeStore((st) => st.setReduceMotion);

  return (
    <>
      {/* 界面语言 */}
      <div className="py-1">
        <SettingRow icon={<Languages size={18} />} title={s.settingsLanguage} description={s.settingsLanguageDescription}>
          <StudioSegmented<'zh-CN' | 'en-US'>
            size="sm"
            value={language}
            onChange={(value) => void setLanguage(value)}
            options={[
              { value: 'zh-CN', label: '简体中文' },
              { value: 'en-US', label: 'English' },
            ]}
          />
        </SettingRow>
      </div>

      <SettingsDivider />

      {/* 主题模式 */}
      <div className="py-1">
        <SettingRow
          icon={<Palette size={18} />}
          title={s.settingsTheme}
          description={s.settingsThemeDescription}
        >
          <StudioSegmented<'system' | 'light' | 'dark'>
            size="sm"
            value={themeMode}
            onChange={setThemeMode}
            options={[
              { value: 'system', label: s.settingsThemeSystem },
              { value: 'light', label: s.settingsThemeLight },
              { value: 'dark', label: s.settingsThemeDark },
            ]}
          />
        </SettingRow>
      </div>

      <SettingsDivider />

      {/* 配色方案（白曜 / 赤霞 / 绿岚 / 蓝海） */}
      <div className="py-1">
        <SettingRow
          icon={<Sparkles size={18} />}
          title={s.settingsThemePalette}
          description={s.settingsThemePaletteDescription}
        >
          <div className="flex max-w-[520px] flex-wrap items-center justify-end gap-1.5">
            {PALETTE_IDS.map((paletteId) => {
              const definition = Palettes[paletteId];
              const label = (s as unknown as Record<string, string>)[definition.labelKey] ?? paletteId;
              const isSelected = palette === paletteId || (paletteId === 'white' && !palette);
              return (
                <button
                  key={paletteId}
                  type="button"
                  onClick={() => setPalette(paletteId)}
                  className={clsx(
                    'inline-flex h-[30px] cursor-pointer items-center gap-1.5 rounded-full border px-2.5 text-xs transition-all',
                    isSelected
                      ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary)] font-bold text-[var(--md-sys-color-on-primary)]'
                      : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_55%,transparent)] font-medium text-[var(--md-sys-color-on-surface-variant)] hover:border-[var(--md-sys-color-outline)]'
                  )}
                >
                  <span
                    className="h-2 w-2 shrink-0 rounded-full border"
                    style={{
                      backgroundColor: isSelected && paletteId !== 'white' ? 'var(--color-white)' : definition.previewColor,
                      borderColor: isSelected
                        ? 'color-mix(in srgb, var(--md-sys-color-on-primary) 80%, transparent)'
                        : 'color-mix(in srgb, var(--md-sys-color-outline) 50%, transparent)',
                    }}
                  />
                  <span className="whitespace-nowrap">{label}</span>
                </button>
              );
            })}
          </div>
        </SettingRow>
      </div>

      <SettingsDivider />

      {/* 减少动态效果 */}
      <SettingRow icon={<Zap size={18} />} title={s.settingsReduceMotion} description={s.settingsReduceMotionDescription}>
        <StudioSwitch
          checked={reduceMotion}
          onChange={(checked) => {
            setReduceMotion(checked);
            onUpdateConfig({ reduce_motion: checked });
          }}
        />
      </SettingRow>
    </>
  );
}

interface AppearancePreferenceCardProps {
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

/** 外观与界面卡片：界面语言、外观主题、配色方案、减少动态效果。 */
export function AppearancePreferenceCard({ onUpdateConfig }: AppearancePreferenceCardProps) {
  const { s } = useTranslation();

  return (
    <SettingsCard title={s.settingsAppearanceCardTitle} icon={<Palette size={18} />}>
      <AppearancePreferences onUpdateConfig={onUpdateConfig} />
    </SettingsCard>
  );
}

interface SystemPreferenceCardProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

/** 通知与更新卡片：自动检查更新、桌面通知。 */
export function SystemPreferenceCard({ config, onUpdateConfig }: SystemPreferenceCardProps) {
  const { s } = useTranslation();

  return (
    <SettingsCard title={s.settingsSystemCardTitle} icon={<Bell size={18} />}>
      {/* 自动检查更新 */}
      <SettingRow
        icon={<RefreshCw size={18} />}
        title={s.settingsAutoCheckUpdate}
        description={s.settingsAutoCheckUpdateDesc}
      >
        <StudioSwitch
          checked={config?.auto_check_update !== false}
          onChange={(checked) => onUpdateConfig({ auto_check_update: checked })}
        />
      </SettingRow>

      <SettingsDivider />

      {/* 桌面通知：控制账号切换等长耗时操作的系统级通知 */}
      <SettingRow
        icon={<Bell size={18} />}
        title={s.settingsDesktopNotifications || '桌面通知'}
        description={
          s.settingsDesktopNotificationsDesc ||
          '切号等耗时后台操作跑完后，发一条系统通知提醒你。'
        }
      >
        <StudioSwitch
          checked={config?.desktop_notifications_enabled !== false}
          onChange={(checked) => onUpdateConfig({ desktop_notifications_enabled: checked })}
        />
      </SettingRow>
    </SettingsCard>
  );
}
