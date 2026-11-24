import React, { useState } from 'react';
import { Check } from 'lucide-react';
import type { Animation, Interaction } from 'react-useanimations';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioAnimatedIcon } from '../../../components/StudioAnimatedIcon';

/** 卡片操作按钮 */
export const CardActionButton: React.FC<{
  icon?: React.ReactNode;
  animation?: Animation;
  animationSize?: number;
  interaction?: Interaction;
  playing?: boolean;
  tooltip: string;
  onClick?: () => void;
  enabled?: boolean;
  rotating?: boolean;
  isDestructive?: boolean;
  size?: 'sm' | 'md';
}> = ({
  icon,
  animation,
  animationSize,
  interaction = 'click-replay',
  playing = false,
  tooltip,
  onClick,
  enabled = true,
  rotating = false,
  isDestructive = false,
  size = 'md',
}) => {
  const [hovered, setHovered] = useState(false);
  const [everHovered, setEverHovered] = useState(false);
  const baseTint = isDestructive
    ? 'var(--studio-status-error, #B91C1C)'
    : 'var(--studio-icon-base, #334155)';
  const hoverTint = isDestructive
    ? 'var(--studio-status-error, #B91C1C)'
    : 'var(--studio-icon-hover, #0284C7)';

  const sizeClass = size === 'sm' ? 'h-6.5 w-6.5' : 'h-8 w-8';
  const effectiveStrokeColor = hovered && enabled ? hoverTint : baseTint;
  const defaultSize = size === 'sm' ? 10 : 12;

  const renderContent = (
    events: {
      onClick?: React.MouseEventHandler<HTMLButtonElement>;
      onMouseEnter?: React.MouseEventHandler<HTMLButtonElement>;
      onMouseLeave?: React.MouseEventHandler<HTMLButtonElement>;
    } = {},
    animatedIconNode?: React.ReactNode,
  ) => (
    <button
      type="button"
      disabled={!enabled}
      aria-label={tooltip}
      aria-busy={playing || rotating || undefined}
      onClick={(e) => {
        events.onClick?.(e);
        onClick?.();
      }}
      onFocus={() => {
        if (animation && !everHovered) setEverHovered(true);
      }}
      onMouseEnter={(e) => {
        events.onMouseEnter?.(e);
        setHovered(true);
        if (animation && !everHovered) setEverHovered(true);
      }}
      onMouseLeave={(e) => {
        events.onMouseLeave?.(e);
        setHovered(false);
      }}
      className={`flex ${sizeClass} items-center justify-center rounded-lg transition-all hover:bg-black/5 dark:hover:bg-white/10 active:scale-95 cursor-pointer disabled:cursor-not-allowed disabled:opacity-45`}
      style={{ color: effectiveStrokeColor }}
    >
      <span className={`inline-flex ${rotating ? 'animate-spin motion-reduce:animate-none' : ''}`}>
        {animatedIconNode ?? icon}
      </span>
    </button>
  );

  const buttonElement =
    animation && (playing || everHovered) ? (
      <StudioAnimatedIcon
        animation={animation}
        fallback={icon}
        size={animationSize ?? defaultSize}
        strokeColor={effectiveStrokeColor}
        interaction={interaction}
        disabled={!enabled}
        playing={playing}
        render={renderContent}
      />
    ) : (
      renderContent()
    );

  return <StudioTooltip text={tooltip}>{buttonElement}</StudioTooltip>;
};

/** 账号邮箱复制微按钮（全视图与精简视图共用：悬停显露复制提示，点击即刻反馈） */
export const AccountEmailCopyButton: React.FC<{
  displayEmail: string;
  customNote?: string | null;
  tooltip: string;
  onCopy?: () => void;
  compact?: boolean;
}> = ({ displayEmail, customNote, tooltip, onCopy, compact = false }) => {
  const [copied, setCopied] = useState(false);
  const timerRef = React.useRef<ReturnType<typeof setTimeout> | null>(null);

  React.useEffect(
    () => () => {
      if (timerRef.current) clearTimeout(timerRef.current);
    },
    [],
  );

  const handleClick = () => {
    onCopy?.();
    setCopied(true);
    if (timerRef.current) clearTimeout(timerRef.current);
    timerRef.current = setTimeout(() => setCopied(false), 1200);
  };

  const trimmedNote = customNote?.trim() ?? '';
  const iconSize = compact ? 10.5 : 11.5;

  return (
    <StudioTooltip text={tooltip} position="below">
      <button
        type="button"
        onClick={handleClick}
        className="group/email flex min-w-0 max-w-full cursor-pointer items-center gap-1 rounded-md px-1 py-0.5 -ml-1 text-left transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_6%,transparent)] focus-visible:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_6%,transparent)]"
      >
        <span
          className={`truncate font-semibold ${compact ? 'text-[13px]' : 'text-[14px]'}`}
          style={{ color: 'var(--studio-text-primary, #0F172A)' }}
        >
          {displayEmail}
        </span>
        {trimmedNote !== '' && (
          <span
            className={`${compact ? 'hidden truncate text-[11px] sm:inline' : 'truncate text-[12px]'} font-medium`}
            style={{ color: 'var(--studio-text-secondary, #334155)' }}
          >
            ({trimmedNote})
          </span>
        )}
        <span
          aria-hidden="true"
          className={`inline-flex shrink-0 items-center transition-opacity duration-150 ${
            copied
              ? 'opacity-100 text-[var(--studio-status-success,#065F46)]'
              : 'opacity-0 text-[var(--studio-icon-muted,#4B5B70)] group-hover/email:opacity-85 group-focus-visible/email:opacity-85'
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
