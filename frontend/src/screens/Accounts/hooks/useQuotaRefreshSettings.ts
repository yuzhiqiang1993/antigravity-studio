import { DEFAULT_ACTIVE_INTERVAL_SECONDS, DEFAULT_BACKGROUND_INTERVAL_SECONDS } from '../../../domain/quota/refreshInterval';
import { useConfigStore } from '../../../stores/useConfigStore';

export function useQuotaRefreshSettings() {
  const quotaAutoRefreshEnabled = useConfigStore((state) => state.config?.quota_auto_refresh_enabled ?? true);
  const quotaBackgroundAutoRefreshEnabled = useConfigStore(
    (state) => state.config?.quota_background_auto_refresh_enabled ?? true,
  );
  const quotaActiveIntervalSeconds = useConfigStore(
    (state) => state.config?.quota_active_interval_seconds ?? DEFAULT_ACTIVE_INTERVAL_SECONDS,
  );
  const quotaBackgroundIntervalSeconds = useConfigStore(
    (state) => state.config?.quota_background_interval_seconds ?? DEFAULT_BACKGROUND_INTERVAL_SECONDS,
  );
  return { quotaAutoRefreshEnabled, quotaBackgroundAutoRefreshEnabled, quotaActiveIntervalSeconds, quotaBackgroundIntervalSeconds };
}
