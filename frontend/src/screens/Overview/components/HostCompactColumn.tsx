import React, { useEffect, useRef } from 'react';
import { Server } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type { HostKey, SessionFlowPhase } from '../types';
import { HOST_ICON_SRC, isPhaseFailure, isPhaseInFlight } from '../types';
import { hostBrandColor, hostTopologyColors, isDarkTheme } from './hostTheme';
import {
  useTopologyAppear,
  useTopologyCardMotion,
  useTopologyListFlip,
  useTopologyPresence,
  type TopologyMotionScheduler,
} from './TopologyCardMotion';
import { TopologyPin } from './TopologyPin';

/** 左侧宿主微卡状态（1:1 对齐 CMP `HostCompactNodeState`） */
export interface HostCompactNode {
  hostType: HostKey;
  phase: SessionFlowPhase | null;
  /** 该宿主上当前活跃请求的 requestId（每个请求在卡片右边缘拥有独立端点） */
  requestIds: string[];
}

interface HostCompactColumnProps {
  /** 严格按固定顺序由上而下展示：2.0 -> VS Code -> CLI -> IDE */
  hosts: HostCompactNode[];
  isDark: boolean;
  /** 会话 -> 相对卡片中心的纵向偏移（稳定槽位驱动） */
  anchorOffsets?: Map<string, number>;
  /** 每条会话的独立颜色（requestId -> 色值） */
  sessionColors?: Map<string, string>;
  /** 悬停具体端点时高亮对应光缆 */
  onRequestHover?: (requestId: string | null) => void;
  /** 宿主卡片挂载/尺寸变化时回传真实 DOM 边界（用于连线锚点，严禁硬编码坐标） */
  onAnchorPositioned: (hostType: HostKey, element: HTMLElement) => void;
  /** 卡片动效进行中回调：外层需在此时长内逐帧重测锚点，光缆才能贴着卡片滑动 */
  onMotion?: TopologyMotionScheduler;
  className?: string;
}

/** 各宿主标题 i18n 键（顺序与 HOST_KEYS 一致） */
export const HOST_TITLE_KEY: Record<HostKey, 'hostAppTitle' | 'hostExtensionTitle' | 'hostCliTitle' | 'hostIdeTitle'> = {
  app: 'hostAppTitle',
  extension: 'hostExtensionTitle',
  cli: 'hostCliTitle',
  ide: 'hostIdeTitle',
};

/** 阶段 -> i18n 词条键（1:1 对齐 CMP `Strings.topologyPhaseLabel`） */
export const PHASE_LABEL_KEY: Record<SessionFlowPhase, string> = {
  DISPATCHING: 'phaseForward',
  THINKING: 'phaseThinking',
  STREAMING_BACK: 'phaseStreamingBack',
  COMPLETED: 'phaseCompleted',
  FINISHED: 'phaseFinished',
  FAILED: 'phaseFailed',
  CANCELLED: 'phaseCancelled',
  INTERRUPTED: 'phaseInterrupted',
  UNKNOWN: 'phaseUnknown',
};

const hostKey = (host: HostCompactNode) => host.hostType;

/**
 * 左侧宿主微卡列表（仅展示开启了代理的宿主，宽度 228px，自适应垂直居中）
 *
 * 1:1 对齐 CMP `HostCompactColumn.kt`：
 * 1. 无端口号文本，标题简洁醒目；
 * 2. 前置图标与底部四大宿主卡片完全一致（官方专用矢量图 + 品牌微色背景盒）；
 * 3. 宿主右边缘配备高科技发光同心锚点圆环（由画布绘制，卡片侧仅提供精确边界）。
 */
export const HostCompactColumn: React.FC<HostCompactColumnProps> = ({
  hosts,
  isDark,
  anchorOffsets,
  sessionColors,
  onRequestHover,
  onAnchorPositioned,
  onMotion,
  className,
}) => {
  const entries = useTopologyPresence(hosts, hostKey);
  const layoutKey = JSON.stringify(entries.map((entry) => entry.key));
  const listRef = useRef<HTMLDivElement | null>(null);
  useTopologyListFlip(listRef, layoutKey, onMotion);

  return (
    <div className={className ?? 'w-[228px] shrink-0'} style={{ display: 'flex', alignItems: 'center' }}>
      {entries.length === 0 ? (
        <EmptyHostPlaceholder isDark={isDark} onMotion={onMotion} />
      ) : (
        <div ref={listRef} className="flex w-full flex-col items-center justify-center gap-2" style={{ maxHeight: '100%' }}>
          {entries.map(({ key, item: host, removedAtMs }) => (
            <HostCompactCard
              key={key}
              host={host}
              present={removedAtMs === null}
              layoutKey={layoutKey}
              isDark={isDark}
              anchorOffsets={anchorOffsets}
              sessionColors={sessionColors}
              onRequestHover={onRequestHover}
              onAnchorPositioned={onAnchorPositioned}
              onMotion={onMotion}
            />
          ))}
        </div>
      )}
    </div>
  );
};

