import React, { useState, useEffect, useCallback } from 'react';
import { StudioApi } from '../../ipc/bindings';
import { ActivityPaginationBar, ActivityTopHeader } from './ActivitySummaryStrip';
import type { CustomDateRange } from '../../types/ipc';
import { isFilterActive } from '../../domain/activity/activityFilters';
import type { ActivityLog } from '../../types';
import { useTranslation } from '../../i18n';
import { notify } from '../../stores/useNotificationStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useConfigStore } from '../../stores/useConfigStore';
import { useActivityLogsQuery, type ActivityLogsQuery } from './useActivityLogsQuery';
import { createDefaultActivityStats, type ActivityStatsSnapshot } from '../../domain/activity/activitySummary';
import { ActivityScreenControls } from './ActivityScreenControls';
import { ActivityResults } from './ActivityResults';
import { ActivityScreenDialogs } from './ActivityScreenDialogs';

interface ActivityScreenProps {
  onRefresh: () => void;
  onOpenNetworkSettings?: () => void;
}

function useActivityPreferences() {
  const [retentionDays, setRetentionDays] = useState<number | null>(null);
  const [autoScroll, setAutoScroll] = useState(true);
  const [collectNonChatLogs, setCollectNonChatLogs] = useState(false);
  const modelConfig = useConfigStore((state) => state.config);
  useEffect(() => {
    const cfg = modelConfig as any;
    if (!cfg) return;
    if (typeof cfg.activity_auto_scroll === 'boolean') {
      setAutoScroll(cfg.activity_auto_scroll);
    }
    setCollectNonChatLogs(cfg.collect_non_chat_logs === true);
    setRetentionDays(cfg.activity_retention_days > 0 ? Math.min(cfg.activity_retention_days, 30) : 30);
  }, [modelConfig]);

  const handleToggleAutoScroll = useCallback((next: boolean) => {
    setAutoScroll(next);
    void StudioApi.setActivityAutoScroll(next);
  }, []);

  return { autoScroll, retentionDays, collectNonChatLogs, handleToggleAutoScroll };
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
      title: t('activityClearConfirmTitle' as never) || '清空日志记录',
      message: t('activityClearAllConfirmMessage'),
      confirmLabel: t('commonClear' as never) || '确认清空',
      isDestructive: true,
      onConfirm: async () => {
        try {
          await StudioApi.clearLogs();
          notify.success(t('activityClearSuccess' as never) || '调用日志已清空');
          setSelectedLog(null);
          resetAfterClear();
        } catch (err: any) {
          notify.error(err?.message || '清空日志失败');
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
  const { autoScroll, retentionDays, collectNonChatLogs, handleToggleAutoScroll } = useActivityPreferences();
  const [showDatePicker, setShowDatePicker] = useState(false);
  const [showFilterDialog, setShowFilterDialog] = useState(false);
  const [showLatencyStats, setShowLatencyStats] = useState(false);
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const togglePrivacyMode = usePrivacyStore((state) => state.togglePrivacyMode);
  const total = pageData?.total || 0;
  const totalPages = pageData?.total_pages || 1;
  const stats: ActivityStatsSnapshot = (pageData as any)?.statistics || createDefaultActivityStats(total);
  const hasActiveQuery = isFilterActive(filter) || searchTerm.trim().length > 0;
  const retentionLabel =
    retentionDays == null ? s.activityRetainedLogsOnly : t('activityRetentionDays', { days: retentionDays });
  const isAllLogsConfirmedEmpty =
    timeRange === 'all' && !hasActiveQuery && Boolean(pageData) && stats.total_count === 0;
  return (
    <div className="flex h-full w-full flex-col gap-3 overflow-hidden px-4 sm:px-5 pt-4 pb-2 select-none">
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
        collectNonChatLogs={collectNonChatLogs}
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
