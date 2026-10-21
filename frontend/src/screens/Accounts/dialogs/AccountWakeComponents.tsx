import React from 'react';
export {
  DEFAULT_CLAUDE_WAKE_MODELS,
  DEFAULT_GEMINI_WAKE_MODELS,
  type WakeModelOption,
} from './accountWakeDefaults';

/**
 * 一键唤醒向导共享类型与工具
 * （1:1 对齐 CMP `dialogs/AccountWakeComponents.kt` + `domain/model/account/AccountWakeModels.kt`）
 */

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
  claudeModel?: string | null;
  geminiMessage?: string | null;
  geminiResponse?: string | null;
  geminiSuccess?: boolean | null;
  geminiAssignedStatus?: string | null;
  claudeMessage?: string | null;
  claudeResponse?: string | null;
  claudeSuccess?: boolean | null;
  claudeAssignedStatus?: string | null;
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

/** 向导步骤（1:1 对齐 CMP `AccountWakeStep`） */
export type AccountWakeStep = 'SELECT_ACCOUNTS' | 'CONFIGURE_MODELS' | 'EXECUTION_RESULTS';

export const WAKE_STEP_ORDER: AccountWakeStep[] = [
  'SELECT_ACCOUNTS',
  'CONFIGURE_MODELS',
  'EXECUTION_RESULTS',
];

/** 标签筛选药丸（1:1 对齐 CMP `TagFilterPill`） */
export const TagFilterPill: React.FC<{
  label: string;
  selected: boolean;
  enabled?: boolean;
  onClick: () => void;
}> = ({ label, selected, enabled = true, onClick }) => (
  <button
    type="button"
    disabled={!enabled}
    onClick={onClick}
    className={`flex h-7 shrink-0 items-center rounded-md border px-2.5 text-[14px] transition-colors ${
      enabled ? 'cursor-pointer' : 'cursor-not-allowed opacity-60'
    }`}
    style={{
      backgroundColor: selected
        ? 'var(--md-sys-color-primary-container, #E0F2FE)'
        : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 50%, transparent)',
      borderColor: selected
        ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 60%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
      color: selected
        ? 'var(--md-sys-color-on-primary-container, #075985)'
        : 'var(--md-sys-color-on-surface-variant, #475569)',
      fontWeight: selected ? 700 : 500,
    }}
  >
    {label}
  </button>
);

/** 配额状态药丸（1:1 对齐 CMP `QuotaStatusPill`） */
export const QuotaStatusPill: React.FC<{
  label: string;
  countdown: string | null;
  activeColor: string;
  inactiveText: string;
}> = ({ label, countdown, activeColor, inactiveText }) => {
  const active = countdown != null;
  return (
    <span
      className="flex h-6 items-center gap-1.5 rounded-md border px-2 text-[10px] leading-none"
      style={{
        backgroundColor: active
          ? `color-mix(in srgb, ${activeColor} 12%, transparent)`
          : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 45%, transparent)',
        borderColor: active
          ? `color-mix(in srgb, ${activeColor} 40%, transparent)`
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 30%, transparent)',
      }}
    >
      <span
        className="h-1.5 w-1.5 shrink-0 rounded-full"
        style={{
          backgroundColor: active
            ? activeColor
            : 'color-mix(in srgb, var(--md-sys-color-outline, #94A3B8) 60%, transparent)',
        }}
      />
      <span
        className="whitespace-nowrap"
        style={{
          color: active ? activeColor : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 80%, transparent)',
          fontWeight: active ? 600 : 400,
        }}
      >
        {active ? `${label} 5H: ${countdown}` : `${label} 5H: ${inactiveText}`}
      </span>
    </span>
  );
};

/**
 * 计算指定模型族的 5 小时窗口倒计时文本。
 * 有未来重置时间时返回紧凑倒计时；否则返回 null（视为未激活）。
 */
export function familyFiveHourCountdown(
  snapshot: { models?: { family?: string | null; id: string; window: string; resetTimeEpochSeconds?: number | null }[] | null } | undefined,
  family: string,
  nowEpochSeconds: number
): string | null {
  if (!snapshot) return null;
  const models = snapshot.models || [];
  const match = models.find(
    (m) =>
      (m.family || '').toLowerCase() === family &&
      m.window === '5h' &&
      (m.resetTimeEpochSeconds ?? 0) > nowEpochSeconds
  );
  if (!match || !match.resetTimeEpochSeconds) return null;
  const seconds = match.resetTimeEpochSeconds - nowEpochSeconds;
  const totalMinutes = Math.floor(seconds / 60);
  const hours = Math.floor(totalMinutes / 60);
  const minutes = totalMinutes % 60;
  const days = Math.floor(hours / 24);
  const remHours = hours % 24;
  if (days > 0) return remHours > 0 ? `${days}d ${remHours}h` : `${days}d`;
  if (hours > 0) return minutes > 0 ? `${hours}h ${minutes}m` : `${hours}h`;
  if (minutes > 0) return `${minutes}m`;
  return '< 1m';
}
