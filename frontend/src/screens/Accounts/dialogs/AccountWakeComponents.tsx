import React from 'react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioTierBadge } from '../../../components/ui/StudioTierBadge';
import { useTranslation } from '../../../i18n';
import { resolveWakeAccountTierBadge, wakeWindowStatuses, type FamilyStatusMeta } from '../../../domain/quota/wakeWindows';
export {
  EMPTY_WAKE_PROGRESS,
  type AccountWakeItemState,
  type AccountWakeProgress,
  type AccountWakeStatus,
  type AccountWakeTarget,
} from '../../../domain/quota/wakeProgress';

/** 向导步骤 */
export type AccountWakeStep = 'SELECT_ACCOUNTS' | 'CONFIGURE_MODELS' | 'EXECUTION_RESULTS';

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
    <StudioTierBadge tier={badge.tier} label={t(badge.labelKey)} style={badge.style} size="md" />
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
const QuotaStatusPill: React.FC<{
  label: string;
  status: FamilyStatusMeta;
}> = ({ label, status }) => {
  const active = status.tone === 'active';

  return (
    <span
      className="inline-flex h-[22px] items-center gap-1.5 rounded-full border px-2.5 text-[11px] font-medium leading-none tabular-nums select-none transition-colors"
      style={{
        backgroundColor: active
          ? 'color-mix(in srgb, var(--md-sys-color-primary) 9%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 55%, transparent)',
        borderColor: active
          ? 'color-mix(in srgb, var(--md-sys-color-primary) 26%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
        color: active
          ? 'var(--studio-text-accent)'
          : 'var(--studio-text-tertiary)',
      }}
    >
      <span
        className="h-1.5 w-1.5 shrink-0 rounded-full transition-all"
        style={{
          backgroundColor: active
            ? 'var(--md-sys-color-primary)'
            : 'color-mix(in srgb, var(--md-sys-color-outline) 55%, transparent)',
        }}
      />
      <span className="whitespace-nowrap tracking-tight">
        <strong className="font-semibold">{label}</strong>{' '}
        <span className="opacity-90">{status.text}</span>
      </span>
    </span>
  );
};

/** 账号配额状态药丸组（Gemini 5H / Claude 5H，Step 1 与 Step 3 共用） */
export const AccountWakeQuotaPills: React.FC<{
  account: AccountInfo;
  snapshot: AccountQuotaSnapshot | null | undefined;
  now: number;
  showClaude?: boolean;
}> = ({ account, snapshot, now, showClaude = true }) => {
  const { t } = useTranslation();
  const { gemini, claude } = wakeWindowStatuses(account, snapshot, now, t, showClaude);
  return (
    <>
      <QuotaStatusPill label="Gemini" status={gemini} />
      {claude.tone !== 'unavailable' && <QuotaStatusPill label="Claude" status={claude} />}
    </>
  );
};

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
            : 'color-mix(in srgb, var(--md-sys-color-on-surface) 8%, transparent)',
        color: 'color-mix(in srgb, var(--md-sys-color-on-surface) 35%, transparent)',
        borderColor:
          variant === 'outlined'
            ? 'color-mix(in srgb, var(--md-sys-color-outline-variant) 30%, transparent)'
            : 'transparent',
      };
    }
    if (isDestructive) {
      return {
        backgroundColor: 'var(--studio-status-destructive)',
        color: 'var(--studio-status-on-destructive)',
        borderColor: 'var(--studio-status-destructive-border)',
      };
    }
    switch (variant) {
      case 'primary':
        return {
          backgroundColor: 'var(--md-sys-color-primary)',
          color: 'var(--md-sys-color-on-primary)',
          borderColor: 'transparent',
          boxShadow: '0 1px 3px color-mix(in srgb, var(--md-sys-color-primary) 25%, transparent)',
        };
      case 'tonal':
        return {
          backgroundColor:
            'color-mix(in srgb, var(--md-sys-color-surface-container) 85%, transparent)',
          color: 'var(--studio-text-primary)',
          borderColor:
            'color-mix(in srgb, var(--md-sys-color-outline-variant) 40%, transparent)',
        };
      default:
        return {
          backgroundColor: 'transparent',
          color: 'var(--studio-text-secondary)',
          borderColor:
            'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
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

/** 唤醒列表里邮箱右侧的备注，空备注不渲染。 */
export function AccountWakeCustomNote({ note }: { note?: string | null }) {
  if (!note) return null;
  return (
    <span
      className="truncate text-[12px] font-medium"
      style={{ color: 'var(--studio-text-secondary)' }}
    >
      ({note})
    </span>
  );
}
