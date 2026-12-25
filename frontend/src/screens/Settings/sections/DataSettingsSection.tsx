import React, { useCallback, useEffect, useState } from 'react';
import { Database, Folder, Trash2, FileText, BarChart2, RefreshCw, Share2 } from 'lucide-react';
import type { AppConfig, ModelPricingOverride } from '../../../types';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import {
  SettingRow,
  SettingsDivider,
  SettingsPanel,
  SettingTile,
} from '../../../components/ui/SettingRow';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { formatBytes } from '../../../utils/format';
import { ModelPricingOverrideDialog } from '../../../components/shared/ModelPricingOverrideDialog';
import { useConfigStore } from '../../../stores/useConfigStore';
import { useUsageStore } from '../../../stores/useUsageStore';
import { type ModelPricingTarget } from '../../../domain/usage/pricingOverrideUtils';
import { StorageDirectories } from './StorageDirectories';
import { PricingFileSetting, PricingOverrideSettings } from './PricingSettings';

const DEFAULT_RETENTION_DAYS = 7;
const RETENTION_DAY_OPTIONS = [3, DEFAULT_RETENTION_DAYS, 14, 30];

interface DataSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => Promise<boolean> | void;
}

export const DataSettingsSection: React.FC<DataSettingsSectionProps> = ({
  config,
  onUpdateConfig,
}) => {
  const { s } = useTranslation();

  const pricingOverrides = (config?.pricing_overrides ?? {}) as Record<string, ModelPricingOverride>;
  const [editingPricingTarget, setEditingPricingTarget] = useState<ModelPricingTarget | null>(null);

  return (
    <>
      <div className="flex w-full flex-col gap-4">
        {/* ── 面板 1：数据存储与计费规则 ── */}
        <SettingsPanel
          title={s.settingsStorageCardTitle}
          icon={<Folder size={15} />}
          bodyClassName="gap-4"
        >
          <StorageDirectories />

          <SettingsDivider />

          {/* 自定义费率文件：后端按路径热加载 LiteLLM pricing JSON */}
          <PricingFileSetting config={config} onUpdateConfig={onUpdateConfig} />

          <SettingsDivider />

          {/* 模型计费覆盖规则：查看、修改或清理已保存的关联/自定义/免费计费规则 */}
          <PricingOverrideSettings pricingOverrides={pricingOverrides} setEditingPricingTarget={setEditingPricingTarget} />
        </SettingsPanel>

        {/* ── 面板 2：审计与日志治理 ── */}
        <ActivityLogSettings config={config} onUpdateConfig={onUpdateConfig} />
      </div>

      <ModelPricingOverrideDialog
        open={editingPricingTarget !== null}
        target={editingPricingTarget}
        pricingOverrides={pricingOverrides}
        onDismiss={() => setEditingPricingTarget(null)}
        onSaved={async () => {
          await useConfigStore.getState().fetchConfig();
        }}
      />
    </>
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
  const { s, t } = useTranslation();

  return (
    <SettingRow
      icon={<Database size={16} />}
      title={s.settingsActivityRetentionTitle}
      description={t('settingsActivityRetentionDesc', { databaseSize: formatBytes(dbSizeBytes) })}
    >
      <div className="flex max-w-full flex-wrap items-center justify-end gap-2">
        <StudioSegmented<number>
          size="sm"
          value={retentionDays}
          onChange={(days) => onUpdateConfig({ activity_retention_days: days })}
          options={RETENTION_DAY_OPTIONS.map((days) => ({
            value: days,
            label: t('formatCountdownDays', { days }),
          }))}
        />
        <button
          type="button"
          onClick={() => void refreshDbSize()}
          title={s.commonReload}
          aria-label={s.commonReload}
          className="flex h-8 w-8 items-center justify-center rounded-lg border cursor-pointer transition-[border-color,color] duration-150 hover:border-[var(--md-sys-color-primary)] hover:text-[var(--studio-text-accent)]"
          style={{
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
            color: 'var(--md-sys-color-on-surface-variant)',
          }}
        >
          <RefreshCw size={13} />
        </button>
        <button
          type="button"
          onClick={handleClearLogs}
          className="flex h-8 items-center gap-1.5 rounded-lg border px-3 text-[12px] font-semibold cursor-pointer transition-[background-color] duration-150 hover:bg-[var(--studio-badge-error-bg)]"
          style={{
            borderColor: 'color-mix(in srgb, var(--md-sys-color-error) 45%, transparent)',
            color: 'var(--md-sys-color-error)',
          }}
        >
          <Trash2 size={13} />
          <span>{s.settingsDataClearLogs}</span>
        </button>
      </div>
    </SettingRow>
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
      title: s.settingsDataClearLogsConfirmTitle,
      message: s.settingsDataClearLogsConfirmMsg,
      confirmLabel: s.commonClear,
      isDestructive: true,
      onConfirm: async () => {
        try {
          await StudioApi.clearLogs();
          notify.success(s.settingsDataClearLogsSuccess);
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
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => Promise<boolean> | void;
}

function ActivityLogSettings({ config, onUpdateConfig }: ActivityLogSettingsProps) {
  const { s } = useTranslation();
  const activityPersistence = config?.activity_persistence_enabled !== false;
  const collectNonChat = Boolean(config?.collect_non_chat_logs);
  const communityShareEnabled = config?.community_quota_benchmark_share_enabled !== false;
  const retentionDays = config?.activity_retention_days || DEFAULT_RETENTION_DAYS;

  const { dbSizeBytes, refreshDbSize, handleClearLogs } = useActivityLogStorage();

  return (
    <SettingsPanel
      title={s.settingsUsageAndLogsTitle}
      icon={<Database size={15} />}
      bodyClassName="gap-4"
    >
      <div className="grid grid-cols-1 gap-3 @[820px]:grid-cols-2">
        <SettingTile
          icon={<FileText size={16} />}
          title={s.settingsCollectNonChatLogs}
          description={s.settingsCollectNonChatLogsDesc}
          active={collectNonChat}
        >
          <StudioSwitch
            checked={collectNonChat}
            onChange={(checked) => onUpdateConfig({ collect_non_chat_logs: checked })}
          />
        </SettingTile>

        <SettingTile
          icon={<BarChart2 size={16} />}
          title={s.settingsActivityPersistenceTitle}
          description={s.settingsActivityPersistenceDesc}
          active={activityPersistence}
        >
          <StudioSwitch
            checked={activityPersistence}
            onChange={(checked) => onUpdateConfig({ activity_persistence_enabled: checked })}
          />
        </SettingTile>
      </div>

      <SettingsDivider />

      <SettingRow
        icon={<Share2 size={16} />}
        title={s.settingsCommunityQuotaShareTitle}
        description={s.settingsCommunityQuotaShareDesc}
      >
        <StudioSwitch
          checked={communityShareEnabled}
          onChange={(checked) => {
            void Promise.resolve(
              onUpdateConfig({ community_quota_benchmark_share_enabled: checked }),
            ).then((saved) => {
              if (saved !== false && useUsageStore.getState().quotaValueReport !== null) {
                void useUsageStore.getState().loadQuotaValueEstimates(false);
              }
            });
          }}
        />
      </SettingRow>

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
    </SettingsPanel>
  );
}
