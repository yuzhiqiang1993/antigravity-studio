import React from 'react';

/**
 * 用量统计工作台高性能骨架加载大盘（1:1 镜像方案 C 的 5:7 + 7:5 布局）。
 */

interface BoneProps {
  className?: string;
  width?: number | string;
  height?: number | string;
  radius?: number;
}

const Bone: React.FC<BoneProps> = ({ className = '', width = '100%', height = 12, radius = 6 }) => (
  <div
    className={`relative overflow-hidden ${className}`}
    style={{
      width,
      height,
      borderRadius: radius,
      background: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
    }}
  >
    <div
      className="absolute inset-0 studio-shimmer-sweep"
      style={{
        background: 'linear-gradient(100deg, transparent 20%, rgba(255,255,255,0.5) 50%, transparent 80%)',
      }}
    />
  </div>
);

export const UsageDashboardSkeleton: React.FC = () => (
  <div className="w-full space-y-4">
    {/* 顶部 5:7 双卡骨架 */}
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
      <div className="lg:col-span-5 rounded-2xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[color-mix(in_srgb,var(--md-sys-color-primary)_14%,var(--md-sys-color-surface-container))] p-5 space-y-4">
        <div className="flex items-center justify-between">
          <Bone width={84} height={12} />
          <Bone width={62} height={24} radius={12} />
        </div>
        <div className="space-y-2">
          <Bone width={140} height={30} radius={8} />
          <Bone width={180} height={11} />
        </div>
        <Bone width="100%" height={10} radius={5} />
        <div className="grid grid-cols-3 gap-2">
          <Bone width="80%" height={24} />
          <Bone width="80%" height={24} />
          <Bone width="80%" height={24} />
        </div>
      </div>

      <div className="lg:col-span-7 rounded-2xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[var(--md-sys-color-surface-container-lowest)] p-5 space-y-4">
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4 pb-4 border-b border-[var(--md-sys-color-outline-variant)]/40">
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="space-y-2">
              <Bone width={66} height={11} />
              <Bone width={88} height={22} radius={6} />
            </div>
          ))}
        </div>
        <Bone width="100%" height={10} radius={5} />
        <div className="grid grid-cols-5 gap-2">
          {[0, 1, 2, 3, 4].map((i) => (
            <div key={i} className="space-y-1.5">
              <Bone width="70%" height={10} />
              <Bone width="85%" height={14} />
            </div>
          ))}
        </div>
      </div>
    </div>

    {/* 下半 7:5 主从骨架 */}
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
      <div className="lg:col-span-7 rounded-2xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[var(--md-sys-color-surface-container-lowest)] p-4 space-y-3">
        <div className="flex items-center justify-between">
          <Bone width={120} height={15} />
          <Bone width={116} height={24} radius={8} />
        </div>
        {[0, 1, 2, 3, 4, 5].map((i) => (
          <div key={i} className="flex items-center gap-3 py-1.5">
            <Bone width={20} height={12} />
            <Bone width="28%" height={13} />
            <Bone width="22%" height={8} radius={4} />
            <Bone width="14%" height={12} />
            <Bone width="14%" height={12} />
          </div>
        ))}
      </div>

      <div className="lg:col-span-5 space-y-4">
        <div className="rounded-2xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[var(--md-sys-color-surface-container-lowest)] p-4 space-y-3">
          <div className="flex items-center justify-between">
            <Bone width={90} height={14} />
            <Bone width={104} height={22} radius={8} />
          </div>
          <div style={{ height: 134 }} className="flex items-end gap-2 pt-4">
            {Array.from({ length: 10 }).map((_, i) => (
              <Bone key={i} width="100%" height={`${28 + ((i * 29) % 66)}%`} radius={4} />
            ))}
          </div>
        </div>

        <div className="rounded-2xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[var(--md-sys-color-surface-container-lowest)] p-4 space-y-2.5">
          <div className="flex items-center justify-between">
            <Bone width={96} height={14} />
            <Bone width={56} height={11} />
          </div>
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="flex items-center gap-3 py-1">
              <Bone width={96} height={12} />
              <Bone width="38%" height={8} radius={4} />
              <Bone width={46} height={12} />
            </div>
          ))}
        </div>
      </div>
    </div>
  </div>
);
