import React from 'react';
import type { AccountModelTab } from './types';
import { StudioSegmented } from '../../components/StudioSegmented';
import { useTranslation } from '../../i18n';

export interface AccountModelTabBarProps {
  selectedTab: AccountModelTab;
  onSelectTab: (tab: AccountModelTab) => void;
  geminiCount: number;
  claudeCount: number;
  size?: 'xs' | 'sm' | 'md';
  variant?: 'dispatch' | 'default';
  isDark?: boolean;
  className?: string;
}

/**
 * 账号列表模型族切换 Segmented Tab 组件（1:1 对齐 CMP AccountModelTabBar.kt）
 *
 * 现已委托至全局统一 StudioSegmented 组件，搭载圆角矩形滑动指示白卡与零抖动几何适配。
 */
export const AccountModelTabBar: React.FC<AccountModelTabBarProps> = ({
  selectedTab,
  onSelectTab,
  geminiCount,
  claudeCount,
  size = 'md',
  variant = 'default',
  className,
}) => {
  const { t } = useTranslation();

  // 若无 Claude 账号，不展示模型族 Tab 切换，彻底避免 Claude 元素泄漏
  if (claudeCount === 0) {
    return null;
  }

  const geminiLabel =
    variant === 'dispatch'
      ? t('accountsAggregatePoolShortTitle') || 'Gemini 调度'
      : 'Gemini';
  const claudeLabel =
    variant === 'dispatch'
      ? t('accountsAggregatePoolClaudeShortTitle') || 'Claude 调度'
      : 'Claude';

  return (
    <StudioSegmented<AccountModelTab>
      size={size}
      value={selectedTab}
      onChange={onSelectTab}
      className={className}
      options={[
        {
          value: 'GEMINI',
          label: geminiLabel,
          count: geminiCount,
          activeColor: 'var(--md-sys-color-primary, #0284C7)',
        },
        {
          value: 'CLAUDE',
          label: claudeLabel,
          count: claudeCount,
          activeColor: 'var(--studio-brand-claude, #C2410C)',
        },
      ]}
    />
  );
};
