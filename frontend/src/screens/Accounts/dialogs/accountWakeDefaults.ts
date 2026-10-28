import type { AccountWakeProgress } from '../../../ipc/bindings.ts';
import type { AccountWakeItemState, AccountWakeProgress as DialogWakeProgress } from './AccountWakeComponents.tsx';

/** 可选唤醒模型 */
export interface WakeModelOption {
  id: string;
  displayName: string;
  providerBadge: string;
}

/** 历史离线默认模型回退列表（仅用于空目录离线工具测试） */
export const DEFAULT_GEMINI_WAKE_MODELS: WakeModelOption[] = [
  { id: 'gemini-3.8-flash-high', displayName: 'gemini-3.8-flash-high', providerBadge: 'Google' },
  { id: 'gemini-3.8-flash-tiered', displayName: 'gemini-3.8-flash-tiered', providerBadge: 'Google' },
  { id: 'gemini-3.7-flash-high', displayName: 'gemini-3.7-flash-high', providerBadge: 'Google' },
  { id: 'gemini-2.5-flash', displayName: 'gemini-2.5-flash', providerBadge: 'Google' },
];

export const DEFAULT_CLAUDE_WAKE_MODELS: WakeModelOption[] = [
  { id: 'claude-sonnet-4-6', displayName: 'claude-sonnet-4-6', providerBadge: 'Anthropic' },
  {
    id: 'claude-opus-4-6-thinking',
    displayName: 'claude-opus-4-6-thinking',
    providerBadge: 'Anthropic',
  },
  { id: 'claude-3-7-sonnet', displayName: 'claude-3-7-sonnet', providerBadge: 'Anthropic' },
];

/** 将后端 snake_case 唤醒进度映射为三步向导使用的 camelCase 结构。 */
export function mapBackendWakeProgress(progress: AccountWakeProgress): DialogWakeProgress {
  const states: Record<string, AccountWakeItemState> = {};
  Object.entries(progress.states || {}).forEach(([accountID, state]) => {
    states[accountID] = {
      isSelected: state.is_selected,
      status: state.status,
      prompt: state.prompt ?? null,
      geminiModel: state.gemini_model ?? null,
      geminiMessage: state.gemini_message ?? null,
      geminiResponse: state.gemini_response ?? null,
      geminiSuccess: state.gemini_success ?? null,
      geminiAssignedStatus: state.gemini_assigned_status ?? null,
      geminiSkipped: state.gemini_skipped ?? null,
      argonModel: state.argon_model ?? null,
      argonMessage: state.argon_message ?? null,
      argonResponse: state.argon_response ?? null,
      argonSuccess: state.argon_success ?? null,
      argonAssignedStatus: state.argon_assigned_status ?? null,
      argonSkipped: state.argon_skipped ?? null,
      claudeModel: state.claude_model ?? null,
      claudeMessage: state.claude_message ?? null,
      claudeResponse: state.claude_response ?? null,
      claudeSuccess: state.claude_success ?? null,
      claudeAssignedStatus: state.claude_assigned_status ?? null,
      claudeSkipped: state.claude_skipped ?? null,
      errorMessage: state.error_message ?? null,
    };
  });
  return {
    isRunning: progress.is_running,
    totalCount: progress.total_count,
    finishedCount: progress.finished_count,
    successCount: progress.success_count,
    failedCount: progress.failed_count,
    states,
  };
}
