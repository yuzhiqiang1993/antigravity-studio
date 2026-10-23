import React from 'react';
import type { AccountModelTab } from './types';
import { StudioSegmented } from '../../components/StudioSegmented';

export interface AccountModelTabBarProps {
  selectedTab: AccountModelTab;
  onSelectTab: (tab: AccountModelTab) => void;
  geminiCount: number;
  claudeCount: number;
  isDark?: boolean;
  className?: string;
}

/**
 * 账号列表顶栏模型族切换 Segmented Tab 组件（1:1 对齐 CMP AccountModelTabBar.kt）
 *
 * 现已委托至全局统一 StudioSegmented 组件，搭载圆角矩形滑动指示白卡与零抖动几何适配。
 */
export const AccountModelTabBar: React.FC<AccountModelTabBarProps> = ({
  selectedTab,
  onSelectTab,
  geminiCount,
  claudeCount,
  className,
}) => {
  return (
    <StudioSegmented<AccountModelTab>
      size="md"
      value={selectedTab}
      onChange={onSelectTab}
      className={className}
      options={[
        {
          value: 'GEMINI',
          label: 'Gemini',
          count: geminiCount,
          activeColor: 'var(--md-sys-color-primary, #0284C7)',
        },
        {
          value: 'CLAUDE',
          label: 'Claude',
          count: claudeCount,
          activeColor: 'var(--studio-brand-claude, #C2410C)',
        },
      ]}
    />
  );
};
