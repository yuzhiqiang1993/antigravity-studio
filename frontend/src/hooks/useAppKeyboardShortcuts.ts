import { useEffect } from 'react';
import type { NavTab } from '../types';

/**
 * 桌面端全局快捷键动作枚举
 */
type AppShortcutAction =
  | 'NAVIGATE_OVERVIEW'
  | 'NAVIGATE_ACCOUNTS'
  | 'NAVIGATE_MODELS'
  | 'NAVIGATE_CUSTOMIZE'
  | 'NAVIGATE_SESSIONS'
  | 'NAVIGATE_USAGE'
  | 'NAVIGATE_ACTIVITY'
  | 'NAVIGATE_BACKUP'
  | 'NAVIGATE_SETTINGS'
  | 'TOGGLE_SIDEBAR'
  | 'GLOBAL_REFRESH';

/**
 * 解析键盘事件对应的快捷键动作。
 *
 * - 仅响应 KeyDown；
 * - 必须按住 Ctrl 或 Cmd（Meta）；
 * - 按住 Alt 时不响应；
 * - `Cmd/Ctrl + 1..9` 切换主屏与设置；
 * - `Cmd/Ctrl + ,` 打开设置；
 * - `Cmd/Ctrl + B` 折叠/展开侧边栏；
 * - `Cmd/Ctrl + R` 全局刷新。
 */
function resolveShortcutAction(e: KeyboardEvent): AppShortcutAction | null {
  if (e.type !== 'keydown') return null;
  if (!e.ctrlKey && !e.metaKey) return null;
  if (e.altKey) return null;

  switch (e.key) {
    case '1':
      return 'NAVIGATE_OVERVIEW';
    case '2':
      return 'NAVIGATE_ACCOUNTS';
    case '3':
      return 'NAVIGATE_MODELS';
    case '4':
      return 'NAVIGATE_CUSTOMIZE';
    case '5':
      return 'NAVIGATE_SESSIONS';
    case '6':
      return 'NAVIGATE_USAGE';
    case '7':
      return 'NAVIGATE_ACTIVITY';
    case '8':
      return 'NAVIGATE_BACKUP';
    case '9':
      return 'NAVIGATE_SETTINGS';
    case ',':
      return 'NAVIGATE_SETTINGS';
    case 'b':
    case 'B':
      return 'TOGGLE_SIDEBAR';
    case 'r':
    case 'R':
      return 'GLOBAL_REFRESH';
    default:
      return null;
  }
}

const ACTION_TO_TAB: Partial<Record<AppShortcutAction, NavTab>> = {
  NAVIGATE_OVERVIEW: 'overview',
  NAVIGATE_ACCOUNTS: 'accounts',
  NAVIGATE_MODELS: 'models',
  NAVIGATE_CUSTOMIZE: 'customize',
  NAVIGATE_SESSIONS: 'sessions',
  NAVIGATE_USAGE: 'usage',
  NAVIGATE_ACTIVITY: 'activity',
  NAVIGATE_BACKUP: 'backup',
  NAVIGATE_SETTINGS: 'settings',
};

interface UseAppKeyboardShortcutsOptions {
  onSelectTab: (tab: NavTab) => void;
  onToggleSidebar: () => void;
  onRefreshAll: () => void;
  /** 是否启用，默认 true */
  enabled?: boolean;
}

/**
 * 桌面端顶层物理快捷键调度
 *
 * 挂载于 App 根节点，全局唯一。
 */
export function useAppKeyboardShortcuts({
  onSelectTab,
  onToggleSidebar,
  onRefreshAll,
  enabled = true,
}: UseAppKeyboardShortcutsOptions): void {
  useEffect(() => {
    if (!enabled) return;

    const handler = (e: KeyboardEvent) => {
      const action = resolveShortcutAction(e);
      if (!action) return;

      const target = e.target as HTMLElement | null;
      const tag = target?.tagName?.toLowerCase();
      const isTextInput =
        tag === 'input' ||
        tag === 'textarea' ||
        target?.isContentEditable === true;

      // 文本输入态下仅放行 Cmd/Ctrl+R 与侧边栏折叠，避免吞掉用户输入
      if (isTextInput && action !== 'GLOBAL_REFRESH' && action !== 'TOGGLE_SIDEBAR') {
        return;
      }

      e.preventDefault();

      const tab = ACTION_TO_TAB[action];
      if (tab) {
        onSelectTab(tab);
        return;
      }
      if (action === 'TOGGLE_SIDEBAR') {
        onToggleSidebar();
        return;
      }
      if (action === 'GLOBAL_REFRESH') {
        onRefreshAll();
      }
    };

    window.addEventListener('keydown', handler);
    return () => window.removeEventListener('keydown', handler);
  }, [enabled, onSelectTab, onToggleSidebar, onRefreshAll]);
}
