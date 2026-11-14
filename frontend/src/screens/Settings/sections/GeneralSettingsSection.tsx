import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { clsx } from 'clsx';
import {
  Settings as SettingsIcon,
  Palette,
  Languages,
  Sparkles,
  Users,
  RefreshCw,
  Monitor,
  ChevronDown,
  Zap,
  Bell,
  Activity,
  LayoutDashboard,
  Sliders,
  Radio,
  Clock,
  Gauge,
} from 'lucide-react';
import type { AppConfig } from '../../../types';
import type { TrayTitleConfig } from '../../../mygo';
import { StudioBrandMark } from '../../../components/StudioBrandMark';
import { useTranslation } from '../../../i18n';
import { useThemeStore } from '../../../stores/useThemeStore';
import type { ThemePaletteId } from '../../../theme/tokens';
import { Palettes } from '../../../theme/palettes';
import { SettingRow, SettingsCard, SettingsDivider } from '../components/SettingRow';
import { StudioSegmented } from '../../../components/StudioSegmented';
import { StudioSwitch } from '../../../components/StudioSwitch';
import { StudioTooltip } from '../../../components/StudioTooltip';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
  StudioMenuSectionLabel,
} from '../../../components/StudioMenu';
import {
  DEFAULT_AUTO_TITLE_MODEL_OPTION,
  type TitleModelOptionFallback,
} from './titleModelOptions';
import { StudioApi } from '../../../ipc/bindings';


/** 宿主路径键（1:1 对齐 CMP `config.customHostPaths` 的四个键）。 */
export const HOST_PATH_KEYS = ['ide', 'app', 'extension', 'cli'] as const;
export type HostPathKey = (typeof HOST_PATH_KEYS)[number];

/** 主题调色板选项：白曜 / 赤霞 / 绿岚 / 蓝海。 */
const PALETTE_IDS: ThemePaletteId[] = ['white', 'red', 'green', 'blue'];

export interface GeneralSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
  onConfigureHostPath?: (key: HostPathKey, dialogTitle: string) => void;
}

/**
 * 常规偏好分区（1:1 对齐 CMP `GeneralSettingsSection.kt`，372 行）。
 *
 * 两张卡片：
 * 1. 通用偏好 —— 界面语言、外观主题、配色方案、减少动态效果、会话标题提炼模型、自动检查更新；
 * 2. 账号与应用设置 —— 宿主安装路径。
 *
 * 所有分段选择器统一使用 28px 高度，与 CMP `StudioSegmentedControl(height = 28.dp)` 对齐。
 */
