import React, { useLayoutEffect, useRef } from 'react';
import { Clock, Route } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioMarqueeBorder } from '../../../components/StudioMarqueeBorder';
import type { TargetCardNode } from '../types';
import {
  composeModelLabel,
  maskOverviewEmail,
  quotaBadgeColor,
} from '../types';
import { formatQuotaPercent } from '../../../utils/quotaFormat';
import { deeperServingStreamerColor, hostTopologyColors, modelBrandColor } from './hostTheme';
import {
  useTopologyAppear,
  useTopologyCardMotion,
  useTopologyListFlip,
  useTopologyPresence,
  type TopologyMotionScheduler,
} from './TopologyCardMotion';
import { TopologyPin } from './TopologyPin';
import { ContextUsageIndicator } from '../../../components/ContextUsageIndicator';
import { resolveModelContextProfile } from '../../../utils/modelContextWindow';
import { useModelStore } from '../../../stores/useModelStore';

interface SessionCompactColumnProps {
  /** 已按稳定顺序排列的目标卡片 */
  cards: TargetCardNode[];
  isDark: boolean;
  isPrivacy: boolean;
  /** 会话 → 相对卡片中心的纵向偏移（稳定槽位驱动） */
  anchorOffsets?: Map<string, number>;
  /** 每条会话的独立颜色（requestId -> 色值） */
  sessionColors?: Map<string, string>;
  /** 悬停具体端点时高亮对应光缆 */
  onRequestHover?: (requestId: string | null) => void;
  /** 卡片挂载/尺寸变化时回传真实 DOM 边界（用于连线锚点，严禁硬编码坐标） */
  onAnchorPositioned: (key: string, element: HTMLElement) => void;
  /** 静息待命卡片左边缘无形物理接入点 */
  onIdleAnchorPositioned: (element: HTMLElement) => void;
  /** 卡片动效进行中回调：外层需在此时长内逐帧重测锚点，光缆才能贴着卡片滑动 */
  onMotion?: TopologyMotionScheduler;
  className?: string;
}

const cardKey = (card: TargetCardNode) => card.key;

/**
 * 右侧目标节点微卡列表（按 账号 + 模型 聚合，自适应三行固定高度）
 *
 * 1:1 对齐 CMP `SessionCompactColumn.kt`：
 * 1. 同一个账号和模型只聚合展示一张卡片，多个并发会话共用该目标节点卡片；
 * 2. 只有不同账号，或同一个账号不同模型时，才分为多张卡片；
 * 3. 当有多个并发会话接入同一卡片时，左侧锚点支持多会话独立光缆平顺汇入。
 */
export const SessionCompactColumn: React.FC<SessionCompactColumnProps> = ({
  cards,
  isDark,
  isPrivacy,
  anchorOffsets,
  sessionColors,
  onRequestHover,
  onAnchorPositioned,
  onIdleAnchorPositioned,
  onMotion,
  className,
}) => {
  const { s } = useTranslation();
  const entries = useTopologyPresence(cards, cardKey);
  const layoutKey = JSON.stringify(entries.map((entry) => entry.key));
  const listRef = useRef<HTMLDivElement | null>(null);
  useTopologyListFlip(listRef, layoutKey, onMotion);

  return (
    <div
      className={className ?? 'shrink-0 transition-all duration-200'}
      style={{
        display: 'flex',
        alignItems: 'center',
        // 空态时紧凑收敛 (280px ~ 320px)；有会话时保持稳定响应式宽度，避免流式指标到达后宽度跳变带动光缆抖动
        width: entries.length === 0 ? 'clamp(280px, 20vw, 320px)' : 'clamp(336px, 25.5vw, 420px)',
        maxWidth: '100%',
      }}
    >
      {entries.length === 0 ? (
        <IdleSessionCard isDark={isDark} onIdleAnchorPositioned={onIdleAnchorPositioned} onMotion={onMotion} />
      ) : (
        <div ref={listRef} className="relative flex w-full flex-col items-center justify-center gap-3" style={{ maxHeight: '100%' }}>
          {entries.map(({ key, item: card, removedAtMs }) => (
            <TargetCardItem
              key={key}
              card={card}
              present={removedAtMs === null}
              layoutKey={layoutKey}
              isDark={isDark}
              isPrivacy={isPrivacy}
              anchorOffsets={anchorOffsets}
              sessionColors={sessionColors}
              onRequestHover={onRequestHover}
              onAnchorPositioned={onAnchorPositioned}
              onMotion={onMotion}
            />
          ))}
        </div>
      )}
      {/* 静默引用，确保 idle 文案在两种分支下均被消费 */}
      <span className="sr-only">{s.routingIdleTitle}</span>
    </div>
  );
};