const EmptyHostPlaceholder: React.FC<{ isDark: boolean; onMotion?: TopologyMotionScheduler }> = ({ isDark, onMotion }) => {
  const { s } = useTranslation();
  const placeholderRef = useRef<HTMLDivElement | null>(null);
  useTopologyAppear(placeholderRef, onMotion);
  return (
    <div
      ref={placeholderRef}
      className="flex h-[96px] w-full items-center gap-3 rounded-[14px] border px-3.5"
      style={{
        backgroundColor: isDark
          ? 'rgba(15, 23, 42, 0.4)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 80%, transparent)',
        borderColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-outline) 45%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
      }}
    >
      <span
        className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full"
        style={{ backgroundColor: `color-mix(in srgb, var(--md-sys-color-primary) ${isDark ? 12 : 8}%, transparent)` }}
      >
        <Server
          size={18}
          style={{ color: `color-mix(in srgb, var(--md-sys-color-primary) ${isDark ? 65 : 70}%, transparent)` }}
        />
      </span>
      <div className="flex min-w-0 flex-1 flex-col justify-center">
        <span className="truncate text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface)' }}>
          {s.topologyHostUnintegratedTitle}
        </span>
        <span className="truncate text-[11px]" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>
          {s.topologyHostUnintegratedDesc}
        </span>
      </div>
    </div>
  );
};

interface HostCompactCardProps {
  host: HostCompactNode;
  present: boolean;
  layoutKey: string;
  isDark: boolean;
  anchorOffsets?: Map<string, number>;
  sessionColors?: Map<string, string>;
  onRequestHover?: (requestId: string | null) => void;
  onAnchorPositioned: (hostType: HostKey, element: HTMLElement) => void;
  onMotion?: TopologyMotionScheduler;
}

