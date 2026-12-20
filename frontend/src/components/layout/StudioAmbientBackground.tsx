import React from 'react';

interface StudioAmbientBackgroundProps {
  children: React.ReactNode;
  className?: string;
}

/**
 * 全局环境氛围流光背景容器 (StudioAmbientBackground)
 * 自适应 Studio 自身 4 套原生主题色（极简纯白 / 绯红 / 翡翠绿 / 海蓝）。
 */
export const StudioAmbientBackground: React.FC<StudioAmbientBackgroundProps> = ({
  children,
  className = '',
}) => {
  return (
    <div className={`relative h-full w-full overflow-hidden studio-ambient-background ${className}`}>
      <div
        className="pointer-events-none absolute inset-0 z-0 overflow-hidden studio-ambient-glows"
        aria-hidden="true"
      />
      <div className="relative z-10 flex h-full w-full">{children}</div>
    </div>
  );
};
