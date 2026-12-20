import React, { useState } from 'react';
import { useThemeStore } from '../../stores/useThemeStore';

interface StudioAmbientBackgroundProps {
  children: React.ReactNode;
  className?: string;
}

/**
 * 全局环境氛围流光背景容器 (StudioAmbientBackground)
 * - 视口全屏底板：自适应当前内置主题或可插拔外部主题
 * - 安全壁纸层：仅通过 <img src="data:..."> 沙箱图像模式渲染（浏览器原生阻断 SVG 脚本与外链），
 *   加载失败自动静默回退至主题底色，顶部叠柔和可读性渐变遮罩保障高密度面板文字清晰。
 * - 氛围光斑三级扩散：为上层磨砂毛玻璃卡片与透明侧边栏提供沉浸式散射折射光源。
 */
export const StudioAmbientBackground: React.FC<StudioAmbientBackgroundProps> = ({
  children,
  className = '',
}) => {
  const wallpaper = useThemeStore((s) => s.activeExternalTheme?.wallpaper ?? null);
  const reduceMotion = useThemeStore((s) => s.reduceMotion);
  const [failedSrc, setFailedSrc] = useState<string | null>(null);

  const showWallpaper = Boolean(wallpaper?.data_url && wallpaper.data_url !== failedSrc);

  return (
    <div className={`relative h-full w-full overflow-hidden studio-ambient-background ${className}`}>
      {/* 可选外部主题安全壁纸层（严格仅使用 <img> data URL，杜绝内联 DOM 注入） */}
      {showWallpaper && wallpaper && (
        <div className="pointer-events-none absolute inset-0 z-0 overflow-hidden" aria-hidden="true">
          <img
            src={wallpaper.data_url}
            alt=""
            draggable={false}
            onError={() => setFailedSrc(wallpaper.data_url)}
            className="h-full w-full object-cover object-center select-none"
            style={{
              opacity: wallpaper.opacity,
              imageRendering: wallpaper.rendering === 'pixelated' ? 'pixelated' : 'auto',
              transition: reduceMotion ? 'none' : 'opacity 240ms ease',
            }}
          />
          <div className="pointer-events-none absolute inset-0 studio-wallpaper-veil" />
        </div>
      )}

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
