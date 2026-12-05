import { StudioDateRangePicker } from '../../../components/ui/StudioDateRangePicker';
import type { CustomDateRange } from '../../../types/ipc';
import { ActivityFilterDialog, EMPTY_FILTER } from './ActivityFilterDialog';
import { ActivityDetailDialog } from '../../../components/activity/ActivityDetailDialog';
import { ModelLatencyStatsDialog } from '../components/modelLatency/ModelLatencyStatsDialog';
import type { ActivityLog } from '../../../types';
import { useActivityLogPayload } from '../../../hooks/useActivityLogPayload';
import { useConfigStore } from '../../../stores/useConfigStore';
import { type ActivityLogsQuery } from '../hooks/useActivityLogsQuery';

interface ScreenDialogsProps {
  data: ActivityLogsQuery;
  selectedLog: ActivityLog | null;
  isPrivacyMode: boolean;
  onOpenNetworkSettings?: () => void;
  closeDetail: () => void;
  changeTimeRange: (next: string, custom?: CustomDateRange | null) => void;
  showDatePicker: boolean;
  setShowDatePicker: (open: boolean) => void;
  showFilterDialog: boolean;
  setShowFilterDialog: (open: boolean) => void;
  showLatencyStats: boolean;
  setShowLatencyStats: (open: boolean) => void;
  collectNonChatLogs: boolean;
}

export function ActivityScreenDialogs({
  data, selectedLog, isPrivacyMode, onOpenNetworkSettings, closeDetail, changeTimeRange,
  showDatePicker, setShowDatePicker, showFilterDialog, setShowFilterDialog,
  showLatencyStats, setShowLatencyStats, collectNonChatLogs,
}: ScreenDialogsProps) {
  const { customRange, filter, query, pageData, setFilter, setCurrentPage } = data;
  const developerMode = useConfigStore((state) => Boolean(state.config?.developer_mode));
  const { payload: selectedPayload, loadingPayload } = useActivityLogPayload(selectedLog?.id ?? null, developerMode);
  return (
    <>
      <StudioDateRangePicker
        open={showDatePicker}
        initial={customRange}
        onSelectPreset={(next) => {
          changeTimeRange(next);
          setShowDatePicker(false);
        }}
        onConfirm={(range) => {
          changeTimeRange('custom', range);
          setShowDatePicker(false);
        }}
        onDismiss={() => setShowDatePicker(false)}
      />

      <ActivityFilterDialog
        open={showFilterDialog}
        filter={filter}
        query={query}
        totalCount={pageData?.statistics?.total_count ?? pageData?.total ?? 0}
        matchingCount={pageData?.total ?? 0}
        showEndpointsFilter={collectNonChatLogs}
        onChange={(next) => {
          setFilter(next);
          setCurrentPage(1);
          setShowFilterDialog(false);
        }}
        onResetAll={() => {
          setFilter(EMPTY_FILTER);
          setCurrentPage(1);
          setShowFilterDialog(false);
        }}
        onDismiss={() => setShowFilterDialog(false)}
      />

      {showLatencyStats && (
        <ModelLatencyStatsDialog query={query} onDismiss={() => setShowLatencyStats(false)} />
      )}

      {selectedLog && (
        <ActivityDetailDialog
          log={selectedLog}
          payload={selectedPayload}
          loadingPayload={loadingPayload}
          isPrivacyMode={isPrivacyMode}
          onOpenNetworkSettings={onOpenNetworkSettings}
          onClose={closeDetail}
        />
      )}
    </>
  );
}
