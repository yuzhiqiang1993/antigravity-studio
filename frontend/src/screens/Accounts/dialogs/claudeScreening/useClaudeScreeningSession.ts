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
    async function prepare() {
      const available = await StudioApi.getAvailableClaudeModels() || [];
      if (!active) return;
      const ids = new Set(available.map((model) => model.id));
      setModels(available);
      setSelectedModelIds(ids);

      const current = await StudioApi.getClaudeScreeningProgress();
      if (!active) return;
      if (current && (current.is_running || current.total_count > 0)) {
        setProgress(current);
        return;
      }
      const prepared = await StudioApi.prepareClaudeScreening(1, ids.size);
      if (!active || !prepared) return;
      setProgress(prepared);
      if (initialSelectedAccountId) {
        await StudioApi.setAllClaudeScreeningSelected(false);
        await StudioApi.toggleClaudeScreeningAccount(initialSelectedAccountId, true);
        const reloaded = await StudioApi.getClaudeScreeningProgress();
        if (active && reloaded) setProgress(reloaded);
      }
    }
    void prepare().catch((err: unknown) => console.error('Failed to prepare Claude screening:', err));
    return () => { active = false; };
  }, [initialSelectedAccountId]);

  useEffect(() => StudioEvents.onClaudeScreeningProgress((update) => {
    if (update) setProgress(update);
  }), []);

  function toggleModel(id: string) {
    if (!progress.is_running) setSelectedModelIds((previous) => toggleScreeningModel(previous, id));
  }

  return { progress, setProgress, models, selectedModelIds, toggleModel, rounds, setRounds, concurrency, setConcurrency };
}

export type ScreeningSession = ReturnType<typeof useClaudeScreeningSession>;
