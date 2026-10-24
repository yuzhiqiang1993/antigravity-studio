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
