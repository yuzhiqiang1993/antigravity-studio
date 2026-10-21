import React from 'react';

export interface StudioAmbientBackgroundProps {
  children: React.ReactNode;
  className?: string;
}

/**
 * 全局环境氛围流光背景容器 (StudioAmbientBackground)
 * 1:1 像素级复刻 CMP StudioAmbientBackground.kt：
 * - 视口全屏底板：自适应当前主题色动态合成流光大底（纯白主题下为绝对纯白 #FFFFFF）
 * - 氛围光斑三级扩散：
 *   1. 右上方主环境光斑 (Primary 强调色柔光漫射，12% 透明度，55vw 广域弥散)
 *   2. 顶部中部次级折射微光 (Tertiary 色相微光，8% 透明度，42vw)
 *   3. 左下方次要环境光斑 (Secondary 漫射，4% 透明度，38vw)
 * 为上层磨砂毛玻璃卡片与透明侧边栏提供沉浸式散射折射光源。
 */
export const StudioAmbientBackground: React.FC<StudioAmbientBackgroundProps> = ({
  children,
  className = '',
}) => {
  return (
    <div className={`relative h-full w-full overflow-hidden studio-ambient-background ${className}`}>
      {/* 动态氛围柔光漫射层 */}
      <div
        className="pointer-events-none absolute inset-0 z-0 overflow-hidden studio-ambient-glows"
        aria-hidden="true"
      />
      {/* 前景内容 */}
      <div className="relative z-10 flex h-full w-full">{children}</div>
    </div>
  );
};
