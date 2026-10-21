import React from 'react';
import type { AccountModelTab } from './types';

export interface AccountModelTabBarProps {
  selectedTab: AccountModelTab;
  onSelectTab: (tab: AccountModelTab) => void;
  geminiCount: number;
  claudeCount: number;
  isDark: boolean;
  className?: string;
}

/**
 * 账号列表顶栏模型族切换 Segmented Tab 组件（1:1 对齐 CMP AccountModelTabBar.kt）
 *
 * 遵循 Antigravity Studio 全局统一规范，与模型管理、会话管理等模块保持 100% 视觉风格与交互一致。
 * 仅当账号池中存在支持 Claude 的账号时条件展示，支持 Gemini 算力池与 Claude 专享池快速切换。
 */
export const AccountModelTabBar: React.FC<AccountModelTabBarProps> = ({
  selectedTab,
  onSelectTab,
  geminiCount,
  claudeCount,
  isDark,
  className,
}) => {
  const isGemini = selectedTab === 'GEMINI';
  const isClaude = selectedTab === 'CLAUDE';

  return (
    <div
      data-app-region="no-drag"
      className={`inline-flex h-9 items-center p-1 rounded-xl border select-none transition-all ${className ?? ''}`}
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 85%, transparent)',
        borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
      }}
    >
      <button
        type="button"
        onClick={() => onSelectTab('GEMINI')}
        className={`flex items-center gap-1.5 h-full px-3 rounded-lg text-xs transition-all cursor-pointer ${
          isGemini
            ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] font-semibold shadow-xs'
            : 'text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] hover:text-[var(--md-sys-color-on-surface)] font-medium'
        }`}
      >
        <span>Gemini</span>
        <span
          className="px-1.5 py-0.2 rounded-full text-[10px] font-mono transition-colors font-semibold"
          style={{
            backgroundColor: isGemini
              ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 12%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 80%, transparent)',
            color: isGemini
              ? 'var(--md-sys-color-primary, #0284C7)'
              : 'var(--studio-text-muted, #64748B)',
          }}
        >
          {geminiCount}
        </span>
      </button>

      <button
        type="button"
        onClick={() => onSelectTab('CLAUDE')}
        className={`flex items-center gap-1.5 h-full px-3 rounded-lg text-xs transition-all cursor-pointer ${
          isClaude
            ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] font-semibold shadow-xs'
            : 'text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] hover:text-[var(--md-sys-color-on-surface)] font-medium'
        }`}
      >
        <span>Claude</span>
        <span
          className="px-1.5 py-0.2 rounded-full text-[10px] font-mono transition-colors font-semibold"
          style={{
            backgroundColor: isClaude
              ? 'color-mix(in srgb, var(--studio-brand-claude, #C2410C) 12%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 80%, transparent)',
            color: isClaude
              ? 'var(--studio-brand-claude, #C2410C)'
              : 'var(--studio-text-muted, #64748B)',
          }}
        >
          {claudeCount}
        </span>
      </button>
    </div>
  );
};
