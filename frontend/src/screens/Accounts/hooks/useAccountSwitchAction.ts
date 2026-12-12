import { useCallback } from 'react';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import { useAccountSwitchFeedback } from './useAccountSwitchFeedback';

export function useAccountSwitchAction(switchingText: string) {
  const hosts = useOverviewStore((state) => state.hosts);
  const refreshSwitchHosts = useCallback(
    () => useOverviewStore.getState().fetchHosts(true),
    [],
  );
  const feedback = useAccountSwitchFeedback(switchingText);
  return { hosts, refreshSwitchHosts, ...feedback };
}
