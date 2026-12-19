import React from 'react';
import { StudioButton } from '../../../components/ui/StudioButton';

interface ModernToolButtonProps {
  /** 左侧图标元素 */
  icon: React.ReactNode;
  /** 按钮文案 */
  text: string;
  onClick: () => void;
  /** 是否可点击，默认 true */
  enabled?: boolean;
  /** 是否处于加载中（显示 spinner 并禁用） */
  isLoading?: boolean;
  /** 破坏性操作走描边红色样式 */
  isDestructive?: boolean;
  /** 是否使用 tonal 填充样式，默认 true */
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

  return (
    <StudioButton
      size="sm"
      variant={variant}
      disabled={disabled}
      loading={isLoading}
      icon={icon}
      onClick={disabled ? undefined : onClick}
      className={className}
    >
      <span>{text}</span>
    </StudioButton>
  );
};
