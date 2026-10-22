import React from 'react';
import { Database, Folder, Trash2, FileText, BarChart2 } from 'lucide-react';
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

export const DataSettingsSection: React.FC<DataSettingsSectionProps> = ({
  config,
  onUpdateConfig,
}) => {
  const { s } = useTranslation();

  const activityPersistence = config?.activity_persistence_enabled !== false;
  const collectNonChat = Boolean(config?.collect_non_chat_logs);
  const retentionDays = config?.activity_retention_days || 7;

  const handleOpenDir = async () => {
    try {
      const dir = await StudioApi.getActivityDbDirectory();
      if (dir) {
        await StudioApi.revealInFileManager(dir);
      } else {
        notify.warning('未能定位到历史数据库目录');
      }
    } catch {
      notify.error('打开数据目录失败');
    }
  };

  const handleClearLogs = () => {
    notify.confirm({
      title: s.activityClearConfirmTitle || '清空历史调用日志',
      message: '确定要清空全部本地历史日志与请求报文吗？此操作不可逆。',
      confirmLabel: s.commonClear || '清空',
      isDestructive: true,
      onConfirm: async () => {
        try {
          await StudioApi.clearLogs();
          notify.success('已清空全部调用日志');
        } catch {
          notify.error('清空日志失败');
        }
      },
    });
  };

  return (
    <div className="flex w-full flex-col gap-4">
      {/* ── 卡片 1：数据存储与数据库 ── */}
      <SettingsCard title={s.settingsStorageCardTitle || '数据存储目录'} icon={<Folder size={18} />}>
        <div className="py-1">
          <SettingRow
            icon={<Folder size={18} />}
            title={s.settingsConfigDir || 'SQLite 本地数据库目录'}
            description={s.settingsStorageDescription || '存储所有调用审计日志、报文体与测速指标'}
          >
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={handleOpenDir}
                className="px-3.5 py-1.5 rounded-xl border border-slate-200 dark:border-slate-700 hover:bg-slate-50 dark:hover:bg-slate-800 text-xs font-bold text-slate-700 dark:text-slate-200 cursor-pointer shadow-xs transition-colors"
              >
                {s.settingsOpenDirectory || '打开目录'}
              </button>
              <button
                type="button"
                onClick={handleClearLogs}
                className="px-3.5 py-1.5 rounded-xl border border-rose-200 dark:border-rose-900/60 hover:bg-rose-50 dark:hover:bg-rose-950/40 text-xs font-bold text-rose-600 dark:text-rose-400 cursor-pointer shadow-xs flex items-center gap-1 transition-colors"
              >
                <Trash2 size={13} />
                <span>{s.commonClear || '清空日志'}</span>
              </button>
            </div>
          </SettingRow>
        </div>
      </SettingsCard>

      {/* ── 卡片 2：审计与日志治理 ── */}
      <SettingsCard title={s.settingsUsageAndLogsTitle || '用量与审计日志治理'} icon={<Database size={18} />}>
        {/* 收集非会话接口日志 */}
        <div className="py-1">
          <SettingRow
            icon={<FileText size={18} />}
            title={s.settingsCollectNonChatLogs || '收集后台探针与健康检查日志'}
            description={s.settingsCollectNonChatLogsDesc || '包含内部心跳、模型探测等低优先级的非会话交互日志'}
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
            description={s.settingsActivityPersistenceDesc || '将实时活动流写入本地 SQLite 数据库'}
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
                title={s.settingsActivityRetentionTitle || '历史日志保留周期'}
                description="超出保留天数的历史报文将在应用启动时自动归档清理"
              >
                <div className="flex items-center gap-1.5 bg-slate-100 dark:bg-slate-800/90 p-1 rounded-xl border border-transparent dark:border-slate-700/60">
                  {[3, 7, 14, 30].map((days) => {
                    const isSelected = retentionDays === days;
                    return (
                      <button
                        key={days}
                        type="button"
                        onClick={() => onUpdateConfig({ activity_retention_days: days })}
                        className={`px-3 py-1 rounded-lg text-xs font-bold transition-all cursor-pointer ${
                          isSelected
                            ? 'bg-white dark:bg-slate-700 text-sky-600 dark:text-sky-400 shadow-xs'
                            : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200'
                        }`}
                      >
                        {days} 天
                      </button>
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
