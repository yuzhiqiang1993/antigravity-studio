import React from 'react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { useTranslation } from '../../../i18n';
import { argonQuotaDisplay, standardQuotaGroups } from '../argonQuota';
import { familyQuotaBuckets, lowestQuota } from '../quotaBuckets';
import {
  proStandardBadgeStyle,
  resolveAccountTierBadge,
  type AccountTierBadgeMeta,
} from '../tierBadge';
import {
  formatQuotaPercent,
  isClaudeEligibleAccount,
  isQuotaTrulyExhausted,
  isSnapshotCredentialExpired,
  normalizedDisplayGroups,
  resolveQuotaPercent,
} from '../types';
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

/** 解析与账号卡片一致的 Tier 徽章元数据；认证失效或既无快照又无资料档位时不展示 */
export function resolveWakeAccountTierBadge(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | null | undefined,
  isDark: boolean,
): AccountTierBadgeMeta | null {
  const isAuthFailed =
    account.status === 'EXPIRED' ||
    (snapshot != null && isSnapshotCredentialExpired(snapshot));
  if (isAuthFailed) return null;
  if (!snapshot && !account.profile?.tier) return null;

  const badge = resolveAccountTierBadge(snapshot, account.profile?.tier, isDark);
  if (!snapshot && badge.tier === 'PRO' && account.claude_status === 'RESTRICTED') {
    return {
      ...badge,
      style: proStandardBadgeStyle(isDark),
      tooltipKey: 'accountsTierProGeminiOnlyTooltip',
    };
  }
  return badge;
}

/** 账号订阅层级徽章（1:1 复用账号卡片 Pro/Ultra/Enterprise/Free 样式与悬浮提示） */
export const AccountWakeTierBadge: React.FC<{
  account: AccountInfo;
  snapshot: AccountQuotaSnapshot | null | undefined;
  isDark: boolean;
}> = ({ account, snapshot, isDark }) => {
  const { t } = useTranslation();
  const badge = resolveWakeAccountTierBadge(account, snapshot, isDark);
  if (!badge) return null;

  const pill = (
    <span
      className="inline-flex h-5 shrink-0 items-center rounded border px-1.5 text-[11px] font-bold leading-none tracking-wide select-none"
      style={{
        backgroundColor: badge.style.bg,
        color: badge.style.text,
        borderColor: badge.style.border,
      }}
    >
      {t(badge.labelKey)}
    </span>
  );

  return badge.tooltipKey ? (
    <StudioTooltip text={t(badge.tooltipKey)} position="below">
      {pill}
    </StudioTooltip>
  ) : (
    pill
  );
};