export const GeneralSettingsSection: React.FC<GeneralSettingsSectionProps> = ({
  config,
  onUpdateConfig,
  onConfigureHostPath,
}) => {
  const { t, s, language } = useTranslation();
  const { themeMode, palette, reduceMotion, setThemeMode, setPalette, setLanguage, setReduceMotion } =
    useThemeStore();
  const [modelMenuOpen, setModelMenuOpen] = useState(false);

  const currentModel = (config?.ai_title_model as string) || '';
  const autoOptionLabel = language === 'zh-CN' ? '自动选择推荐模型' : 'Auto (Recommended)';
  const autoOptionGroup = language === 'zh-CN' ? '推荐' : 'Recommended';

  // 标题模型来自后端动态目录 RPC；首项为「自动选择推荐模型（跟随目录推荐）」
  const [titleModelOptions, setTitleModelOptions] = useState<TitleModelOptionFallback[]>([
    {
      ...DEFAULT_AUTO_TITLE_MODEL_OPTION,
      displayName: autoOptionLabel,
      groupName: autoOptionGroup,
    },
  ]);

  useEffect(() => {
    StudioApi.getAiTitleModelOptions()
      .then((options) => {
        const dynamicList: TitleModelOptionFallback[] = [
          {
            ...DEFAULT_AUTO_TITLE_MODEL_OPTION,
            displayName: autoOptionLabel,
            groupName: autoOptionGroup,
          },
          ...options.map((option) => ({
            id: option.id,
            displayName: option.display_name || option.id,
            groupName: option.group_name || 'Gemini',
            variantLabel: option.variant_label,
          })),
        ];
        setTitleModelOptions(dynamicList);
      })
      .catch(() => {});
  }, [autoOptionGroup, autoOptionLabel]);

  const modelGroups = useMemo(() => {
    const groups = new Map<string, TitleModelOptionFallback[]>();
    for (const option of titleModelOptions) {
      const bucket = groups.get(option.groupName);
      if (bucket) bucket.push(option);
      else groups.set(option.groupName, [option]);
    }
    return Array.from(groups.entries());
  }, [titleModelOptions]);

  const currentModelOption = titleModelOptions.find((option) => option.id === currentModel);


  const customHostPaths = (config?.custom_host_paths ?? {}) as Record<string, string | undefined>;

  const trayConfig: TrayTitleConfig = useMemo(() => ({
    show_only_icon: false,
    show_active_sessions: true,
    show_avg_duration: false,
    show_tps: false,
    show_latest_model: false,
    style: 'compact',
    ...(config?.tray_config || {}),
  }), [config?.tray_config]);

  const handleUpdateTrayConfig = useCallback((patch: Partial<TrayTitleConfig>) => {
    const next: TrayTitleConfig = { ...trayConfig, ...patch };
    onUpdateConfig({ tray_config: next });
  }, [onUpdateConfig, trayConfig]);

  const previewText = useMemo(() => {
    if (trayConfig.show_only_icon) return '';
    const isLabeled = trayConfig.style === 'labeled';
    const isZh = language === 'zh-CN';
    const parts: string[] = [];
    if (trayConfig.show_active_sessions) parts.push(isLabeled ? (isZh ? '会话 1' : 'SES 1') : '1');
    if (trayConfig.show_avg_duration) parts.push(isLabeled ? (isZh ? '耗时 1.25s' : 'LAT 1.25s') : '1.25s');
    if (trayConfig.show_tps) parts.push(isLabeled ? 'TPS 45.2' : '45.2t/s');
    if (trayConfig.show_latest_model) {
      const sampleModel = currentModel || (language === 'zh-CN' ? '自动模型' : 'auto-model');
      parts.push(sampleModel);
    }
    return parts.join(' · ');
  }, [language, trayConfig]);

  return (
    <div className="flex w-full flex-col gap-4">
      {/* ── 卡片 1：通用偏好 ── */}
      <SettingsCard title={s.settingsGeneral} icon={<SettingsIcon size={18} />}>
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
                        backgroundColor: isSelected && paletteId !== 'white' ? '#FFFFFF' : definition.previewColor,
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

        <SettingsDivider />

        {/* 会话标题提炼模型（限定官方 Gemini 模型） */}
        <div className="py-1">
          <SettingRow
            icon={<Sparkles size={18} />}
            title={s.settingsAiTitleModel}
            description={s.settingsAiTitleModelDescription}
          >
            <div className="relative w-[248px]">
              <button
                type="button"
                onClick={() => setModelMenuOpen((open) => !open)}
                className={clsx(
                  'flex h-8 w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-2.5 transition-colors',
                  modelMenuOpen
                    ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-surface-container-high)]'
                    : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_55%,transparent)] hover:bg-[var(--md-sys-color-surface-container-high)]'
                )}
              >
                <span className="flex min-w-0 items-center gap-1.5">
                  <Sparkles size={12} className="shrink-0 text-[var(--md-sys-color-primary)]" />
                  <span className="truncate text-xs text-[var(--md-sys-color-on-surface)]">
                    {currentModelOption?.displayName || currentModel}
                  </span>
                </span>
                <ChevronDown
                  size={13}
                  className={clsx(
                    'shrink-0 text-[var(--md-sys-color-on-surface-variant)] transition-transform',
                    modelMenuOpen && 'rotate-180'
                  )}
                />
              </button>

              <StudioDropdownMenu
                open={modelMenuOpen}
                onClose={() => setModelMenuOpen(false)}
                align="right"
                minWidth={248}
                maxHeight={300}
              >
                {modelGroups.map(([groupName, models], groupIndex) => (
                  <div key={groupName}>
                    {groupIndex > 0 && <StudioMenuDivider />}
                    <StudioMenuSectionLabel text={groupName} />
                    {models.map((option) => (
                      <StudioDropdownMenuItem
                        key={option.id}
                        text={option.displayName}
                        isSelected={currentModel === option.id}
                        showCheckSlot
                        onClick={() => {
                          onUpdateConfig({ ai_title_model: option.id });
                          setModelMenuOpen(false);
                        }}
                      />
                    ))}
                  </div>
                ))}
              </StudioDropdownMenu>
            </div>
          </SettingRow>
        </div>

        <SettingsDivider />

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
            '账号切换等后台操作完成后，弹出系统级通知提醒'
          }
        >
          <StudioSwitch
            checked={config?.desktop_notifications_enabled !== false}
            onChange={(checked) => onUpdateConfig({ desktop_notifications_enabled: checked })}
          />
        </SettingRow>
      </SettingsCard>

      {/* ── 卡片 2：状态栏显示 ── */}
      <SettingsCard title={t('settingsTrayCardTitle')} icon={<Activity size={18} />}>
        {/* 仅显示图标 */}
        <SettingRow
          icon={<LayoutDashboard size={18} />}
          title={t('settingsTrayOnlyIcon')}
          description={t('settingsTrayOnlyIconDesc')}
        >
          <StudioSwitch
            checked={!!trayConfig.show_only_icon}
            onChange={(checked) => handleUpdateTrayConfig({ show_only_icon: checked })}
          />
        </SettingRow>

        {!trayConfig.show_only_icon && (
          <>
            <SettingsDivider />

            {/* 效果实时预览条 */}
            <div className="py-2 flex items-center justify-between gap-4">
              <div className="flex flex-col gap-0.5">
                <span className="text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
                  {t('settingsTrayPreviewTitle')}
                </span>
                <span className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
                  {t('settingsTrayPreviewDesc')}
                </span>
              </div>
              <div
                className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md text-xs font-mono font-medium shadow-2xs select-none"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 70%, transparent)',
                  border: '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
                }}
              >
                <StudioBrandMark className="w-3.5 h-3.5 shrink-0" />
                <span
                  className="w-1.5 h-1.5 rounded-full shrink-0"
                  style={{ backgroundColor: 'var(--studio-badge-success-dot, #065F46)' }}
                />
                <span className="text-[var(--studio-text-primary)]">
                  {previewText || t('settingsTrayPreviewEmpty')}
                </span>
              </div>
            </div>

            <SettingsDivider />

            {/* 排布风格 */}
            <SettingRow
              icon={<Sliders size={18} />}
              title={t('settingsTrayStyle')}
              description={t('settingsTrayStyleDesc')}
            >
              <StudioSegmented<'compact' | 'labeled'>
                size="sm"
                value={trayConfig.style === 'labeled' ? 'labeled' : 'compact'}
                onChange={(style) => handleUpdateTrayConfig({ style })}
                options={[
                  { value: 'compact', label: t('settingsTrayStyleCompact') },
                  { value: 'labeled', label: t('settingsTrayStyleLabeled') },
                ]}
              />
            </SettingRow>

            <SettingsDivider />

            {/* 活跃会话数 */}
            <SettingRow
              icon={<Radio size={18} />}
              title={t('settingsTrayActiveSessions')}
              description={t('settingsTrayActiveSessionsDesc')}
            >
              <StudioSwitch
                checked={trayConfig.show_active_sessions !== false}
                onChange={(checked) => handleUpdateTrayConfig({ show_active_sessions: checked })}
              />
            </SettingRow>

            <SettingsDivider />

            {/* 今日平均响应耗时 */}
            <SettingRow
              icon={<Clock size={18} />}
              title={t('settingsTrayAvgDuration')}
              description={t('settingsTrayAvgDurationDesc')}
            >
              <StudioSwitch
                checked={!!trayConfig.show_avg_duration}
                onChange={(checked) => handleUpdateTrayConfig({ show_avg_duration: checked })}
              />
            </SettingRow>

            <SettingsDivider />

            {/* 输出吞吐速率 TPS */}
            <SettingRow
              icon={<Gauge size={18} />}
              title={t('settingsTrayTps')}
              description={t('settingsTrayTpsDesc')}
            >
              <StudioSwitch
                checked={!!trayConfig.show_tps}
                onChange={(checked) => handleUpdateTrayConfig({ show_tps: checked })}
              />
            </SettingRow>

            <SettingsDivider />

            {/* 最新使用模型 */}
            <SettingRow
              icon={<Sparkles size={18} />}
              title={t('settingsTrayLatestModel')}
              description={t('settingsTrayLatestModelDesc')}
            >
              <StudioSwitch
                checked={!!trayConfig.show_latest_model}
                onChange={(checked) => handleUpdateTrayConfig({ show_latest_model: checked })}
              />
            </SettingRow>
          </>
        )}
      </SettingsCard>

      {/* ── 卡片 3：账号与应用设置 ── */}
      <SettingsCard title={s.settingsAccountAndAppCardTitle} icon={<Users size={18} />}>
        {onConfigureHostPath && (
          <>
            {/* 宿主路径配置 */}
            <div className="py-1">
              <SettingRow
                icon={<Monitor size={18} />}
                title={s.settingsHostPathsTitle}
                description={s.settingsHostPathsDesc}
              >
                <div
                  className="flex h-7 items-center gap-0.5 rounded-lg border p-0.5"
                  style={{
                    backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 55%, transparent)',
                    borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
                  }}
                >
                  {HOST_PATH_KEYS.map((key) => {
                    const customPath = customHostPaths[key];
                    const hasCustom = !!customPath && customPath.trim() !== '';
                    const shortLabel =
                      key === 'ide'
                        ? 'IDE'
                        : key === 'app'
                          ? 'App'
                          : key === 'extension'
                            ? 'VS Code'
                            : 'CLI';
                    const dialogTitle =
                      key === 'extension'
                        ? s.settingsHostPathDialogTitleExtension
                        : key === 'ide'
                          ? s.settingsHostPathDialogTitleIde
                          : key === 'app'
                            ? s.settingsHostPathDialogTitleApp
                            : s.settingsHostPathDialogTitleCli;
                    return (
                      <StudioTooltip
                        key={key}
                        text={hasCustom ? customPath! : t('settingsHostPathAuto', { title: shortLabel })}
                        position="above"
                      >
                        <button
                          type="button"
                          onClick={() => onConfigureHostPath(key, dialogTitle)}
                          className={clsx(
                            'h-full cursor-pointer rounded-md px-2.5 text-xs transition-colors',
                            hasCustom
                              ? 'border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] bg-[var(--md-sys-color-surface)] font-bold text-[var(--studio-text-accent)] shadow-xs'
                              : 'border border-transparent font-medium text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--md-sys-color-on-surface)]'
                          )}
                        >
                          {hasCustom
                            ? t('settingsHostPathCustom', { title: shortLabel })
                            : t('settingsHostPathAuto', { title: shortLabel })}
                        </button>
                      </StudioTooltip>
                    );
                  })}
                </div>
              </SettingRow>
            </div>
          </>
        )}
      </SettingsCard>
    </div>
  );
};
