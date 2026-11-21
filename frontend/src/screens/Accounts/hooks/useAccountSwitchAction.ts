import { useCallback } from 'react';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import { useAccountSwitchFeedback } from '../useAccountSwitchFeedback';

export function useAccountSwitchAction(switchingText: string) {
  const hosts = useOverviewStore((state) => state.hosts);
  const refreshSwitchHosts = useCallback(
    () => useOverviewStore.getState().fetchHosts(true),
    [],
  );
  const {
    switchingAccountId,
    setSwitchingAccountId,
    switchFeedbackByAccountId,
    beginSwitchFeedback,
    finishSwitchFeedback,
  } = useAccountSwitchFeedback(switchingText);

  return {
    hosts,
    refreshSwitchHosts,
    switchingAccountId,
    setSwitchingAccountId,
    switchFeedbackByAccountId,
    beginSwitchFeedback,
    finishSwitchFeedback,
  };
}
