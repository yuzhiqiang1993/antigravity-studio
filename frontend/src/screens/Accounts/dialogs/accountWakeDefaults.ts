import type { AccountWakeProgress } from '../../../ipc/bindings.ts';
import type { AccountWakeItemState, AccountWakeProgress as DialogWakeProgress } from './AccountWakeComponents.tsx';

/** 可选唤醒模型 */
export interface WakeModelOption {
  id: string;
  displayName: string;
  providerBadge: string;
}

/** 动态唤醒模型未同步时的空模型列表（遵循零硬编码原则，不预置写死模型） */
export const DEFAULT_GEMINI_WAKE_MODELS: WakeModelOption[] = [];

export const DEFAULT_CLAUDE_WAKE_MODELS: WakeModelOption[] = [];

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
