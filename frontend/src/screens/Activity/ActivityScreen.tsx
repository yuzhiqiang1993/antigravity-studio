import React, { useState, useEffect, useCallback, useRef } from 'react';
import { StudioApi } from '../../ipc/bindings';
import { formatErrorMessage, readErrorMessage } from '../../utils/errorMessage';
import { ActivityPaginationBar, ActivityTopHeader } from './components/ActivitySummaryStrip';
import type { CustomDateRange } from '../../types/ipc';
import { isFilterActive } from '../../domain/activity/activityFilters';
import type { ActivityLog } from '../../types';
import { type TranslationContext, useTranslation } from '../../i18n';
import { notify } from '../../stores/useNotificationStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useConfigStore } from '../../stores/useConfigStore';
import { useActivityLogsQuery, type ActivityLogsQuery } from './hooks/useActivityLogsQuery';
import { createDefaultActivityStats, type ActivityStatsSnapshot } from '../../domain/activity/activitySummary';
import { ActivityScreenControls } from './components/ActivityScreenControls';
import { ActivityResults } from './components/ActivityResults';
import { ActivityScreenDialogs } from './dialogs/ActivityScreenDialogs';

interface ActivityScreenProps {
  onOpenNetworkSettings?: () => void;
}

function useActivityPreferences(t: TranslationContext['t']) {
  const autoScroll = useConfigStore((state) => state.config?.activity_auto_scroll ?? true);
  const retentionDays = useConfigStore(({ config }) => {
    if (!config) return null;
    const days = config.activity_retention_days;
    return days > 0 ? Math.min(days, 30) : 30;
  });
  const saving = useRef(false);
  const handleToggleAutoScroll = useCallback(async (next: boolean) => {
    if (saving.current) return;
    saving.current = true;
    try {
      await StudioApi.setActivityAutoScroll(next);
      const { config, fetchConfig } = useConfigStore.getState();
      if (config?.activity_auto_scroll !== next) await fetchConfig();
    } catch (error) {
      notify.error(t('settingsConfigSaveFailed', { error: formatErrorMessage(error, t('commonUnknownError')) }));
    } finally {
      saving.current = false;
    }
  }, [t]);

  return { autoScroll, retentionDays, handleToggleAutoScroll };
}

function useLogSelection({ logs, changeTimeRange: rawChangeTimeRange, resetAfterClear }: ActivityLogsQuery) {
  const { t } = useTranslation();
  const [selectedLog, setSelectedLog] = useState<ActivityLog | null>(null);
  const changeTimeRange = useCallback(
    (next: string, custom: CustomDateRange | null = null) => {
      rawChangeTimeRange(next, custom, () => setSelectedLog(null));
    },
    [rawChangeTimeRange],
  );

  const handleClearLogs = () => {
    notify.confirm({
      title: t('activityClearConfirmTitle') || '清空日志记录',
      message: t('activityClearAllConfirmMessage'),
      confirmLabel: t('commonClear') || '确认清空',
      isDestructive: true,
      onConfirm: async () => {
        try {
          await StudioApi.clearLogs();
          notify.success(t('activityClearSuccess') || '调用日志已清空');
          setSelectedLog(null);
          resetAfterClear();
        } catch (err) {
          notify.error(readErrorMessage(err) || '清空日志失败');
        }
      },
    });
  };

  useEffect(() => {
    if (!selectedLog) return;
    const fresh = logs.find((item) => item.id === selectedLog.id);
    if (fresh && fresh !== selectedLog) setSelectedLog(fresh);
  }, [logs, selectedLog]);

  return { selectedLog, setSelectedLog, changeTimeRange, handleClearLogs };
}

export const ActivityScreen: React.FC<ActivityScreenProps> = ({ onOpenNetworkSettings }) => {
  const data = useActivityLogsQuery();
  const {
    pageData,
    isLoading,
    loadError,
    currentPage,
    setCurrentPage,
    pageSize,
    setPageSize,
    followsNow,
    searchTerm,
    filter,
    timeRange,
  } = data;
  const { t, s } = useTranslation();
  const { selectedLog, setSelectedLog, changeTimeRange, handleClearLogs } = useLogSelection(data);
  const { autoScroll, retentionDays, handleToggleAutoScroll } = useActivityPreferences(t);
  const [showDatePicker, setShowDatePicker] = useState(false);
  const [showFilterDialog, setShowFilterDialog] = useState(false);
  const [showLatencyStats, setShowLatencyStats] = useState(false);
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const togglePrivacyMode = usePrivacyStore((state) => state.togglePrivacyMode);
  const total = pageData?.total || 0;
  const totalPages = pageData?.total_pages || 1;
  const stats: ActivityStatsSnapshot = pageData?.statistics || createDefaultActivityStats(total);
  const hasActiveQuery = isFilterActive(filter) || searchTerm.trim().length > 0;
  const retentionLabel =
    retentionDays == null ? s.activityRetainedLogsOnly : t('activityRetentionDays', { days: retentionDays });
  const isAllLogsConfirmedEmpty =
    timeRange === 'all' && !hasActiveQuery && Boolean(pageData) && stats.total_count === 0;
  return (
    <div className="flex h-full w-full flex-col gap-3 overflow-hidden px-4 sm:px-5 pb-2 select-none">
      <ActivityTopHeader
        hasPageData={Boolean(pageData)}
        totalCount={stats.total_count}
        isLoading={isLoading}
        loadError={loadError}
        retentionLabel={retentionLabel}
        isAllLogsConfirmedEmpty={isAllLogsConfirmedEmpty}
        isPrivacyMode={isPrivacyMode}
        s={s}
        onClearLogs={handleClearLogs}
        onTogglePrivacyMode={togglePrivacyMode}
      />

      <ActivityScreenControls
        data={data}
        stats={stats}
        autoScroll={autoScroll}
        hasActiveQuery={hasActiveQuery}
        onToggleAutoScroll={handleToggleAutoScroll}
        changeTimeRange={changeTimeRange}
        openDatePicker={() => setShowDatePicker(true)}
        openFilterDialog={() => setShowFilterDialog(true)}
        openLatencyStats={() => setShowLatencyStats(true)}
      />
      <ActivityResults
        data={data}
        selectedLogId={selectedLog?.id ?? null}
        setSelectedLog={setSelectedLog}
        hasActiveQuery={hasActiveQuery}
        autoScroll={autoScroll}
        isPrivacyMode={isPrivacyMode}
      />
      <ActivityPaginationBar
        total={total}
        currentPage={currentPage}
        totalPages={totalPages}
        pageSize={pageSize}
        followsNow={followsNow}
        s={s}
        onPageChange={setCurrentPage}
        onPageSizeChange={(sz) => {
          setPageSize(sz);
          setCurrentPage(1);
        }}
      />

      <ActivityScreenDialogs
        data={data}
        selectedLog={selectedLog}
        closeDetail={() => setSelectedLog(null)}
        changeTimeRange={changeTimeRange}
        isPrivacyMode={isPrivacyMode}
        onOpenNetworkSettings={onOpenNetworkSettings}
        showDatePicker={showDatePicker}
        setShowDatePicker={setShowDatePicker}
        showFilterDialog={showFilterDialog}
        setShowFilterDialog={setShowFilterDialog}
        showLatencyStats={showLatencyStats}
        setShowLatencyStats={setShowLatencyStats}
      />
    </div>
  );
};
