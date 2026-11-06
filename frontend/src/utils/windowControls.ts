import React from 'react';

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
