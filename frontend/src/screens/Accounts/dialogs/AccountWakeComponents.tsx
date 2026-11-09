import React from 'react';
import type { AccountQuotaSnapshot } from '../../../types';
import { argonQuotaDisplay, standardQuotaGroups } from '../argonQuota';
import { familyQuotaBuckets, lowestQuota } from '../quotaBuckets';
import { formatQuotaPercent, isQuotaTrulyExhausted, resolveQuotaPercent } from '../types';
export {
  type WakeModelOption,
} from './accountWakeDefaults';

/**
 * 一键唤醒向导共享类型与工具
 * （1:1 对齐 CMP `dialogs/AccountWakeComponents.kt` + `domain/model/account/AccountWakeModels.kt`）
 */

/** 唤醒目标模型族 */
export type AccountWakeTarget = 'GEMINI' | 'ARGON' | 'CLAUDE';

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
  argonModel?: string | null;
  argonMessage?: string | null;
  argonResponse?: string | null;
  argonSuccess?: boolean | null;
  argonAssignedStatus?: string | null;
  argonSkipped?: boolean | null;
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

/** 向导步骤（1:1 对齐 CMP `AccountWakeStep`） */
export type AccountWakeStep = 'SELECT_ACCOUNTS' | 'CONFIGURE_MODELS' | 'EXECUTION_RESULTS';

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

/** 配额状态药丸（遵循 App M3 低饱和语义令牌：已激活采用主题色，未激活采用中性表面色，拒绝多色杂乱堆叠） */
export const QuotaStatusPill: React.FC<{
  label: string;
  windowLabel?: string;
  valueText?: string | null;
  countdown?: string | null;
  activeColor?: string;
  inactiveText?: string;
  isActive?: boolean;
}> = ({
  label,
  windowLabel = '5H',
  valueText,
  countdown,
  inactiveText = '未激活',
  isActive: explicitActive,
}) => {
  const active = explicitActive ?? (countdown != null || Boolean(valueText));
  const displayText =
    valueText ??
    (countdown != null
      ? `${windowLabel} · ${countdown}`
      : `${windowLabel} · ${inactiveText}`);

  return (
    <span
      className="inline-flex h-[22px] items-center gap-1.5 rounded-full border px-2.5 text-[11px] font-medium leading-none tabular-nums select-none transition-colors"
      style={{
        backgroundColor: active
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 9%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 55%, transparent)',
        borderColor: active
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 26%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
        color: active
          ? 'var(--studio-text-accent, var(--md-sys-color-primary, #0284C7))'
          : 'var(--studio-text-tertiary, var(--md-sys-color-on-surface-variant, #475569))',
      }}
    >
      <span
        className="h-1.5 w-1.5 shrink-0 rounded-full transition-all"
        style={{
          backgroundColor: active
            ? 'var(--md-sys-color-primary, #0284C7)'
            : 'color-mix(in srgb, var(--md-sys-color-outline, #94A3B8) 55%, transparent)',
        }}
      />
      <span className="whitespace-nowrap tracking-tight">
        <strong className="font-semibold">{label}</strong>{' '}
        <span className="opacity-90">{displayText}</span>
      </span>
    </span>
  );
};

/**
 * 格式化周额度倒计时（如 '3d 5h', '12h 30m', '< 1m'）
 */
export function formatWeeklyCountdown(
  resetTimeEpochSeconds: number | null | undefined,
  nowEpochSeconds: number
): string | null {
  if (!resetTimeEpochSeconds || resetTimeEpochSeconds <= nowEpochSeconds) return null;
  const seconds = resetTimeEpochSeconds - nowEpochSeconds;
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

export interface ArgonWeeklyInfo {
  isSupported: boolean;
  isShared: boolean;
  percentage?: number;
  countdown: string | null;
  displayText: string;
  isExhausted?: boolean;
}

/**
 * 解析账号快照下的 Argon 周配额状态与展示文案
 */
export function resolveArgonWeeklyInfo(
  snapshot: AccountQuotaSnapshot | null | undefined,
  nowEpochSeconds: number,
  labels?: { shared?: string; exhausted?: string }
): ArgonWeeklyInfo | null {
  if (!snapshot) return null;
  const argon = argonQuotaDisplay(snapshot);
  if (!argon || argon.state === 'disabled' || argon.state === 'unknown') {
    return null;
  }

  const sharedLabel = labels?.shared || '共用';
  const exhaustedLabel = labels?.exhausted || '耗尽';

  if (argon.state === 'independent') {
    const weekly = argon.weekly;
    if (!weekly) return null;
    const cd = formatWeeklyCountdown(weekly.resetTimeEpochSeconds, nowEpochSeconds);
    const exhausted = isQuotaTrulyExhausted(weekly);
    const pct = resolveQuotaPercent(weekly);
    const pctText = `${formatQuotaPercent(pct)}%`;
    let displayText = pctText;
    if (exhausted) {
      displayText = cd ? `${exhaustedLabel} · ${cd}` : exhaustedLabel;
    } else if (cd) {
      displayText = `${pctText} · ${cd}`;
    }
    return {
      isSupported: true,
      isShared: false,
      percentage: pct,
      countdown: cd,
      displayText,
      isExhausted: exhausted,
    };
  }

  if (argon.state === 'shared') {
    const stdGroups = standardQuotaGroups(snapshot.groups || []);
    const weekly =
      lowestQuota(familyQuotaBuckets(stdGroups, 'gemini', 'weekly')) ??
      lowestQuota(
        (snapshot.models || []).filter(
          (m) => !m.disabled && (m.family || '').toLowerCase() === 'gemini' && m.window === 'weekly'
        )
      );
    const cd = weekly ? formatWeeklyCountdown(weekly.resetTimeEpochSeconds, nowEpochSeconds) : null;
    const exhausted = isQuotaTrulyExhausted(weekly);
    const pct = weekly ? resolveQuotaPercent(weekly) : undefined;
    const pctText = pct != null ? `${formatQuotaPercent(pct)}%` : '';
    let displayText = sharedLabel;
    if (exhausted) {
      displayText = `${sharedLabel} · ${exhaustedLabel}`;
    } else if (pctText) {
      displayText = `${sharedLabel} · ${pctText}`;
    }
    return {
      isSupported: true,
      isShared: true,
      percentage: pct,
      countdown: cd,
      displayText,
      isExhausted: exhausted,
    };
  }

  return null;
}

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
