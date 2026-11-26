import React from 'react';

/**
 * 用量统计页高性能骨架加载大盘。
 *
 * 1. 采用纯 CSS GPU 加速动画（.studio-shimmer-sweep），
 *    彻底消除 rAF 逐帧更新 React Context 导致的每秒 60 次 VDOM 重渲染；
 * 2. 与真实大盘核心模块 1:1 镜像对齐，保证加载过渡无高度跳动。
 */

/** 整盘共享的单一流光动画容器。 */
export const ShimmerProvider: React.FC<{ children: React.ReactNode; durationMs?: number }> = ({
  children,
}) => {
  return <>{children}</>;
};

interface BoneProps {
  className?: string;
  width?: number | string;
  height?: number | string;
  radius?: number;
}

/** 单根骨架条：纯 CSS GPU 加速扫光动画。 */
const Bone: React.FC<BoneProps> = ({ className = '', width = '100%', height = 12, radius = 6 }) => {
  return (
    <div
      className={`relative overflow-hidden ${className}`}
      style={{
        width,
        height,
        borderRadius: radius,
        background: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
      }}
    >
      <div
        className="absolute inset-0 studio-shimmer-sweep"
        style={{
          background: 'linear-gradient(100deg, transparent 20%, rgba(255,255,255,0.55) 50%, transparent 80%)',
        }}
      />
    </div>
  );
};

/** A. Hero KPI 概览骨架（镜像 UsageKpiGrid 的真实结构）。 */
export const UsageKpiGridSkeleton: React.FC = () => (
  <div className="w-full rounded-2xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-high)_88%,transparent)] p-5 space-y-4">
    <div className="flex items-center justify-between gap-4 flex-wrap">
      <div className="flex items-center gap-3.5">
        <Bone width={46} height={46} radius={14} />
        <div className="space-y-2">
          <Bone width={92} height={11} />
          <Bone width={150} height={30} radius={8} />
        </div>
      </div>
      <div className="flex items-center gap-4">
        <div className="space-y-2">
          <Bone width={80} height={10} />
          <Bone width={64} height={20} />
        </div>
        <div className="w-px h-8 bg-[var(--md-sys-color-outline-variant)]/70" />
        <div className="space-y-2">
          <Bone width={80} height={10} />
          <Bone width={72} height={20} />
        </div>
      </div>
    </div>
    <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
      {[0, 1, 2].map((i) => (
        <div key={i} className="rounded-xl border border-[var(--md-sys-color-outline-variant)]/55 bg-[var(--md-sys-color-surface-container-low)]/75 p-4 space-y-2">
          <div className="flex items-center justify-between">
            <Bone width={72} height={11} />
            <Bone width={38} height={11} />
          </div>
          <Bone width="70%" height={22} radius={8} />
          <Bone width="55%" height={10} />
        </div>
      ))}
    </div>
  </div>
);

/** B. 走势图骨架（镜像 UsageTrendChart 的真实结构）。 */
export const UsageTrendChartSkeleton: React.FC = () => (
  <div className="w-full rounded-2xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-high)_88%,transparent)] p-5 space-y-3">
    <div className="flex items-center justify-between">
      <Bone width={110} height={14} />
      <div className="flex items-center gap-3">
        <Bone width={52} height={10} />
        <Bone width={52} height={10} />
        <Bone width={52} height={10} />
      </div>
    </div>
    {/* 绘图区：占位高度与真实图表一致，避免加载完成时高度跳动 */}
    <div style={{ height: 220 }} className="flex items-end gap-1.5">
      {Array.from({ length: 14 }).map((_, i) => (
        <Bone
          key={i}
          width="100%"
          height={`${30 + ((i * 37) % 65)}%`}
          radius={4}
        />
      ))}
    </div>
    <div className="flex items-center justify-between pt-1">
      {Array.from({ length: 5 }).map((_, i) => (
        <Bone key={i} width={34} height={9} />
      ))}
    </div>
  </div>
);

/** C. 热门模型排行与来源分布骨架。 */
export const TopModelsAndSourcesSkeleton: React.FC = () => (
  <div className="w-full rounded-2xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-high)_88%,transparent)] p-5 space-y-3">
    <Bone width={140} height={14} />
    {[0, 1, 2, 3, 4].map((i) => (
      <div key={i} className="flex items-center gap-3">
        <Bone width={22} height={22} radius={11} />
        <div className="flex-1 space-y-1.5">
          <Bone width={`${70 - i * 8}%`} height={11} />
          <Bone width="100%" height={6} radius={3} />
        </div>
        <Bone width={54} height={11} />
      </div>
    ))}
  </div>
);

/**
 * 入口：完整骨架大盘（与真实模块 1:1 镜像）。
 */
export const UsageDashboardSkeleton: React.FC = () => (
  <ShimmerProvider>
    <div className="w-full flex flex-col gap-3.5">
      <UsageKpiGridSkeleton />
      <UsageTrendChartSkeleton />
      <TopModelsAndSourcesSkeleton />
    </div>
  </ShimmerProvider>
);
