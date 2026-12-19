import type {
  AccountWakeItemState as BackendWakeItemState,
  AccountWakeProgress as BackendWakeProgress,
} from '../../../ipc/bindings.ts';

/** 唤醒目标模型族 */
export type AccountWakeTarget = 'GEMINI' | 'CLAUDE';

/** 单账号唤醒执行状态 */
export type AccountWakeStatus =
  | 'PENDING'
  | 'RUNNING'
  | 'SUCCESS'
  | 'PARTIAL_SUCCESS'
  | 'RATE_LIMITED'
  | 'FAILED';

/** 单账号唤醒明细状态 */
export interface AccountWakeItemState {
  isSelected: boolean;
  status: AccountWakeStatus;
  prompt?: string | null;
  geminiModel?: string | null;
  geminiMessage?: string | null;
  geminiResponse?: string | null;
  geminiSuccess?: boolean | null;
  geminiAssignedStatus?: string | null;
  geminiSkipped?: boolean | null;
  claudeModel?: string | null;
  claudeMessage?: string | null;
  claudeResponse?: string | null;
  claudeSuccess?: boolean | null;
  claudeAssignedStatus?: string | null;
  claudeSkipped?: boolean | null;
  errorMessage?: string | null;
}

/** 唤醒整体进度 */
export interface AccountWakeProgress {
  isRunning: boolean;
  totalCount: number;
  finishedCount: number;
  successCount: number;
  failedCount: number;
  states: Record<string, AccountWakeItemState>;
}

export const EMPTY_WAKE_PROGRESS: AccountWakeProgress = {
  isRunning: false,
  totalCount: 0,
  finishedCount: 0,
  successCount: 0,
  failedCount: 0,
  states: {},
};

/** 向导步骤 */
export type AccountWakeStep = 'SELECT_ACCOUNTS' | 'CONFIGURE_MODELS' | 'EXECUTION_RESULTS';

/** 单账号唤醒会话缓存（跨弹窗开关保持实时计时与子目标进度）。 */
export interface SingleWakeSession {
  progress: AccountWakeProgress;
  wakeGemini: boolean;
  wakeClaude: boolean;
  wakePrompt: string;
  startedAtMs: number;
  elapsedMs: number;
  listeners: Set<(next: AccountWakeProgress, elapsedMs: number) => void>;
}

export const singleWakeSessions = new Map<string, SingleWakeSession>();

export function updateSingleWakeProgress(
  accountId: string,
  progress: AccountWakeProgress,
  elapsedMs?: number,
): void {
  const session = singleWakeSessions.get(accountId);
  if (!session) return;
  session.progress = progress;
  if (elapsedMs != null) {
    session.elapsedMs = elapsedMs;
  } else if (session.startedAtMs > 0) {
    session.elapsedMs = Math.max(0, Date.now() - session.startedAtMs);
  }
  session.listeners.forEach((listener) => listener(progress, session.elapsedMs));
  if (!progress.isRunning && session.listeners.size === 0) {
    singleWakeSessions.delete(accountId);
  }
}

/** 将后端单账号唤醒明细（snake_case）映射为弹窗组件消费的 camelCase 结构。 */
export function mapBackendWakeItemState(
  state: BackendWakeItemState,
  overrides?: Partial<AccountWakeItemState>,
): AccountWakeItemState {
  return {
    isSelected: state.is_selected,
    status: state.status,
    prompt: state.prompt ?? null,
    geminiModel: state.gemini_model ?? null,
    geminiMessage: state.gemini_message ?? null,
    geminiResponse: state.gemini_response ?? null,
    geminiSuccess: state.gemini_success ?? null,
    geminiAssignedStatus: state.gemini_assigned_status ?? null,
    geminiSkipped: state.gemini_skipped ?? null,
    claudeModel: state.claude_model ?? null,
    claudeMessage: state.claude_message ?? null,
    claudeResponse: state.claude_response ?? null,
    claudeSuccess: state.claude_success ?? null,
    claudeAssignedStatus: state.claude_assigned_status ?? null,
    claudeSkipped: state.claude_skipped ?? null,
    errorMessage: state.error_message ?? null,
    ...overrides,
  };
}

/** 将后端 snake_case 唤醒进度映射为三步向导使用的 camelCase 结构。 */
export function mapBackendWakeProgress(progress: BackendWakeProgress): AccountWakeProgress {
  const states: Record<string, AccountWakeItemState> = {};
  Object.entries(progress.states || {}).forEach(([accountID, state]) => {
    states[accountID] = mapBackendWakeItemState(state);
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
