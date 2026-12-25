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

/**
 * 为主工作区顶部栏预留系统右侧窗口按钮（Windows / Linux）避让宽度。
 * macOS 下 --mygo-titlebar-inset-right 为 0px，不改变任何原有间距；
 * 全屏模式下 MyGo 会自动将该变量归零。
 */
export function titleBarRightSafePadding(basePadding = '0px'): string {
  return `calc(${basePadding} + var(--mygo-titlebar-inset-right, 0px))`;
}

export function topBarDragRegionStyle(basePaddingRight: string, extra?: CSSProperties): AppRegionStyle {
  return {
    ...dragRegionStyle,
    paddingRight: titleBarRightSafePadding(basePaddingRight),
    ...extra,
  };
}
