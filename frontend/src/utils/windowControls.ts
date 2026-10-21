import React from 'react';
import { currentWindow, isMyGo } from 'mygo-runtime';

/**
 * 原生窗口拖拽与交互区域样式（对齐 MyGo 官方 --app-region 与 WebKit 规范）
 */
export const dragRegionStyle: React.CSSProperties = {
  ['--app-region' as any]: 'drag',
  WebkitAppRegion: 'drag',
  userSelect: 'none',
} as React.CSSProperties;

export const noDragStyle: React.CSSProperties = {
  ['--app-region' as any]: 'no-drag',
  WebkitAppRegion: 'no-drag',
} as React.CSSProperties;

export const dragRegionProps = {
  style: dragRegionStyle,
  'data-app-region': 'drag',
};

export const noDragProps = {
  style: noDragStyle,
  'data-app-region': 'no-drag',
};

/**
 * 切换窗口最大化 / 还原
 */
export async function toggleWindowMaximize(): Promise<void> {
  if (isMyGo()) {
    try {
      await currentWindow.toggleMaximize();
    } catch (err) {
      console.warn('[WindowControls] Failed to toggle maximize:', err);
    }
  }
}

/**
 * 最小化窗口
 */
export async function minimizeWindow(): Promise<void> {
  if (isMyGo()) {
    try {
      await currentWindow.minimize();
    } catch (err) {
      console.warn('[WindowControls] Failed to minimize window:', err);
    }
  }
}

/**
 * 关闭窗口
 */
export async function closeWindow(): Promise<void> {
  if (isMyGo()) {
    try {
      await currentWindow.close();
    } catch (err) {
      console.warn('[WindowControls] Failed to close window:', err);
    }
  }
}

/**
 * 标题栏双击事件处理器（双击空白处最大化/还原窗口，点击交互元素不触发）
 */
export function handleTitleBarDoubleClick(e: React.MouseEvent): void {
  const target = e.target as HTMLElement | null;
  if (!target) return;

  // 核心防御：点击按钮、输入框、下拉菜单、Tab、滑块等交互元素时，禁止触发窗口缩放
  if (
    target.closest(
      'button, input, textarea, select, a, [role="button"], [role="tab"], [role="menuitem"], [data-no-drag="true"]'
    )
  ) {
    return;
  }

  toggleWindowMaximize();
}
