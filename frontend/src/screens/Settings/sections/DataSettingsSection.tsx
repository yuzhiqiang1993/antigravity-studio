import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Database, Folder, FolderCog, Trash2, FileText, BarChart2, DollarSign, Pencil, RefreshCw, Tag } from 'lucide-react';
import type { AppConfig, ModelPricingOverride } from '../../../types';
import { useTranslation } from '../../../i18n';
import { SettingRow, SettingsCard, SettingsDivider } from '../../../components/SettingRow';
import { StudioSwitch } from '../../../components/StudioSwitch';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { formatBytes } from '../../../utils/format';
import { ModelPricingOverrideDialog } from '../../../components/ModelPricingOverrideDialog';
import { useModelStore } from '../../../stores/useModelStore';
import {
  stripProviderScopePrefix,
  summarizePricingOverride,
  type ModelPricingTarget,
} from '../../../domain/usage/pricingOverrideUtils';

export interface DataSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

export const DataSettingsSection: React.FC<DataSettingsSectionProps> = ({
  config,
  onUpdateConfig,
}) => {
  const { t, s } = useTranslation();

  const activityPersistence = config?.activity_persistence_enabled !== false;
  const collectNonChat = Boolean(config?.collect_non_chat_logs);
  const retentionDays = config?.activity_retention_days || 7;
  const customPricingPath = ((config as Record<string, unknown> | null)?.custom_pricing_path as string | null) || '';
  const pricingOverrides = (config?.pricing_overrides ?? {}) as Record<string, ModelPricingOverride>;
  const overrideEntries = useMemo(
    () => Object.entries(pricingOverrides).sort(([a], [b]) => a.localeCompare(b)),
    [pricingOverrides],
  );
  const [pricingDraft, setPricingDraft] = useState(customPricingPath);
  const [editingPricingTarget, setEditingPricingTarget] = useState<ModelPricingTarget | null>(null);
  const [dbSizeBytes, setDbSizeBytes] = useState<number>(0);

  useEffect(() => {
    setPricingDraft(customPricingPath);
  }, [customPricingPath]);

  const refreshDbSize = useCallback(async () => {
    const bytes = await StudioApi.getActivityDbSizeBytes();
    setDbSizeBytes(bytes);
  }, []);

  useEffect(() => {
    void refreshDbSize();
  }, [refreshDbSize]);

  const handleOpenDir = async () => {
    try {
      const dir = await StudioApi.getActivityDbDirectory();
      if (dir) {
        await StudioApi.revealInFileManager(dir);
      } else {
        notify.warning(s.settingsDataStorageUnavailable);
      }
    } catch (err: any) {
      notify.error(t('settingsDataOpenDirFailed', { error: err?.message || s.commonUnknownError }));
    }
  };

  const handleOpenConfigDir = async () => {
    try {
      const info = await StudioApi.getAppInfo();
      if (info?.data_dir) {
        await StudioApi.revealInFileManager(info.data_dir);
      } else {
        notify.warning(s.settingsDataStorageUnavailable);
      }
    } catch (err: any) {
      notify.error(t('settingsDataOpenDirFailed', { error: err?.message || s.commonUnknownError }));
    }
  };

  const handleClearLogs = () => {
    notify.confirm({
      title: s.settingsDataClearLogsConfirmTitle || '清空历史调用日志',
      message: s.settingsDataClearLogsConfirmMsg || '确定要清空全部本地历史日志与请求报文吗？此操作不可逆。',
      confirmLabel: s.commonClear || '清空',
      isDestructive: true,
      onConfirm: async () => {
        try {
          await StudioApi.clearLogs();
          notify.success(s.settingsDataClearLogsSuccess || '已清空全部调用日志');
          // 清空会触发 WAL checkpoint，体积需要重新采样才能反映真实占用
          void refreshDbSize();
        } catch (err: any) {
          notify.error(t('settingsDataClearLogsFailed', { error: err?.message || s.commonUnknownError }));
        }
      },
    });
  };

  const handleSavePricing = () => {
    onUpdateConfig({ custom_pricing_path: pricingDraft.trim() || null });
  };

  const handleClearPricing = () => {
    setPricingDraft('');
    onUpdateConfig({ custom_pricing_path: null });
  };

  return (
    <div className="flex w-full flex-col gap-4">
      {/* ── 卡片 1：数据存储与目录 ── */}
      <SettingsCard title={s.settingsStorageCardTitle || '数据存储'} icon={<Folder size={18} />}>
        <div className="py-1">
          <SettingRow
            icon={<FolderCog size={18} />}
            title={s.settingsConfigDir || '应用配置目录'}
            description={s.settingsDataConfigDirDesc}
          >
            <button
              type="button"
              onClick={handleOpenConfigDir}
              className="px-3.5 py-1.5 rounded-xl border text-xs font-bold cursor-pointer transition-colors"
              style={{
                borderColor: 'var(--md-sys-color-outline-variant)',
                color: 'var(--md-sys-color-on-surface)',
              }}
            >
              {s.settingsOpenDirectory || '打开目录'}
            </button>
          </SettingRow>
        </div>

        <SettingsDivider />

        <div className="py-1">
          <SettingRow
            icon={<Folder size={18} />}
            title={s.settingsActivityDbDirTitle || 'SQLite 本地数据库目录'}
            description={s.settingsStorageDescription || '存储所有调用审计日志、报文体与测速指标'}
          >
            <button
              type="button"
              onClick={handleOpenDir}
              className="px-3.5 py-1.5 rounded-xl border text-xs font-bold cursor-pointer transition-colors"
              style={{
                borderColor: 'var(--md-sys-color-outline-variant)',
                color: 'var(--md-sys-color-on-surface)',
              }}
            >
              {s.settingsOpenDirectory || '打开目录'}
            </button>
          </SettingRow>
        </div>

        <SettingsDivider />

        {/* 自定义费率文件：后端按路径热加载 LiteLLM pricing JSON */}
        <div className="py-1">
          <SettingRow
            icon={<DollarSign size={18} />}
            title={s.settingsDataPricingTitle}
            description={s.settingsDataPricingDesc}
          >
            <div className="flex items-center gap-1.5">
              <input
                type="text"
                value={pricingDraft}
                placeholder={s.settingsDataPricingSelected.replace('$file', '')}
                onChange={(e) => setPricingDraft(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && pricingDraft.trim() !== customPricingPath) handleSavePricing();
                }}
                className="h-8 w-[240px] rounded-lg border px-2.5 font-mono text-xs outline-none"
                style={{
                  borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
                  backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 55%, transparent)',
                  color: 'var(--md-sys-color-on-surface)',
                }}
              />
              <button
                type="button"
                onClick={handleSavePricing}
                disabled={pricingDraft.trim() === customPricingPath}
                className="h-8 rounded-lg px-3 text-xs font-semibold transition-opacity disabled:cursor-not-allowed disabled:opacity-40"
                style={{
                  backgroundColor: 'var(--md-sys-color-primary)',
                  color: 'var(--md-sys-color-on-primary)',
                }}
              >
                {s.commonSave}
              </button>
              {customPricingPath && (
                <button
                  type="button"
                  onClick={handleClearPricing}
                  className="h-8 rounded-lg border px-3 text-xs font-semibold"
                  style={{
                    borderColor: 'var(--md-sys-color-outline-variant)',
                    color: 'var(--md-sys-color-on-surface-variant)',
                  }}
                >
                  {s.commonReset}
                </button>
              )}
            </div>
          </SettingRow>
        </div>

        <SettingsDivider />

        {/* 模型计费覆盖规则：查看、修改或清理已保存的关联/自定义/免费计费规则 */}
        <div className="py-1 space-y-2.5">
          <SettingRow
            icon={<Tag size={18} />}
            title={s.usagePricingOverridesTitle}
            description={s.usagePricingOverridesDesc}
          >
            <span
              className="px-2.5 py-1 rounded-full text-xs font-semibold"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 70%, transparent)',
                color: 'var(--md-sys-color-on-surface-variant)',
              }}
            >
              {overrideEntries.length > 0
                ? t('usagePricingOverridesCount', { count: overrideEntries.length })
                : s.usagePricingOverridesEmpty}
            </span>
          </SettingRow>

          {overrideEntries.length > 0 && (
            <div
              className="rounded-xl border divide-y overflow-hidden"
              style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
            >
              {overrideEntries.map(([ruleKey, ov]) => {
                const displayModel = stripProviderScopePrefix(ruleKey);
                const summary = summarizePricingOverride(ov, {
                  aliasSummary: s.usagePricingRuleAliasSummary,
                  freeSummary: s.usagePricingRuleFreeSummary,
                  customSummary: s.usagePricingBadgeCustom,
                });
                return (
                  <div
                    key={ruleKey}
                    className="flex items-center justify-between gap-3 px-3.5 py-2 text-xs"
                  >
                    <div className="min-w-0">
                      <div className="font-mono font-semibold text-[var(--md-sys-color-on-surface)] truncate" title={ruleKey}>
                        {displayModel}
                      </div>
                      <div className="font-mono text-[11px] text-[var(--md-sys-color-on-surface-variant)] truncate">
                        {summary}
                      </div>
                    </div>
                    <div className="flex items-center gap-1 shrink-0">
                      <button
                        type="button"
                        onClick={() =>
                          setEditingPricingTarget({
                            title: displayModel,
                            modelId: displayModel,
                            targetKey: ruleKey,
                            overrideKey: ruleKey,
                          })
                        }
                        className="p-1.5 rounded-lg text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--md-sys-color-primary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] transition-colors cursor-pointer"
                        title={s.usagePricingEditTooltip}
                      >
                        <Pencil size={13} />
                      </button>
                      <button
                        type="button"
                        onClick={async () => {
                          try {
                            await StudioApi.setModelPricingOverride(ruleKey, null);
                            await useModelStore.getState().fetchConfig();
                            notify.success(s.usagePricingResetSuccess);
                          } catch (err: any) {
                            notify.error(t('usagePricingSaveFailed', { error: err?.message || s.commonUnknownError }));
                          }
                        }}
                        className="p-1.5 rounded-lg text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--md-sys-color-error)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-error)_10%,transparent)] transition-colors cursor-pointer"
                        title={s.usagePricingResetDefault}
                      >
                        <Trash2 size={13} />
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </SettingsCard>

      {/* ── 卡片 2：审计与日志治理 ── */}
      <SettingsCard title={s.settingsUsageAndLogsTitle || '用量与日志'} icon={<Database size={18} />}>
        {/* 收集非会话接口日志 */}
        <div className="py-1">
          <SettingRow
            icon={<FileText size={18} />}
            title={s.settingsCollectNonChatLogs || '收集非会话接口日志'}
            description={s.settingsCollectNonChatLogsDesc || s.settingsDataCollectNonChatDesc}
          >
            <StudioSwitch
              checked={collectNonChat}
              onChange={(checked) => onUpdateConfig({ collect_non_chat_logs: checked })}
            />
          </SettingRow>
        </div>

        <SettingsDivider />

        {/* 日志持久化开关 */}
        <div className="py-1">
          <SettingRow
            icon={<BarChart2 size={18} />}
            title={s.settingsActivityPersistenceTitle || '启用本地历史持久化'}
            description={s.settingsActivityPersistenceDesc || s.settingsDataPersistenceDesc}
          >
            <StudioSwitch
              checked={activityPersistence}
              onChange={(checked) => onUpdateConfig({ activity_persistence_enabled: checked })}
            />
          </SettingRow>
        </div>

        {activityPersistence && (
          <>
            <SettingsDivider />
            <div className="py-1">
              <SettingRow
                icon={<Database size={18} />}
                title={s.settingsActivityRetentionTitle || '日志最多保留天数'}
                description={s.settingsActivityRetentionDesc.replace('$databaseSize', formatBytes(dbSizeBytes))}
              >
                <div className="flex items-center gap-1.5">
                  {[3, 7, 14, 30].map((days) => {
                    const isSelected = retentionDays === days;
                    return (
                      <button
                        key={days}
                        type="button"
                        onClick={() => onUpdateConfig({ activity_retention_days: days })}
                        className="h-[30px] cursor-pointer rounded-lg border px-3 text-xs font-bold transition-colors"
                        style={{
                          backgroundColor: isSelected
                            ? 'var(--md-sys-color-primary)'
                            : 'color-mix(in srgb, var(--md-sys-color-surface) 92%, transparent)',
                          borderColor: isSelected
                            ? 'var(--md-sys-color-primary)'
                            : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
                          color: isSelected
                            ? 'var(--md-sys-color-on-primary)'
                            : 'var(--md-sys-color-on-surface)',
                        }}
                      >
                        {days} 天
                      </button>
                    );
                  })}
                  <button
                    type="button"
                    onClick={() => void refreshDbSize()}
                    title={s.commonReload || '刷新'}
                    className="flex h-[30px] w-[30px] items-center justify-center rounded-lg border cursor-pointer"
                    style={{
                      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
                      color: 'var(--md-sys-color-on-surface-variant)',
                    }}
                  >
                    <RefreshCw size={12} />
                  </button>
                  <button
                    type="button"
                    onClick={handleClearLogs}
                    className="ml-1 flex h-[30px] items-center gap-1 rounded-lg border px-3 text-xs font-bold cursor-pointer"
                    style={{
                      borderColor: 'color-mix(in srgb, var(--md-sys-color-error) 45%, transparent)',
                      color: 'var(--md-sys-color-error)',
                    }}
                  >
                    <Trash2 size={12} />
                    <span>{s.settingsDataClearLogs || s.commonClear || '清空日志'}</span>
                  </button>
                </div>
              </SettingRow>
            </div>
          </>
        )}
      </SettingsCard>

      <ModelPricingOverrideDialog
        open={editingPricingTarget !== null}
        target={editingPricingTarget}
        pricingOverrides={pricingOverrides}
        onDismiss={() => setEditingPricingTarget(null)}
        onSaved={async () => {
          await useModelStore.getState().fetchConfig();
        }}
      />
    </div>
  );
};
