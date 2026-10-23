import React from 'react';
import type { Animation, EventProps } from 'react-useanimations';
import { StudioAnimatedIcon } from '../../../components/StudioAnimatedIcon';
import { StudioButton } from '../../../components/StudioButton';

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
 * 模型页统一工具按钮，委托给全局公共 StudioButton：
 * - `isDestructive` → variant="destructive-outline"
 * - `isTonal` 为真走 tonal，为假走 outlined
 * - 紧凑尺寸 size="sm" (32px, 8px rounded-lg)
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
  const variant = isDestructive ? 'destructive-outline' : isTonal ? 'tonal' : 'outlined';

  const renderButton = (events: Partial<EventProps> = {}, animatedIcon?: React.ReactNode) => (
    <StudioButton
      size="sm"
      variant={variant}
      disabled={disabled}
      loading={isLoading}
      icon={animatedIcon ?? icon}
      {...(events as any)}
      onClick={disabled ? undefined : onClick}
      className={className}
    >
      <span>{text}</span>
    </StudioButton>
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
  ) : (
    renderButton()
  );
};
