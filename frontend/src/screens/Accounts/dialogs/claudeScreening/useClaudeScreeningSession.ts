import { useEffect, useState } from 'react';
import { StudioApi } from '../../../../ipc/bindings';
import { StudioEvents } from '../../../../ipc/events';
import type { ClaudeModelOption, ClaudeScreeningProgress } from '../../../../types/ipc';
import { toggleScreeningModel } from './selection';

const EMPTY_PROGRESS: ClaudeScreeningProgress = {
  is_running: false, total_count: 0, finished_count: 0, success_count: 0, failed_count: 0, states: {},
};

export function useClaudeScreeningSession(initialSelectedAccountId?: string | null) {
  const [models, setModels] = useState<ClaudeModelOption[]>([]);
  const [selectedModelIds, setSelectedModelIds] = useState(new Set<string>());
  const [rounds, setRounds] = useState(1);
  const [concurrency, setConcurrency] = useState(3);
  const [progress, setProgress] = useState(EMPTY_PROGRESS);

  useEffect(() => {
    let active = true;
    let eventVersion = 0;
    let taskObserved = false;
    const unbind = StudioEvents.onClaudeScreeningProgress((update) => {
      if (!active || !update) return;
      eventVersion++;
      if (update.is_running || update.finished_count > 0) taskObserved = true;
      setProgress(update);
    });

    async function prepare() {
      const available = await StudioApi.getAvailableClaudeModels() || [];
      if (!active) return;
      const ids = new Set(available.map((model) => model.id));
      setModels(available);
      setSelectedModelIds(ids);

      if (eventVersion > 0) return;
      const current = await StudioApi.getClaudeScreeningProgress();
      if (!active || eventVersion > 0) return;
      if (current && (current.is_running || current.total_count > 0)) {
        setProgress(current);
        return;
      }
      const prepared = await StudioApi.prepareClaudeScreening(1, ids.size);
      if (!active || !prepared || taskObserved) return;
      // 准备本身会推送选择快照；已有真实运行进度时不能重新选择账号。
      if (eventVersion === 0) setProgress(prepared);
      if (!initialSelectedAccountId || prepared.is_running || prepared.finished_count > 0) return;
      await StudioApi.setAllClaudeScreeningSelected(false);
      if (!active || taskObserved) return;
      await StudioApi.toggleClaudeScreeningAccount(initialSelectedAccountId, true);
      if (!active || taskObserved) return;
      const beforeReload = eventVersion;
      const reloaded = await StudioApi.getClaudeScreeningProgress();
      if (active && reloaded && eventVersion === beforeReload) setProgress(reloaded);
    }
    void prepare().catch((err: unknown) => console.error('Failed to prepare Claude screening:', err));
    return () => {
      active = false;
      unbind();
    };
  }, [initialSelectedAccountId]);

  function toggleModel(id: string) {
    if (!progress.is_running) setSelectedModelIds((previous) => toggleScreeningModel(previous, id));
  }

  return { progress, setProgress, models, selectedModelIds, toggleModel, rounds, setRounds, concurrency, setConcurrency };
}

export type ScreeningSession = ReturnType<typeof useClaudeScreeningSession>;
