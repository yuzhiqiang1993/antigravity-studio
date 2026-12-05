import React, { useCallback, useEffect, useState } from 'react';
import { Database, Folder, Trash2, FileText, BarChart2, RefreshCw } from 'lucide-react';
import type { AppConfig, ModelPricingOverride } from '../../../types';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { SettingRow, SettingsCard, SettingsDivider } from '../../../components/ui/SettingRow';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { formatBytes } from '../../../utils/format';
import { ModelPricingOverrideDialog } from '../../../components/shared/ModelPricingOverrideDialog';
import { useConfigStore } from '../../../stores/useConfigStore';
import { type ModelPricingTarget } from '../../../domain/usage/pricingOverrideUtils';
import { StorageDirectories } from './StorageDirectories';
import { PricingFileSetting, PricingOverrideSettings } from './PricingSettings';

export interface DataSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

export const DataSettingsSection: React.FC<DataSettingsSectionProps> = ({
  config,
  onUpdateConfig,
}) => {
  const { s } = useTranslation();

  const pricingOverrides = (config?.pricing_overrides ?? {}) as Record<string, ModelPricingOverride>;
  const [editingPricingTarget, setEditingPricingTarget] = useState<ModelPricingTarget | null>(null);

  return (
    <div className="flex w-full flex-col gap-4">
      {/* ── 卡片 1：数据存储与目录 ── */}
      <SettingsCard title={s.settingsStorageCardTitle || '数据存储'} icon={<Folder size={18} />}>
        <StorageDirectories />

        <SettingsDivider />

        {/* 自定义费率文件：后端按路径热加载 LiteLLM pricing JSON */}
        <PricingFileSetting config={config} onUpdateConfig={onUpdateConfig} />

        <SettingsDivider />

        {/* 模型计费覆盖规则：查看、修改或清理已保存的关联/自定义/免费计费规则 */}
        <PricingOverrideSettings pricingOverrides={pricingOverrides} setEditingPricingTarget={setEditingPricingTarget} />
      </SettingsCard>

      {/* ── 卡片 2：审计与日志治理 ── */}
      <ActivityLogSettings config={config} onUpdateConfig={onUpdateConfig} />

      <ModelPricingOverrideDialog
        open={editingPricingTarget !== null}
        target={editingPricingTarget}
        pricingOverrides={pricingOverrides}
        onDismiss={() => setEditingPricingTarget(null)}
        onSaved={async () => {
          await useConfigStore.getState().fetchConfig();
        }}
      />
    </div>
  );
};

interface LogRetentionSettingProps {
  dbSizeBytes: number;
  retentionDays: number;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
  refreshDbSize: () => Promise<void>;
  handleClearLogs: () => void;
}

function LogRetentionSetting({
  dbSizeBytes,
  retentionDays,
  onUpdateConfig,
  refreshDbSize,
  handleClearLogs,
}: LogRetentionSettingProps) {
  const { s } = useTranslation();

  return (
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
  );
}

function useActivityLogStorage() {
  const { t, s } = useTranslation();
  const [dbSizeBytes, setDbSizeBytes] = useState<number>(0);

  const refreshDbSize = useCallback(async () => {
    const bytes = await StudioApi.getActivityDbSizeBytes();
    setDbSizeBytes(bytes);
  }, []);

  useEffect(() => {
    void refreshDbSize();
  }, [refreshDbSize]);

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
        } catch (err: unknown) {
          notify.error(t('settingsDataClearLogsFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
        }
      },
    });
  };

  return { dbSizeBytes, refreshDbSize, handleClearLogs };
}

interface ActivityLogSettingsProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

function ActivityLogSettings({ config, onUpdateConfig }: ActivityLogSettingsProps) {
  const { s } = useTranslation();
  const activityPersistence = config?.activity_persistence_enabled !== false;
  const collectNonChat = Boolean(config?.collect_non_chat_logs);
  const retentionDays = config?.activity_retention_days || 7;

  const { dbSizeBytes, refreshDbSize, handleClearLogs } = useActivityLogStorage();

  return (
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
          <LogRetentionSetting
            dbSizeBytes={dbSizeBytes}
            retentionDays={retentionDays}
            onUpdateConfig={onUpdateConfig}
            refreshDbSize={refreshDbSize}
            handleClearLogs={handleClearLogs}
          />
        </>
      )}
    </SettingsCard>
  );
}
