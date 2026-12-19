import React from 'react';
import { Check } from 'lucide-react';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { COPY_FEEDBACK_MS, useCopyFeedback } from '../../../hooks/useCopyFeedback';
import { useTranslation } from '../../../i18n';

/** 卡片操作按钮 */
export const CardActionButton: React.FC<{
  icon?: React.ReactNode;
  tooltip: string;
  onClick?: () => void;
  enabled?: boolean;
  rotating?: boolean;
  size?: 'sm' | 'md';
}> = ({
  icon,
  tooltip,
  onClick,
  enabled = true,
  rotating = false,
  size = 'md',
}) => {
  const sizeClass = size === 'sm' ? 'h-6.5 w-6.5' : 'h-8 w-8';

  return (
    <StudioTooltip text={tooltip}>
      <button
        type="button"
        disabled={!enabled}
        aria-label={tooltip}
        aria-busy={rotating || undefined}
        onClick={enabled ? () => onClick?.() : undefined}
        className={`flex ${sizeClass} items-center justify-center rounded-lg transition-all text-[var(--studio-icon-base)] enabled:hover:text-[var(--studio-icon-hover)] hover:bg-black/5 dark:hover:bg-white/10 active:scale-95 cursor-pointer disabled:cursor-not-allowed disabled:opacity-45`}
      >
        <span aria-hidden="true" className={rotating ? 'inline-flex animate-spin motion-reduce:animate-none' : 'studio-action-icon inline-flex'}>
          {icon}
        </span>
      </button>
    </StudioTooltip>
  );
};

/** 卡片与提示仅展示脱敏文本，用户点击时复制原始邮箱。 */
export const AccountEmailCopyButton: React.FC<{
  displayEmail: string;
  copyValue: string;
  compact?: boolean;
}> = ({ displayEmail, copyValue, compact = false }) => {
  const { t, s } = useTranslation();
  const { copiedKey, triggerCopy } = useCopyFeedback<'email'>(COPY_FEEDBACK_MS.brief);
  const copied = copiedKey === 'email';
  const tooltip = t('accountsEmailTooltip', { email: displayEmail });
  const iconSize = compact ? 10.5 : 11.5;

  return (
    <StudioTooltip text={tooltip} position="below">
      <button
        type="button"
        onClick={() => void triggerCopy('email', copyValue, s.accountsEmailCopiedNotice)}
        className="group/email flex min-w-0 max-w-full cursor-pointer items-center gap-1 rounded-md px-1 py-0.5 -ml-1 text-left transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_6%,transparent)] focus-visible:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_6%,transparent)]"
      >
        <span
          className={`truncate font-semibold ${compact ? 'text-[13px]' : 'text-[14px]'}`}
          style={{ color: 'var(--studio-text-primary)' }}
        >
          {displayEmail}
        </span>
        <span
          aria-hidden="true"
          className={`inline-flex shrink-0 items-center transition-opacity duration-150 ${
            copied
              ? 'opacity-100 text-[var(--studio-status-success)]'
              : 'opacity-0 text-[var(--studio-icon-muted)] group-hover/email:opacity-85 group-focus-visible/email:opacity-85'
          }`}
        >
          {copied ? (
            <Check size={compact ? 11 : 12} />
          ) : (
            <svg
              width={iconSize}
              height={iconSize}
              viewBox="0 0 16 16"
              fill="none"
              stroke="currentColor"
              strokeWidth="1.5"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <rect x="5.5" y="5.5" width="8" height="8" rx="1.5" />
              <path d="M10.5 5.5V4a1.5 1.5 0 0 0-1.5-1.5H4A1.5 1.5 0 0 0 2.5 4v5A1.5 1.5 0 0 0 4 10.5h1.5" />
            </svg>
          )}
        </span>
      </button>
    </StudioTooltip>
  );
};
