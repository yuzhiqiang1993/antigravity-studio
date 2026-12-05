import { ActivityActiveFilterChips, ActivitySummaryStrip } from './ActivitySummaryStrip';
import { EMPTY_FILTER } from '../dialogs/ActivityFilterDialog';
import { useTranslation } from '../../../i18n';
import { useActivityViewStore } from '../../../stores/useActivityViewStore';
import { type ActivityLogsQuery } from '../hooks/useActivityLogsQuery';
import { type ActivityStatsSnapshot } from '../../../domain/activity/activitySummary';

interface ScreenControlsProps {
  data: ActivityLogsQuery;
  stats: ActivityStatsSnapshot;
  autoScroll: boolean;
  hasActiveQuery: boolean;
  onToggleAutoScroll: (next: boolean) => void;
  changeTimeRange: (next: string) => void;
  openDatePicker: () => void;
  openFilterDialog: () => void;
  openLatencyStats: () => void;
}

export function ActivityScreenControls({
  data, stats, autoScroll, hasActiveQuery, onToggleAutoScroll, changeTimeRange, openDatePicker,
  openFilterDialog, openLatencyStats,
}: ScreenControlsProps) {
  const {
    timeRange,
    customRange,
    searchTerm,
    filter,
    followsNow,
    currentPage,
    setCurrentPage,
    setSearchTerm,
    setFilter,
    pageData,
  } = data;
  const { language, s } = useTranslation();
  const density = useActivityViewStore((st) => st.density);
  const setDensity = useActivityViewStore((st) => st.setDensity);
  const listMode = useActivityViewStore((st) => st.activityListMode);
  const setListMode = useActivityViewStore((st) => st.setActivityListMode);
  return (
    <>
      <ActivitySummaryStrip
        stats={stats}
        timeRange={timeRange}
        customRange={customRange}
        searchTerm={searchTerm}
        filter={filter}
        autoScroll={autoScroll}
        followsNow={followsNow}
        currentPage={currentPage}
        density={density}
        listMode={listMode}
        s={s}
        onTimeRangeChange={(next) => (next === 'custom' ? openDatePicker() : changeTimeRange(next))}
        onSearchTermChange={setSearchTerm}
        onOpenFilterDialog={openFilterDialog}
        onToggleAutoScroll={() => {
          if (followsNow && currentPage > 1) {
            setCurrentPage(1);
            if (!autoScroll) onToggleAutoScroll(true);
            return;
          }
          onToggleAutoScroll(!autoScroll);
        }}
        onOpenLatencyStats={openLatencyStats}
        setFilter={(next) => {
          setFilter(next);
          setCurrentPage(1);
        }}
        onDensityChange={setDensity}
        onListModeChange={setListMode}
      />

      {hasActiveQuery && (
        <ActivityActiveFilterChips
          searchTerm={searchTerm}
          filter={filter}
          total={pageData?.total || 0}
          language={language}
          s={s}
          onClearSearch={() => setSearchTerm('')}
          setFilter={setFilter}
          onResetAll={() => {
            setFilter(EMPTY_FILTER);
            setSearchTerm('');
            changeTimeRange('today');
            setCurrentPage(1);
          }}
        />
      )}
    </>
  );
}
