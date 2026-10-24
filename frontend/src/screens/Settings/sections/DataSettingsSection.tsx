import React, { useCallback, useEffect, useState } from 'react';
import { Database, Folder, FolderCog, Trash2, FileText, BarChart2, DollarSign, RefreshCw } from 'lucide-react';
import type { AppConfig } from '../../../types';
import { useTranslation } from '../../../i18n';
import { SettingRow, SettingsCard, SettingsDivider } from '../components/SettingRow';
import { StudioSwitch } from '../../../components/StudioSwitch';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';

export interface DataSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

/** 把字节数格式化为界面展示用的体积文案。 */
export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB'];
  let value = bytes;
  let unitIndex = 0;
  while (value >= 1024 && unitIndex < units.length - 1) {
    value /= 1024;
    unitIndex += 1;
  }
  const digits = unitIndex === 0 ? 0 : value >= 100 ? 0 : 1;
  return `${value.toFixed(digits)} ${units[unitIndex]}`;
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
  const [pricingDraft, setPricingDraft] = useState(customPricingPath);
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
    </div>
  );
};
