import React from 'react';

export interface HostCardSkeletonProps {
  isDark: boolean;
  className?: string;
}

/**
 * 宿主环境卡片流光骨架屏组件 (HostCardSkeleton)
 * 1:1 对齐 CMP HostCardSkeleton.kt：
 * 在首次启动探测宿主状态时展示，保持与正式卡片严格一致的高度、外轮廓与栅格间距，消除布局突跳与生硬闪烁感。
 */
export const HostCardSkeleton: React.FC<HostCardSkeletonProps> = ({ isDark, className }) => {
  const shimmerBg = isDark ? 'bg-slate-800/80' : 'bg-slate-200/80';
  const shimmerSubtle = isDark ? 'bg-slate-800/50' : 'bg-slate-200/50';

  return (
    <div
      className={`rounded-2xl border p-5 flex flex-col justify-between shadow-xs animate-pulse ${
        isDark ? 'bg-slate-900/80 border-slate-800' : 'bg-white border-slate-200/90'
      } ${className ?? ''}`}
      style={{ minHeight: 250 }}
    >
      {/* 1. Header 占位: 图标 + (标题/副标题) + 状态胶囊 */}
      <div className="flex items-start justify-between gap-3">
        <div className="flex items-center gap-3">
          <div className={`w-11 h-11 rounded-xl ${shimmerBg}`} />
          <div className="space-y-2">
            <div className={`w-28 h-4 rounded-md ${shimmerBg}`} />
            <div className={`w-20 h-3 rounded-md ${shimmerSubtle}`} />
          </div>
        </div>
        <div className={`w-16 h-6 rounded-full ${shimmerBg}`} />
      </div>

      {/* 2. 核心代理状态嵌板占位 */}
      <div
        className={`my-3.5 rounded-xl border p-3 flex items-center justify-between ${
          isDark
            ? 'bg-slate-950/40 border-slate-800/60'
            : 'bg-slate-50/60 border-slate-200/60'
        }`}
      >
        <div className="flex items-center gap-3">
          <div className={`w-5 h-5 rounded-full ${shimmerSubtle}`} />
          <div className="space-y-1.5">
            <div className={`w-16 h-3 rounded-md ${shimmerBg}`} />
            <div className={`w-36 h-2.5 rounded-md ${shimmerSubtle}`} />
          </div>
        </div>
        <div className={`w-11 h-6 rounded-full ${shimmerSubtle}`} />
      </div>

      {/* 3. 底部操作按钮组占位 */}
      <div className="flex items-center justify-end gap-2 pt-2 border-t border-slate-100 dark:border-slate-800/60">
        <div className={`w-8 h-8 rounded-xl ${shimmerSubtle}`} />
        <div className={`w-20 h-8 rounded-xl ${shimmerBg}`} />
      </div>
    </div>
  );
};