const IdleSessionCard: React.FC<{
  isDark: boolean;
  onIdleAnchorPositioned: (element: HTMLElement) => void;
  onMotion?: TopologyMotionScheduler;
}> = ({ isDark, onIdleAnchorPositioned, onMotion }) => {
  const { s } = useTranslation();
  const anchorRef = useRef<HTMLSpanElement | null>(null);
  const cardRef = useRef<HTMLDivElement | null>(null);
  useTopologyAppear(cardRef, onMotion);

  useLayoutEffect(() => {
    const element = anchorRef.current;
    if (!element) return undefined;
    const report = () => onIdleAnchorPositioned(element);
    report();
    const observer = new ResizeObserver(report);
    observer.observe(element);
    window.addEventListener('resize', report);
    return () => {
      observer.disconnect();
      window.removeEventListener('resize', report);
    };
  }, [onIdleAnchorPositioned]);

  return (
    <div
      ref={cardRef}
      className="relative h-[106px] w-full overflow-hidden rounded-2xl border shadow-2xs transition-all duration-300"
      data-topo-idle-card="true"
      style={{
        backgroundColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 60%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 88%, transparent)',
        borderColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-outline) 45%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
        backdropFilter: 'blur(10px)',
      }}
    >
      {/* 左边缘物理接驳端口端子 (Jack Pin - 统一内半圆微环，待命态无工作波纹) */}
      <TopologyPin
        side="left"
        top="50%"
        ringColor="color-mix(in srgb, var(--md-sys-color-primary) 90%, transparent)"
        dotColor="var(--md-sys-color-primary)"
        isActive={false}
      />
      {/* 隐藏的几何测量点 */}
      <span ref={anchorRef} className="absolute left-0 top-1/2 h-px w-px" aria-hidden="true" />

      {/* 右上角在线待命节点标识 */}
      <div className="absolute top-2.5 right-3 flex items-center gap-1 px-1.5 py-0.5 rounded-full text-[9px] font-medium bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] text-[var(--studio-text-accent)] border border-[color-mix(in_srgb,var(--md-sys-color-primary)_20%,transparent)] shadow-2xs">
        <span className="w-1.5 h-1.5 rounded-full bg-[var(--md-sys-color-primary)] animate-pulse" />
        <span>待命监听</span>
      </div>

      <div className="flex h-full w-full flex-col items-center justify-center gap-1.5 px-4 py-3">
        <div className="flex items-center justify-center w-8 h-8 rounded-full bg-[color-mix(in_srgb,var(--md-sys-color-primary)_12%,transparent)] border border-[color-mix(in_srgb,var(--md-sys-color-primary)_25%,transparent)] shadow-[0_0_12px_rgba(2,132,199,0.18)] shrink-0">
          <Route
            size={18}
            style={{ color: 'var(--md-sys-color-primary)' }}
          />
        </div>
        <span className="text-[13px] font-bold text-slate-800 dark:text-slate-100">
          {s.routingIdleTitle}
        </span>
        <span
          className="text-center text-[11px] leading-4 text-slate-500 dark:text-slate-400"
        >
          {s.routingIdleDesc}
        </span>
      </div>
    </div>
  );
};

interface TargetCardItemProps {
  card: TargetCardNode;
  present: boolean;
  layoutKey: string;
  isDark: boolean;
  isPrivacy: boolean;
  anchorOffsets?: Map<string, number>;
  sessionColors?: Map<string, string>;
  onRequestHover?: (requestId: string | null) => void;
  onAnchorPositioned: (key: string, element: HTMLElement) => void;
  onMotion?: TopologyMotionScheduler;
}

