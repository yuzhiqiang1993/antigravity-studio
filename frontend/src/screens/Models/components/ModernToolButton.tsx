import React from 'react';
import { Loader2 } from 'lucide-react';
import type { Animation, EventProps } from 'react-useanimations';
import { StudioAnimatedIcon } from '../../../components/StudioAnimatedIcon';

export interface ModernToolButtonProps {
  /** 左侧图标元素 */
  icon: React.ReactNode;
  /** Optional micro-interaction; the static icon remains the reduced-motion fallback. */
  animation?: Animation;
  /** 按钮文案 */
  text: string;
  onClick: () => void;
  /** 是否可点击，默认 true */
  enabled?: boolean;
  /** 是否处于加载中（显示 spinner 并禁用） */
  isLoading?: boolean;
  /** 破坏性操作走描边红色样式（1:1 对齐 CMP `isDestructive`） */
  isDestructive?: boolean;
  /** 是否使用 tonal 填充样式，默认 true（1:1 对齐 CMP `isTonal = true`） */
  isTonal?: boolean;
  className?: string;
}

/**
 * 模型页统一工具按钮（1:1 对齐 CMP `ModernToolButton`）：
 * - `isDestructive` → 描边 + 错误色；
 * - 否则 `isTonal` 为真走 primary-container 填充，为假走中性描边；
 * - `isLoading` 时展示旋转指示器并锁死点击。
 */
export const ModernToolButton: React.FC<ModernToolButtonProps> = ({
  icon,
  animation,
  text,
  onClick,
  enabled = true,
  isLoading = false,
  isDestructive = false,
  isTonal = true,
  className,
}) => {
  const disabled = !enabled || isLoading;

  const base =
    'inline-flex h-[32px] shrink-0 items-center gap-1.5 rounded-lg px-2.5 text-xs font-medium transition-all duration-150 select-none whitespace-nowrap';

  const style: React.CSSProperties = isDestructive
    ? {
        backgroundColor: 'transparent',
        border: '1px solid color-mix(in srgb, var(--md-sys-color-error, #B91C1C) 55%, transparent)',
        color: 'var(--md-sys-color-error, #B91C1C)',
      }
    : isTonal
      ? {
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 70%, transparent)',
          border: '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)',
          color: 'var(--md-sys-color-on-surface-variant, #475569)',
        }
      : {
          backgroundColor: 'transparent',
          border: '1px solid var(--md-sys-color-outline-variant, #CBD5E1)',
          color: 'var(--md-sys-color-on-surface, #0F172A)',
        };

  const renderButton = (events: Partial<EventProps> = {}, animatedIcon?: React.ReactNode) => (
    <button
      {...events}
      type="button"
      onClick={disabled ? undefined : onClick}
      disabled={disabled}
      className={`${base} ${
        disabled
          ? 'cursor-not-allowed opacity-55'
          : isDestructive
            ? 'cursor-pointer hover:bg-red-500/10 active:scale-[0.98]'
            : isTonal
              ? 'cursor-pointer hover:bg-slate-200/80 dark:hover:bg-slate-700/60 active:scale-[0.98]'
              : 'cursor-pointer hover:bg-black/5 dark:hover:bg-white/5 active:scale-[0.98]'
      } ${className ?? ''}`}
      style={style}
    >
      <span className="flex shrink-0 items-center justify-center">
        {animatedIcon ?? (isLoading ? <Loader2 size={14} className="animate-spin" /> : icon)}
      </span>
      <span>{text}</span>
    </button>
  );

  return animation ? (
    <StudioAnimatedIcon
      animation={animation}
      fallback={icon}
      size={14}
      disabled={disabled}
      playing={isLoading}
      render={renderButton}
    />
  ) : renderButton();
};