const HostCompactCard: React.FC<HostCompactCardProps> = ({ host, present, layoutKey, isDark, anchorOffsets, sessionColors, onRequestHover, onAnchorPositioned, onMotion }) => {
  const { s } = useTranslation();
  const cardRef = useRef<HTMLDivElement | null>(null);
  useTopologyCardMotion(cardRef, { present, onMotion });
  const pinSnapshot = useRef({ anchorOffsets, sessionColors });
  if (present) pinSnapshot.current = { anchorOffsets, sessionColors };

  // 真实 DOM 边界测量：挂载 + 尺寸变化时回传宿主卡片锚点
  useEffect(() => {
    const element = cardRef.current;
    if (!element) return undefined;
    const report = () => onAnchorPositioned(host.hostType, element);
    report();
    const observer = new ResizeObserver(report);
    observer.observe(element);
    window.addEventListener('resize', report);
    return () => {
      observer.disconnect();
      window.removeEventListener('resize', report);
    };
  }, [host.hostType, onAnchorPositioned, layoutKey]);

  const displayTitle = s[HOST_TITLE_KEY[host.hostType]];
  const phase = host.phase;
  const isWaitingModel = phase === 'THINKING' || phase === 'DISPATCHING';
  const isReplyReceived = phase === 'STREAMING_BACK' || phase === 'COMPLETED';
  const hasActiveSession = phase !== null;
  const isFailure = phase !== null && isPhaseFailure(phase);

  const brandColor = hostBrandColor(host.hostType, isDark);
  const topologyColors = hostTopologyColors(host.hostType, isDark);

  const borderColor = isFailure
    ? 'var(--md-sys-color-error)'
    : isReplyReceived
      ? topologyColors.returnPipe
      : isWaitingModel
        ? brandColor
        : isDark
          ? 'rgba(148, 163, 184, 0.65)'
          : 'var(--md-sys-color-outline-variant)';

  const statusColor = isFailure
    ? 'var(--md-sys-color-error)'
    : isReplyReceived
      ? topologyColors.returnPipe
      : isWaitingModel
        ? brandColor
        : 'var(--md-sys-color-on-surface-variant)';

  const statusText = phase ? (s[PHASE_LABEL_KEY[phase] as keyof typeof s] as string) : null;

  return (
    <div
      ref={cardRef}
      data-topo-host={host.hostType}
      data-topo-motion-key={host.hostType}
      className="relative w-full overflow-hidden rounded-[12px]"
      style={{
        height: 52,
        backgroundColor: isDark ? 'rgba(15, 23, 42, 0.65)' : 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 94%, transparent)',
        border: `${hasActiveSession ? 1.2 : 1}px solid ${borderColor}`,
        pointerEvents: present ? undefined : 'none',
      }}
    >
      {/* 活跃等待态：顶部品牌色柔和呼吸渐变（1:1 对齐 CMP drawBehind 垂直渐变） */}
      {isWaitingModel && (
        <div
          className="pointer-events-none absolute inset-x-0 top-0"
          aria-hidden="true"
          style={{
            height: '85%',
            background: `linear-gradient(to bottom, ${hexToRgba(brandColor, 0.07)}, ${hexToRgba(brandColor, 0.022)} 45%, transparent)`,
            animation: 'studio-breathing 1800ms cubic-bezier(0.4, 0, 0.2, 1) infinite',
          }}
        />
      )}
      {!isWaitingModel && isReplyReceived && (
        <div
          className="pointer-events-none absolute inset-x-0 top-0"
          aria-hidden="true"
          style={{
            height: '85%',
            background: `linear-gradient(to bottom, ${hexToRgba(topologyColors.returnPipe, isDark ? 0.08 : 0.05)}, ${hexToRgba(topologyColors.returnPipe, isDark ? 0.02 : 0.01)} 45%, transparent)`,
          }}
        />
      )}

      <div className="relative flex h-full w-full items-center gap-2.5 px-2.5">
        {/* 品牌矢量图标容器（圆角方形，与下方宿主卡片 100% 对齐） */}
        <span
          className="flex h-[30px] w-[30px] shrink-0 items-center justify-center rounded-[8px]"
          style={{ backgroundColor: hexToRgba(brandColor, isDark ? 0.18 : 0.1) }}
        >
          <img
            src={HOST_ICON_SRC[host.hostType]}
            alt=""
            className="h-[19px] w-[19px]"
            style={{ filter: brandIconFilter(host.hostType) }}
            draggable={false}
          />
        </span>

        <div className="flex min-w-0 flex-1 flex-col justify-center">
          <span className="truncate text-[13px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface)' }}>
            {displayTitle}
          </span>
          {statusText && (
            <span className="mt-0.5 truncate text-[11px] font-medium" style={{ color: statusColor }}>
              {statusText}
            </span>
          )}
        </div>
      </div>

      {/* 右边缘：每个活跃请求一枚独立端点半圆（与左侧卡片裁切后的形状一致） */}
      {host.requestIds.map((requestId) => {
        const offset = pinSnapshot.current.anchorOffsets?.get(requestId) ?? 0;
        const color = pinSnapshot.current.sessionColors?.get(requestId) ?? topologyColors.returnPipe;
        return (
          <TopologyPin
            key={requestId}
            side="right"
            top={`calc(50% + ${offset}px)`}
            ringColor={hexToRgba(color, 0.9)}
            dotColor={color}
            requestId={requestId}
            onHover={onRequestHover}
          />
        );
      })}
    </div>
  );
};

// =============================================================================
// 工具
// =============================================================================

function hexToRgba(color: string, alpha: number): string {
  const value = String(color ?? '').trim();
  if (value.startsWith('rgb')) {
    const nums = value
      .replace(/[^\d.,]/g, '')
      .split(',')
      .map((v) => Number.parseFloat(v));
    if (nums.length >= 3) return `rgba(${nums[0]}, ${nums[1]}, ${nums[2]}, ${alpha})`;
    return value;
  }
  const hex = value.replace('#', '');
  if (hex.length !== 6 && hex.length !== 3) return value;
  const full =
    hex.length === 3
      ? hex
          .split('')
          .map((c) => c + c)
          .join('')
      : hex;
  const r = Number.parseInt(full.slice(0, 2), 16);
  const g = Number.parseInt(full.slice(2, 4), 16);
  const b = Number.parseInt(full.slice(4, 6), 16);
  return `rgba(${r}, ${g}, ${b}, ${alpha})`;
}

/** 让官方单色 SVG 图标跟随宿主品牌色（1:1 对齐 CMP `Icon(tint = hostBrandColor)`） */
function brandIconFilter(hostType: HostKey): string {
  switch (hostType) {
    case 'app':
      return 'invert(38%) sepia(93%) saturate(2100%) hue-rotate(203deg) brightness(96%) contrast(96%)';
    case 'extension':
      return 'invert(31%) sepia(76%) saturate(3100%) hue-rotate(258deg) brightness(92%) contrast(94%)';
    case 'cli':
      return 'invert(45%) sepia(71%) saturate(1400%) hue-rotate(112deg) brightness(92%) contrast(92%)';
    case 'ide':
      return 'invert(48%) sepia(79%) saturate(1900%) hue-rotate(346deg) brightness(98%) contrast(94%)';
    default:
      return 'none';
  }
}

/** 供其他组件复用的暗色判定（避免重复实现） */
export const resolveIsDark = isDarkTheme;

export { isPhaseInFlight };
