import type { CSSProperties } from 'react';

type AppRegion = 'drag' | 'no-drag';
type AppRegionStyle = CSSProperties & {
  '--app-region': AppRegion;
  WebkitAppRegion: AppRegion;
};

/**
 * 原生窗口拖拽与交互区域样式（对齐 MyGo 官方 --app-region 与 WebKit 规范）
 */
export const dragRegionStyle: AppRegionStyle = {
  '--app-region': 'drag',
  WebkitAppRegion: 'drag',
  userSelect: 'none',
};

export const noDragStyle: AppRegionStyle = {
  '--app-region': 'no-drag',
  WebkitAppRegion: 'no-drag',
};