const TargetCardItem: React.FC<TargetCardItemProps> = ({
  card,
  present,
  layoutKey,
  isDark,
  isPrivacy,
  anchorOffsets,
  sessionColors,
  onRequestHover,
  onAnchorPositioned,
  onMotion,
}) => {
  const { s } = useTranslation();
  const config = useModelStore((state) => state.config);
  const officialCatalog = useModelStore((state) => state.officialCatalog);
  const cardRef = useRef<HTMLDivElement | null>(null);
  useTopologyCardMotion(cardRef, { present, dataAlpha: card.exitAlpha, onMotion });
  const pinSnapshot = useRef({ anchorOffsets, sessionColors });
  if (present) pinSnapshot.current = { anchorOffsets, sessionColors };

  useLayoutEffect(() => {
    const element = cardRef.current;
    if (!element) return undefined;
    const report = () => onAnchorPositioned(card.key, element);
    report();
    const observer = new ResizeObserver(report);
    observer.observe(element);
    window.addEventListener('resize', report);
    return () => {
      observer.disconnect();
      window.removeEventListener('resize', report);
    };
  }, [card.key, onAnchorPositioned, layoutKey]);

  const modelColor = modelBrandColor(card.modelName, isDark);
  const topologyColors = hostTopologyColors(card.sourceHost, isDark);

  // 提取接入当前目标卡片的光缆连线实际颜色（与 TopologyCanvas / TopologyPin 严格 1:1 同源）
  const primaryRequestId = card.requestIds[0];
  const cableColor =
    (primaryRequestId ? (sessionColors?.get(primaryRequestId) ?? pinSnapshot.current.sessionColors?.get(primaryRequestId)) : undefined)
    ?? topologyColors.returnPipe;

  // 边框色：跟随左侧光缆连线的实际颜色（cableColor），实现全链路拓扑色彩贯通
  const borderColor = (() => {
    const cableAlpha = (percent: number) => `color-mix(in srgb, ${cableColor} ${percent}%, transparent)`;
    switch (card.phase) {
      case 'COMPLETED':
        return cableAlpha(isDark ? 55 : 35);
      case 'STREAMING_BACK':
      case 'THINKING':
      case 'DISPATCHING':
        return cableAlpha(isDark ? 60 : 40);
      case 'FAILED':
      case 'INTERRUPTED':
      case 'CANCELLED':
        return 'color-mix(in srgb, var(--md-sys-color-error) 40%, transparent)';
      default:
        return cableAlpha(isDark ? 45 : 30);
    }
  })();

  // 状态徽标配色（对齐 CMP `phaseColor`）：完成/回传为绿色，分发/思考为主色（浅色模式采用高对比深蓝 Sky-700）
  const statusColor = (() => {
    switch (card.phase) {
      case 'COMPLETED':
      case 'STREAMING_BACK':
        return isDark ? '#34D399' : '#059669';
      case 'THINKING':
      case 'DISPATCHING':
        return isDark ? '#38BDF8' : '#0369A1';
      case 'FAILED':
      case 'INTERRUPTED':
      case 'CANCELLED':
        return 'var(--md-sys-color-error)';
      default:
        return 'var(--md-sys-color-on-surface-variant)';
    }
  })();

  // 直连真理源：跑马灯仅在底层执行状态切实为 WORKING 且节点尚未进入淡出退场时点亮
  const isServingActive = present && card.isActivelyWorking && card.exitAlpha >= 1;
  const deeperStreamerColor = deeperServingStreamerColor(cableColor, isDark);

  const displayAccount =
    isPrivacy && card.isOfficial ? maskOverviewEmail(card.accountEmailOrProvider) : card.accountEmailOrProvider;
  const modelLabel = composeModelLabel(card.modelName, card.inferenceTier);
  const clientLabel = card.clientSourceNames.join(', ');
  const routeLabel = clientLabel ? `${clientLabel} · ${modelLabel}` : modelLabel;
  // 会话已用耗时统一保留两位小数展示，原始 token 数不做千分位
  const elapsedLabel = `${card.elapsedSeconds.toFixed(2)}s`;
  const ctxText =
    card.contextTokens != null && card.contextTokens > 0
      ? card.contextTokens < 1000
        ? `${card.contextTokens}`
        : card.contextTokens < 1_000_000
          ? `${(card.contextTokens / 1000).toFixed(1).replace(/\.0$/, '')}k`
          : `${(card.contextTokens / 1_000_000).toFixed(2)}M`
      : null;
  const quotaValue = card.quotaPercent ?? card.fiveHourQuotaPercent;
  const hasQuotaBadge = card.isOfficial && quotaValue !== null && Boolean(card.quotaBadgeText);

  return (
    <div
      ref={cardRef}
      className="relative w-full rounded-[12px]"
      data-topo-card-key={card.key}
      data-topo-motion-key={card.key}
      style={{ pointerEvents: present && card.exitAlpha > 0 ? undefined : 'none' }}
    >
      <StudioMarqueeBorder
        enabled={isServingActive}
        cornerRadius={12}
        strokeWidth={1.6}
        glowWidth={4}
        beamRatio={0.34}
        primaryColor={deeperStreamerColor}
        accentColor={`color-mix(in srgb, ${cableColor} ${isDark ? 55 : 85}%, transparent)`}
        className="rounded-[12px]"
      >
        <div
          className="flex w-full flex-col justify-between overflow-hidden rounded-[12px] border"
          style={{
            // 固定卡片高度：三行结构（账号+状态 / 来源·模型+配额 / 耗时·速率·Token+上下文）
            // 杜绝长文本撑高导致相邻卡片挤在一起或端点均分出现上下偏斜
            height: 94,
            minHeight: 94,
            boxSizing: 'border-box',
            backgroundColor: isDark ? 'rgba(15, 23, 42, 0.9)' : 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 95%, transparent)',
            borderColor,
            borderWidth: 1.2,
            transition: 'border-color 300ms linear',
          }}
        >
          {/* 上层主体：第 1 行账号与状态，第 2 行来源·模型与配额 */}
          <div className="flex min-h-0 flex-1 flex-col justify-center gap-1.5 px-3.5 pt-2 pb-1.5">
            {/* 第 1 行：账号/邮箱 + 子代理微标（左） | 阶段状态标签（右） */}
            <div className="flex h-5 w-full min-w-0 items-center justify-between gap-2">
              <div className="flex min-w-0 flex-1 items-center gap-1.5 overflow-hidden">
                <span
                  className="min-w-0 truncate text-[13.5px] font-semibold leading-5"
                  style={{ color: 'var(--md-sys-color-on-surface)' }}
                  title={displayAccount}
                >
                  {displayAccount}
                </span>

                {card.isSubagent && (
                  <span
                    className="shrink-0 whitespace-nowrap rounded-[4px] border px-1.5 py-0.5 text-[10.5px] font-bold leading-none"
                    style={{
                      backgroundColor: `color-mix(in srgb, var(--md-sys-color-tertiary) ${isDark ? 20 : 12}%, transparent)`,
                      borderColor: `color-mix(in srgb, var(--md-sys-color-tertiary) ${isDark ? 50 : 35}%, transparent)`,
                      color: 'var(--md-sys-color-tertiary)',
                    }}
                  >
                    {s.topologySubagentBadge}
                  </span>
                )}
              </div>

              <span
                className="inline-flex shrink-0 items-center whitespace-nowrap rounded-[4px] border px-1.5 py-0.5 text-[11px] font-bold leading-none"
                style={{
                  backgroundColor: `color-mix(in srgb, ${statusColor} ${isDark ? 15 : 10}%, transparent)`,
                  borderColor: `color-mix(in srgb, ${statusColor} ${isDark ? 45 : 35}%, transparent)`,
                  color: statusColor,
                }}
              >
                {s[phaseLabelKey(card.phase) as keyof typeof s] as string}
              </span>
            </div>

            {/* 第 2 行：客户端来源 · 模型名称（左） | 额度徽标（右） */}
            <div className="flex h-5 w-full min-w-0 items-center justify-between gap-2">
              <span
                className="min-w-0 flex-1 truncate text-[12px] font-semibold leading-5"
                style={{ color: modelColor }}
                title={routeLabel}
              >
                {routeLabel}
              </span>

              {/* 配额徽标：目标模型有 5h 显示 5h，无 5h 尝试显示周额度（如 Argon）；三方模型或都获取不到时不显示 */}
              {hasQuotaBadge && quotaValue !== null && (
                <span
                  className="inline-flex shrink-0 items-center whitespace-nowrap rounded-[4px] border px-1.5 py-0.5 font-mono text-[10px] font-semibold leading-none tabular-nums"
                  style={{
                    backgroundColor: `color-mix(in srgb, ${quotaBadgeColor(quotaValue, isDark)} ${isDark ? 15 : 10}%, transparent)`,
                    borderColor: `color-mix(in srgb, ${quotaBadgeColor(quotaValue, isDark)} ${isDark ? 35 : 25}%, transparent)`,
                    color: quotaBadgeColor(quotaValue, isDark),
                  }}
                >
                  {card.quotaWindow === 'weekly'
                    ? `${s.accountsPoolQuotaWeeklyLabel} ${formatQuotaPercent(quotaValue)}%`
                    : `${s.accountsPoolQuotaFiveHourLabel} ${formatQuotaPercent(quotaValue)}%`}
                </span>
              )}
            </div>
          </div>

          {/* 第 3 行：实时遥测底栏（左：耗时 · 速率 · Token；右：可点击上下文指示器） */}
          <div
            className="flex h-[28px] w-full shrink-0 items-center justify-between gap-2 border-t px-3.5 font-mono text-[11px] tabular-nums"
            style={{
              borderColor: isDark ? 'rgba(148, 163, 184, 0.14)' : 'rgba(148, 163, 184, 0.22)',
              backgroundColor: isDark
                ? 'rgba(30, 41, 59, 0.42)'
                : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 36%, transparent)',
            }}
          >
            <div className="flex min-w-0 flex-1 items-center gap-1.5 overflow-hidden whitespace-nowrap">
              <span className="inline-flex shrink-0 items-center gap-1 font-medium text-slate-700 dark:text-slate-200">
                <Clock size={11} className="shrink-0 text-slate-400 dark:text-slate-500" />
                <span>{elapsedLabel}</span>
              </span>

              {card.tokensPerSecond != null && card.tokensPerSecond > 0 && (
                <>
                  <span aria-hidden="true" className="shrink-0 text-slate-300 dark:text-slate-600">·</span>
                  <span className="shrink-0 font-semibold text-sky-700 dark:text-sky-300">
                    {Math.round(card.tokensPerSecond)} tok/s
                  </span>
                </>
              )}

              {card.tokenCount !== null && card.tokenCount > 0 && (
                <>
                  <span aria-hidden="true" className="shrink-0 text-slate-300 dark:text-slate-600">·</span>
                  <span
                    className="min-w-0 truncate font-medium text-slate-500 dark:text-slate-400"
                    title={`${card.tokenCount} tokens`}
                  >
                    {card.tokenCount} tokens
                  </span>
                </>
              )}
            </div>

            {ctxText && (
              <div className="shrink-0 flex items-center">
                <ContextUsageIndicator
                  contextTokens={card.contextTokens}
                  contextLimit={resolveModelContextProfile(card.modelName, config, officialCatalog)}
                  breakdown={card.contextBreakdown}
                  size="xs"
                  className="!py-0.5 !px-1.5 text-[11px]"
                >
                  <span className="whitespace-nowrap font-semibold text-indigo-700 dark:text-indigo-300">
                    Ctx {ctxText}
                  </span>
                </ContextUsageIndicator>
              </div>
            )}
          </div>
        </div>
      </StudioMarqueeBorder>

      {/* 左边缘：每个活跃请求一枚独立端点半圆（与宿主卡片保持同一几何） */}
      {card.requestIds.map((requestId) => {
        const offset = pinSnapshot.current.anchorOffsets?.get(requestId) ?? 0;
        const color = pinSnapshot.current.sessionColors?.get(requestId) ?? topologyColors.returnPipe;
        return (
          <TopologyPin
            key={requestId}
            side="left"
            top={`calc(50% + ${offset}px)`}
            ringColor={`color-mix(in srgb, ${color} 90%, transparent)`}
            dotColor={color}
            requestId={requestId}
            onHover={onRequestHover}
            isActive={true}
          />
        );
      })}
    </div>
  );
};

/** 阶段 -> i18n 键 */
function phaseLabelKey(phase: TargetCardNode['phase']): string {
  switch (phase) {
    case 'DISPATCHING':
      return 'phaseForward';
    case 'THINKING':
      return 'phaseThinking';
    case 'STREAMING_BACK':
      return 'phaseStreamingBack';
    case 'COMPLETED':
      return 'phaseCompleted';
    case 'FINISHED':
      return 'phaseFinished';
    case 'FAILED':
      return 'phaseFailed';
    case 'CANCELLED':
      return 'phaseCancelled';
    case 'INTERRUPTED':
      return 'phaseInterrupted';
    default:
      return 'phaseUnknown';
  }
}