/** 配额状态药丸（遵循 App M3 低饱和语义令牌：已激活采用主题色，未激活采用中性表面色，拒绝多色杂乱堆叠） */
export const QuotaStatusPill: React.FC<{
  label: string;
  windowLabel?: string;
  valueText?: string | null;
  countdown?: string | null;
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

/** 账号配额状态药丸组（Gemini 5H / Claude 5H / Argon 周配额，Step 1 与 Step 3 共用） */
export const AccountWakeQuotaPills: React.FC<{
  account: AccountInfo;
  snapshot: AccountQuotaSnapshot | null | undefined;
  now: number;
  showClaude?: boolean;
}> = ({ account, snapshot, now, showClaude = true }) => {
  const { t } = useTranslation();
  const argonInfo = resolveArgonWeeklyInfo(snapshot, now, {
    shared: t('accountsWakePillShared'),
    exhausted: t('accountsWakePillExhausted'),
  });

  return (
    <>
      <QuotaStatusPill
        label="Gemini"
        countdown={familyFiveHourCountdown(snapshot, 'gemini', now)}
        inactiveText={t('accountsWakeWindowInactive')}
      />

      {showClaude && isClaudeEligibleAccount(account, snapshot) && (
        <QuotaStatusPill
          label="Claude"
          countdown={familyFiveHourCountdown(snapshot, 'claude', now)}
          inactiveText={t('accountsWakeWindowInactive')}
        />
      )}

      {argonInfo && (
        <QuotaStatusPill
          label="Argon"
          windowLabel={t('accountsWakePillArgonWeekly')}
          valueText={`${t('accountsWakePillArgonWeekly')}: ${argonInfo.displayText}`}
          isActive={!argonInfo.isExhausted}
        />
      )}
    </>
  );
};

/** 紧凑倒计时格式化（如 '3d 5h', '12h 30m', '< 1m'）；未设置或已过期返回 null */
function formatCompactCountdown(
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
    const cd = formatCompactCountdown(weekly.resetTimeEpochSeconds, nowEpochSeconds);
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
    const cd = weekly ? formatCompactCountdown(weekly.resetTimeEpochSeconds, nowEpochSeconds) : null;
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
 * 计算指定普通模型族的 5 小时窗口倒计时文本（复用账号卡片的 groups/models 归并口径）。
 * 有未来重置时间时返回紧凑倒计时；否则返回 null（视为未激活）。
 */
export function familyFiveHourCountdown(
  snapshot: AccountQuotaSnapshot | null | undefined,
  family: string,
  nowEpochSeconds: number
): string | null {
  if (!snapshot) return null;
  const groups = normalizedDisplayGroups(snapshot);
  const activeBuckets = familyQuotaBuckets(groups, family, '5h').filter(
    (b) => (b.resetTimeEpochSeconds ?? 0) > nowEpochSeconds
  );
  const match = lowestQuota(activeBuckets);
  return match ? formatCompactCountdown(match.resetTimeEpochSeconds, nowEpochSeconds) : null;
}

/** 唤醒向导底部按钮（对齐 App M3 现代设计语言） */
export const FooterButton: React.FC<{
  label: string;
  icon?: React.ReactNode;
  variant: 'primary' | 'tonal' | 'outlined';
  disabled?: boolean;
  isDestructive?: boolean;
  onClick: () => void;
}> = ({ label, icon, variant, disabled = false, isDestructive = false, onClick }) => {
  const styles = (() => {
    if (disabled) {
      return {
        backgroundColor:
          variant === 'outlined'
            ? 'transparent'
            : 'color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 8%, transparent)',
        color: 'color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 35%, transparent)',
        borderColor:
          variant === 'outlined'
            ? 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 30%, transparent)'
            : 'transparent',
      };
    }
    if (isDestructive) {
      return {
        backgroundColor: 'var(--studio-status-destructive, #B91C1C)',
        color: 'var(--studio-status-on-destructive, #FFFFFF)',
        borderColor: 'var(--studio-status-destructive-border, rgba(185,28,28,0.40))',
      };
    }
    switch (variant) {
      case 'primary':
        return {
          backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
          color: 'var(--md-sys-color-on-primary, #FFFFFF)',
          borderColor: 'transparent',
          boxShadow: '0 1px 3px rgba(2, 132, 199, 0.25)',
        };
      case 'tonal':
        return {
          backgroundColor:
            'color-mix(in srgb, var(--md-sys-color-surface-container, #F8FAFC) 85%, transparent)',
          color: 'var(--studio-text-primary, #0F172A)',
          borderColor:
            'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)',
        };
      default:
        return {
          backgroundColor: 'transparent',
          color: 'var(--studio-text-secondary, #334155)',
          borderColor:
            'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
        };
    }
  })();

  return (
    <button
      type="button"
      disabled={disabled}
      onClick={onClick}
      className={`flex h-[36px] items-center gap-1.5 rounded-xl border px-3.5 text-[12.5px] font-semibold transition-all select-none ${
        disabled
          ? 'cursor-not-allowed opacity-60'
          : 'cursor-pointer hover:brightness-105 active:scale-[0.98]'
      }`}
      style={styles}
    >
      {icon}
      <span>{label}</span>
    </button>
  );
};
