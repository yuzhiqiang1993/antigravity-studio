import {
  Palette,
  Languages,
  RefreshCw,
  Zap,
  Bell,
  ChevronRight,
} from 'lucide-react';
import type { AppConfig } from '../../../types';
import { useTranslation } from '../../../i18n';
import { useConfigStore } from '../../../stores/useConfigStore';
import { notify } from '../../../stores/useNotificationStore';
import { useThemeStore } from '../../../stores/useThemeStore';
import { Palettes } from '../../../theme/palettes';
import { configSaveErrorMessage, runConfigSave } from '../../../utils/configSave';
import { SettingRow, SettingsCard, SettingsDivider } from '../../../components/ui/SettingRow';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';

interface AppearancePreferenceCardProps {
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
  onOpenAppearance?: () => void;
}

/** 常规卡片：界面语言、快捷主题入口、减少动态效果。 */
export function AppearancePreferenceCard({
  onUpdateConfig,
  onOpenAppearance,
}: AppearancePreferenceCardProps) {
  const { t, s, language } = useTranslation();
  const palette = useThemeStore((st) => st.palette);
  const themeProfile = useThemeStore((st) => st.themeProfile);
  const activeExternalTheme = useThemeStore((st) => st.activeExternalTheme);
  const reduceMotion = useThemeStore((st) => st.reduceMotion);
  const setReduceMotion = useThemeStore((st) => st.setReduceMotion);

  const setLanguage = (nextLang: 'zh-CN' | 'en-US') => {
    void runConfigSave(
      () => useConfigStore.getState().patchAndSave({ language: nextLang }),
      () => {},
      (error) => notify.error(t('storeSaveLanguageFailed', { error: configSaveErrorMessage(error) })),
    );
  };

  const currentThemeName =
    themeProfile.source !== 'builtin' && themeProfile.pack_id
      ? activeExternalTheme?.variant?.label || themeProfile.theme_label || themeProfile.pack_id
      : s[Palettes[palette].labelKey] ?? palette;

  return (
    <SettingsCard title={s.settingsAppearanceCardTitle} icon={<Palette size={18} />}>
      <div className="py-1">
        <SettingRow icon={<Languages size={18} />} title={s.settingsLanguage} description={s.settingsLanguageDescription}>
          <StudioSegmented<'zh-CN' | 'en-US'>
            size="sm"
            value={language}
            onChange={(value) => setLanguage(value)}
            options={[
              { value: 'zh-CN', label: '简体中文' },
              { value: 'en-US', label: 'English' },
            ]}
          />
        </SettingRow>
      </div>

      {onOpenAppearance && (
        <>
          <SettingsDivider />
          <div className="py-1">
            <SettingRow
              icon={<Palette size={18} />}
              title={s.settingsAppearanceManageThemes}
              description={s.settingsAppearanceManageThemesDesc}
            >
              <div className="flex items-center gap-2">
                <span className="rounded-full border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-variant)]/55 px-2.5 py-0.5 text-[11px] font-medium text-[var(--md-sys-color-on-surface-variant)]">
                  {currentThemeName}
                </span>
                <StudioButton size="xs" variant="tonal" onClick={onOpenAppearance}>
                  {s.settingsAppearanceOpenTab}
                  <ChevronRight size={13} />
                </StudioButton>
              </div>
            </SettingRow>
          </div>
        </>
      )}

      <SettingsDivider />

      <SettingRow icon={<Zap size={18} />} title={s.settingsReduceMotion} description={s.settingsReduceMotionDescription}>
        <StudioSwitch
          checked={reduceMotion}
          onChange={(checked) => {
            setReduceMotion(checked);
            onUpdateConfig({ reduce_motion: checked });
          }}
        />
      </SettingRow>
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

      <SettingRow
        icon={<Bell size={18} />}
        title={s.settingsDesktopNotifications}
        description={s.settingsDesktopNotificationsDesc}
      >
        <StudioSwitch
          checked={config?.desktop_notifications_enabled !== false}
          onChange={(checked) => onUpdateConfig({ desktop_notifications_enabled: checked })}
        />
      </SettingRow>
    </SettingsCard>
  );
}
