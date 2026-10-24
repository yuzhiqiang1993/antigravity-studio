import React from 'react';

export interface HostCardSkeletonProps {
  isDark: boolean;
  className?: string;
}

/**
 * 宿主环境卡片流光骨架屏组件 (HostCardSkeleton)
 * 1:1 对齐 CMP HostCardSkeleton.kt：
 * 在首次启动探测宿主状态时展示，保持与正式卡片严格一致的高度、外轮廓与栅格间距，消除布局突跳与生硬闪烁感。
 * 扫光复用全局 studio-skeleton-shimmer（1200ms，与 CMP durationShimmer 一致）。
 */
export const HostCardSkeleton: React.FC<HostCardSkeletonProps> = ({ isDark, className }) => {
  const shimmer = 'studio-skeleton-shimmer';

  return (
    <div
      className={`rounded-2xl border p-5 flex flex-col justify-between shadow-xs ${className ?? ''}`}
      style={{
        minHeight: 250,
        backgroundColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 70%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 88%, transparent)',
        borderColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-outline) 65%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
      }}
    >
      {/* 1. Header 占位: 图标 + (标题/副标题) + 状态胶囊 */}
      <div className="flex items-start justify-between gap-3">
        <div className="flex items-center gap-3">
          <div className={`w-11 h-11 rounded-xl ${shimmer}`} />
          <div className="space-y-2">
            <div className={`w-28 h-4 rounded-md ${shimmer}`} />
            <div className={`w-20 h-3 rounded-md ${shimmer}`} />
          </div>
        </div>
        <div className={`w-16 h-6 rounded-full ${shimmer}`} />
      </div>

      {/* 2. 核心代理状态嵌板占位 */}
      <div
        className="my-3.5 rounded-xl border p-3 flex items-center justify-between"
        style={{
          backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${
            isDark ? 35 : 50
          }%, transparent)`,
          borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${
            isDark ? 30 : 40
          }%, transparent)`,
        }}
      >
        <div className="flex items-center gap-3">
          <div className={`w-5 h-5 rounded-full ${shimmer}`} />
          <div className="space-y-1.5">
            <div className={`w-16 h-3 rounded-md ${shimmer}`} />
            <div className={`w-36 h-2.5 rounded-md ${shimmer}`} />
          </div>
        </div>
        <div className={`w-11 h-6 rounded-full ${shimmer}`} />
      </div>

      {/* 3. 底部操作按钮组占位 */}
      <div
        className="flex items-center justify-end gap-2 pt-2 border-t"
        style={{
          borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${
            isDark ? 30 : 40
          }%, transparent)`,
        }}
      >
        <div className={`w-8 h-8 rounded-xl ${shimmer}`} />
        <div className={`w-20 h-8 rounded-xl ${shimmer}`} />
      </div>
    </div>
  );
};
