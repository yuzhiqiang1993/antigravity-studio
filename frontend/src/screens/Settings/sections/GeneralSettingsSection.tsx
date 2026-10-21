import React, { useEffect, useMemo, useState } from 'react';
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
  Check,
  Zap,
} from 'lucide-react';
import type { AppConfig } from '../../../types';
import { useTranslation } from '../../../i18n';
import { useThemeStore } from '../../../stores/useThemeStore';
import type { ThemePaletteId } from '../../../theme/tokens';
import { Palettes } from '../../../theme/palettes';
import { SettingRow, SettingsCard, SettingsDivider } from '../components/SettingRow';
import { StudioSegmented } from '../../../components/StudioSegmented';
import { StudioSwitch } from '../../../components/StudioSwitch';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { FALLBACK_TITLE_MODEL_OPTIONS, type TitleModelOptionFallback } from './titleModelOptions';
import { StudioApi } from '../../../ipc/bindings';

export { OFFICIAL_TITLE_MODELS } from './titleModelOptions';

/** 切号默认目标应用（1:1 对齐 CMP `DefaultSwitchTarget`）。 */
export type DefaultSwitchTarget = 'all' | 'ide_only' | 'app_cli_only' | 'remember_last';

/** 宿主路径键（1:1 对齐 CMP `config.customHostPaths` 的四个键）。 */
export const HOST_PATH_KEYS = ['ide', 'app', 'extension', 'cli'] as const;
export type HostPathKey = (typeof HOST_PATH_KEYS)[number];

/** 按世代与类型分组（1:1 对齐 CMP GeneralSettingsSection 的 `modelGroups` 分组规则）。 */
export function groupTitleModels(models: string[]): [string, string[]][] {
  const groups = new Map<string, string[]>();
  for (const modelId of models) {
    const groupName = modelId.startsWith('gemini-3.8')
      ? 'Gemini 3.8 Flash'
      : modelId.startsWith('gemini-3.7')
        ? 'Gemini 3.7 Flash'
        : modelId.startsWith('gemini-3.6')
          ? 'Gemini 3.6 Flash'
          : modelId.startsWith('gemini-3.1')
            ? 'Gemini 3.1 Pro'
            : 'Gemini';
    const bucket = groups.get(groupName);
    if (bucket) bucket.push(modelId);
    else groups.set(groupName, [modelId]);
  }
  return [...groups.entries()];
}

/** 主题调色板选项（完整对齐 CMP 8 大核心预设）。 */
const PALETTE_IDS: ThemePaletteId[] = [
  'white',
  'red',
  'orange',
  'amber',
  'green',
  'teal',
  'blue',
  'purple',
];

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
 * 2. 账号与应用设置 —— 切号默认目标应用、宿主安装路径。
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

  const currentModel = (config?.ai_title_model as string) || 'gemini-3.8-flash-high';
  // 标题模型来自模型目录（与会话弹窗同源），目录未就绪时回退到 CMP 的官方默认项
  const [titleModelOptions, setTitleModelOptions] = useState<TitleModelOptionFallback[]>(FALLBACK_TITLE_MODEL_OPTIONS);
  useEffect(() => {
    StudioApi.getAiTitleModelOptions()
      .then((options) => {
        if (options.length > 0) {
          setTitleModelOptions(
            options.map((option) => ({
              id: option.id,
              displayName: option.display_name || option.id,
              groupName: option.group_name || 'Gemini',
            }))
          );
        }
      })
      .catch(() => {});
  }, []);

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

  const currentTarget = ((config?.default_switch_target as string) || 'all') as DefaultSwitchTarget;
  const customHostPaths = (config?.custom_host_paths ?? {}) as Record<string, string | undefined>;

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

        {/* 配色方案 (赤橙黄绿青蓝紫 + 极简纯白) */}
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
                const isSelected =
                  palette === paletteId ||
                  (paletteId === 'purple' && (palette as string) === 'dawn') ||
                  (paletteId === 'blue' && (palette as string) === 'deep_ocean') ||
                  (paletteId === 'white' && !palette);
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

              {modelMenuOpen && (
                <>
                  <div className="fixed inset-0 z-40" onClick={() => setModelMenuOpen(false)} />
                  <div
                    className="studio-dialog-enter absolute right-0 top-[34px] z-50 max-h-[300px] w-[248px] overflow-y-auto rounded-xl border py-1 shadow-lg"
                    style={{
                      backgroundColor: 'var(--md-sys-color-surface-container-high)',
                      borderColor: 'var(--md-sys-color-outline-variant)',
                    }}
                  >
                    {modelGroups.map(([groupName, models], groupIndex) => (
                      <div key={groupName}>
                        {groupIndex > 0 && (
                          <div
                            className="my-1 h-px w-full"
                            style={{ backgroundColor: 'var(--md-sys-color-outline-variant)' }}
                          />
                        )}
                        <div className="px-3 py-1 text-[10px] font-bold uppercase tracking-wider text-[var(--md-sys-color-on-surface-variant)]">
                          {groupName}
                        </div>
                        {models.map((option) => {
                          const isSelected = currentModel === option.id;
                          return (
                            <button
                              key={option.id}
                              type="button"
                              onClick={() => {
                                onUpdateConfig({ ai_title_model: option.id });
                                setModelMenuOpen(false);
                              }}
                              className={clsx(
                                'flex w-full cursor-pointer items-center gap-2 px-3 py-1.5 text-left text-xs transition-colors',
                                isSelected
                                  ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_12%,transparent)] font-semibold text-[var(--md-sys-color-primary)]'
                                  : 'text-[var(--md-sys-color-on-surface)] hover:bg-[var(--md-sys-color-surface-container-highest)]'
                              )}
                            >
                              <span className="w-3.5 shrink-0">
                                {isSelected && <Check size={12} />}
                              </span>
                              <span className="truncate">{option.displayName}</span>
                            </button>
                          );
                        })}
                      </div>
                    ))}
                  </div>
                </>
              )}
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
      </SettingsCard>

      {/* ── 卡片 2：账号与应用设置 ── */}
      <SettingsCard title={s.settingsAccountAndAppCardTitle} icon={<Users size={18} />}>
        {/* 切号默认目标应用 */}
        <div className="py-1">
          <SettingRow
            icon={<Users size={18} />}
            title={s.settingsDefaultSwitchTargetTitle}
            description={s.settingsDefaultSwitchTargetDesc}
          >
            <StudioSegmented<DefaultSwitchTarget>
              size="sm"
              value={currentTarget}
              onChange={(value) => onUpdateConfig({ default_switch_target: value })}
              options={[
                { value: 'all', label: s.settingsDefaultSwitchTargetAll },
                { value: 'ide_only', label: s.settingsDefaultSwitchTargetIdeOnly },
                { value: 'app_cli_only', label: s.settingsDefaultSwitchTargetAppCliOnly },
                { value: 'remember_last', label: s.settingsDefaultSwitchTargetRemember },
              ]}
            />
          </SettingRow>
        </div>

        {onConfigureHostPath && (
          <>
            <SettingsDivider />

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
                              ? 'border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] bg-[var(--md-sys-color-surface)] font-bold text-[var(--md-sys-color-primary)] shadow-xs'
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
