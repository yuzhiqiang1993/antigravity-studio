import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { webMotion } from '../../../utils/webMotion';
import { ChevronDown, Clock, GitBranch } from 'lucide-react';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { ContextUsageIndicator } from '../../../components/shared/ContextUsageIndicator';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { maskOverviewEmail } from '../../../domain/topology/types';
import type { TickerAttribution } from '../../../domain/topology/tickerAttribution';
import { displayActivityEmail, maskActivityTextEmails } from '../../../domain/activity/displayPrivacy';
import { resolveModelContextProfile } from '../../../domain/model/contextWindow';
import type { AppConfig } from '../../../types';
import type { OfficialCatalogSnapshot } from '../../../types/ipc';
import { formatDuration, formatTokens } from '../../../utils/format';
import { readableModelName } from '../../../domain/model/modelDisplayName';

export const TOPOLOGY_TICKER_HEIGHT = 66;

const useIsomorphicLayoutEffect = typeof window !== 'undefined' ? useLayoutEffect : useEffect;

const TICKER_MOTION = {
  exitDuration: 0.16,
  exitY: -5,
  enterOffset: 0.1,
  enterDuration: 0.3,
  enterY: 6,
  lineStagger: 0.045,
} as const;

interface TickerTransitionSnapshot {
  id: number;
  outgoing: React.ReactNode;
}

function clearTickerInlineStyles(targets: Element[]) {
  if (targets.length > 0) {
    webMotion.set(targets, { clearProps: 'transform,opacity,visibility' });
  }
}

function playTickerTransitionTimeline(
  outgoingEl: HTMLDivElement | null,
  incomingEl: HTMLDivElement,
  onComplete: () => void,
) {
  const incomingLines = Array.from(incomingEl.querySelectorAll<HTMLElement>('[data-ticker-line]'));
  const targets: Element[] = incomingLines.length > 0 ? incomingLines : [incomingEl];

  const exitHandle = outgoingEl
    ? webMotion.fromTo(
        outgoingEl,
        { y: 0, opacity: 1 },
        {
          y: TICKER_MOTION.exitY,
          opacity: 0,
          duration: TICKER_MOTION.exitDuration,
          ease: 'power2.in',
          overwrite: 'auto',
        },
      )
    : null;

  const enterHandle = webMotion.fromTo(
    targets,
    { y: TICKER_MOTION.enterY, opacity: 0 },
    {
      y: 0,
      opacity: 1,
      duration: TICKER_MOTION.enterDuration,
      delay: outgoingEl ? TICKER_MOTION.enterOffset : 0,
      ease: 'power3.out',
      stagger: TICKER_MOTION.lineStagger,
      overwrite: 'auto',
      clearProps: 'transform,opacity',
      onComplete: () => {
        clearTickerInlineStyles(targets);
        onComplete();
      },
    },
  );

  return () => {
    exitHandle?.kill();
    enterHandle.kill();
    clearTickerInlineStyles(targets);
    if (outgoingEl) clearTickerInlineStyles([outgoingEl]);
  };
}

/**
 * 基于 GSAP Timeline 的柔和交接切换（轻柔微退 -> 双行微交错上浮落位）：
 * - 旧内容以 power2.in 轻收上浮，在即将散尽（0.10s）时新内容顺势接棒，避免空白断层，同时消除双层高不透明度叠字重影；
 * - 新内容按行（[data-ticker-line]）以 power3.out + 45ms 微交错落位；
 * - 结束与清理统一采用 kill + clearProps（不调用会倒带回 fromVars 的 revert），确保新内容始终可见、不留内联样式。
 */
function TickerContentTransition({ itemKey, children }: { itemKey: string; children: React.ReactNode }) {
  const reducedMotion = useReducedMotion();
  const outgoingRef = useRef<HTMLDivElement | null>(null);
  const incomingRef = useRef<HTMLDivElement | null>(null);
  const prevSnapshotRef = useRef<{ key: string; content: React.ReactNode }>({
    key: itemKey,
    content: children,
  });
  const seqRef = useRef(0);
  const [transition, setTransition] = useState<TickerTransitionSnapshot | null>(null);

  useIsomorphicLayoutEffect(() => {
    if (reducedMotion) {
      setTransition(null);
      if (incomingRef.current) {
        const lines = Array.from(incomingRef.current.querySelectorAll<HTMLElement>('[data-ticker-line]'));
        clearTickerInlineStyles(lines.length > 0 ? lines : [incomingRef.current]);
      }
      return;
    }
    if (prevSnapshotRef.current.key === itemKey) return;
    setTransition({
      id: ++seqRef.current,
      outgoing: prevSnapshotRef.current.content,
    });
  }, [itemKey, reducedMotion]);

  useIsomorphicLayoutEffect(() => {
    prevSnapshotRef.current = { key: itemKey, content: children };
  });

  useIsomorphicLayoutEffect(() => {
    if (!transition || reducedMotion) return;
    const incomingEl = incomingRef.current;
    if (!incomingEl) return;

    const currentId = transition.id;
    return playTickerTransitionTimeline(
      outgoingRef.current,
      incomingEl,
      () => setTransition((prev) => (prev?.id === currentId ? null : prev)),
    );
  }, [transition?.id, reducedMotion]);

  return (
    <div className="relative h-full min-h-0 overflow-hidden">
      {!reducedMotion && transition && (
        <div
          key={`out-${transition.id}`}
          ref={outgoingRef}
          aria-hidden="true"
          inert
          className="pointer-events-none absolute inset-0 h-full"
        >
          {transition.outgoing}
        </div>
      )}
      <div ref={incomingRef} className="h-full">
        {children}
      </div>
    </div>
  );
}

export interface TopologyLiveTickerStripProps {
  currentItem: TickerAttribution | null;
  queuedCount: number;
  isGatewayRunning?: boolean;
  isDark: boolean;
  isPrivacy: boolean;
  effectivePrivacy: boolean;
  isCollapsed: boolean;
  isHovered?: boolean;
  onHoverChange?: (hovered: boolean) => void;
  language: string;
  en: boolean;
  config: AppConfig | null;
  officialCatalog: OfficialCatalogSnapshot | null;
  s: Record<string, string>;
  onCollapseClick?: () => void;
  onLayoutMotion?: (durationMs: number) => void;
}

type ActiveTickerProps = TopologyLiveTickerStripProps & { currentItem: TickerAttribution };

function tickerModel({ currentItem, config, en, isPrivacy }: ActiveTickerProps) {
  const display = (text: string) =>
    isPrivacy
      ? text.replace(/[A-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Z0-9-]+(?:\.[A-Z0-9-]+)*/gi, maskOverviewEmail)
      : text;

  const modelName =
    currentItem &&
    readableModelName(
      currentItem.requestedModel || currentItem.runtimeModel,
      currentItem.official && currentItem.requestedModel
        ? currentItem.requestedModel
        : currentItem.displayModel,
      config,
    );
  const upstreamModel = (currentItem?.responseModel || currentItem?.upstreamModel || '')
    .replace(/^models\//i, '')
    .trim();
  const showUpstream = Boolean(upstreamModel);
  const isReported = Boolean(currentItem?.responseModel);
  const modelDetails = currentItem
    ? [
        `${en ? 'Source' : '会话来源'}: ${display(currentItem.source)}`,
        `${en ? 'Requested model' : '请求模型'}: ${currentItem.requestedModel || (en ? 'Not recorded' : '未记录')}`,
        currentItem.runtimeModel && `${en ? 'Configured mapping' : '配置映射'}: ${currentItem.runtimeModel}`,
        `${en ? 'Sent upstream' : '实际发往'}: ${currentItem.upstreamModel || (en ? 'Not recorded' : '未记录')}`,
        currentItem.responseModel
          ? `${en ? 'Reported upstream' : '实际响应'}: ${currentItem.responseModel}`
          : currentItem.isPending
            ? (en ? 'Waiting for upstream reply confirmation' : '等待上游响应确认')
            : (en ? 'Provider did not return a model identifier' : '服务商未返回具体模型标识'),
      ]
        .filter(Boolean)
        .join('\n')
    : '';
  return { modelDetails, modelName, display, upstreamModel, isReported, showUpstream };
}

function tickerHeading({ currentItem, en, s, queuedCount }: ActiveTickerProps,
  { modelDetails, modelName, display }: ReturnType<typeof tickerModel>) {
  const statusClass =
    currentItem?.statusTone === 'pending'
      ? 'studio-badge-active'
      : currentItem?.statusTone === 'success'
        ? 'studio-badge-success'
        : currentItem?.statusTone === 'error'
          ? 'studio-badge-error'
          : 'studio-badge-neutral';

  return (
    <div data-ticker-line className="flex items-center justify-between gap-3">
      <div className="flex min-w-0 items-center gap-2">
        <GitBranch size={14} className="shrink-0 text-[var(--studio-text-accent)]" />
        <span className="shrink-0 font-bold text-[var(--studio-text-primary)] text-xs">
          {currentItem.official ? s.topologyTickerLatestDispatch : s.topologyTickerLatestCall}
        </span>
        <StudioTooltip position="above" maxWidth={560} className="min-w-0 flex-1" text={modelDetails}>
          <span className="block truncate text-[var(--studio-text-secondary)] text-xs">
            {en ? 'Session from ' : '来自 '}
            <span className="font-bold text-[var(--studio-text-primary)]">{display(currentItem.source)}</span>
            {currentItem.isSubagent ? (en ? ' (subagent)' : '（子代理）') : ''}
            {en ? ' chose ' : ' 的会话，选择模型 '}
            {modelName && (
              <>
                <span className="font-bold font-mono text-[var(--studio-text-accent)]">{modelName}</span>
                {en ? ' model' : ''}
              </>
            )}
          </span>
        </StudioTooltip>
      </div>
      <div className="flex shrink-0 items-center gap-2">
        {queuedCount > 0 && (
          <span
            className="text-xs font-medium text-[var(--studio-text-secondary)]"
            title={en ? `${queuedCount} dispatches waiting` : `${queuedCount} 条调度等待展示`}
          >
            {en ? 'Queued' : '待展示'}{' '}
            <span className="font-bold font-mono text-[var(--studio-text-primary)]">{queuedCount}</span>
          </span>
        )}
        <span className={`inline-flex items-center gap-1.5 rounded-md border px-2 py-0.5 text-xs font-bold font-mono ${statusClass}`}>
          <span className={`h-1.5 w-1.5 rounded-full bg-current ${currentItem.isPending ? 'studio-dot-gentle' : ''}`} />
          {currentItem.statusText}
        </span>
        {currentItem.timeStr !== '--:--:--' && (
          <span className="flex items-center gap-1 font-mono text-xs tabular-nums font-semibold text-[var(--studio-text-secondary)]">
            <Clock size={11} className="text-[var(--studio-text-muted)]" />
            {currentItem.timeStr}
          </span>
        )}
      </div>
    </div>
  );
}

function tickerRoute({ currentItem, en, s, effectivePrivacy }: ActiveTickerProps,
  { modelDetails, display, showUpstream, isReported, upstreamModel }: ReturnType<typeof tickerModel>) {
  return (
    <div className="flex min-w-0 items-center gap-2">
      {currentItem.official && (
        <span className="shrink-0 text-[var(--studio-text-muted)] font-medium">
          {en ? 'Routing strategy:' : '调度策略'}
        </span>
      )}
      <StudioTooltip
        position="above"
        maxWidth={560}
        text={display(
          [
            currentItem.official ? currentItem.strategyLabel : s.topologyTickerThirdPartyService,
            currentItem.reason && maskActivityTextEmails(currentItem.reason, effectivePrivacy),
            currentItem.hostAccount &&
              `${en ? 'Host account' : '宿主账号'}: ${displayActivityEmail(currentItem.hostAccount, effectivePrivacy, '')}`,
            currentItem.reasonDetail && maskActivityTextEmails(currentItem.reasonDetail, effectivePrivacy),
          ]
            .filter(Boolean)
            .join('\n'),
        )}
      >
        <span className="inline-flex shrink-0 items-center rounded-md border border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] px-2 py-0.5 font-semibold text-xs text-[var(--studio-text-primary)]">
          {currentItem.official ? currentItem.strategyLabel : s.topologyTickerThirdPartyService}
        </span>
      </StudioTooltip>
      {showUpstream && (
        <StudioTooltip position="above" maxWidth={560} className="shrink-0" text={modelDetails}>
          <span
            className={`inline-flex whitespace-nowrap rounded-md border px-2 py-0.5 font-mono text-xs font-bold shadow-2xs ${
              isReported
                ? 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] text-[var(--studio-text-secondary)]'
                : 'studio-badge-active'
            }`}
          >
            {en ? 'Upstream' : '上游'} {upstreamModel}
          </span>
        </StudioTooltip>
      )}
      <span
        className="min-w-0 truncate text-[var(--studio-text-secondary)] font-normal text-xs"
        title={display(currentItem.reason)}
      >
        {display(currentItem.reason)}
      </span>
    </div>
  );
}

function tickerUsageMetrics({ currentItem, en, config, officialCatalog }: ActiveTickerProps) {
  return (
    <div className="flex shrink-0 items-center gap-2.5 font-mono text-xs tabular-nums text-[var(--studio-text-secondary)]">
      <span>
        {currentItem.isPending ? (en ? 'Elapsed' : '已用') : (en ? 'Duration' : '耗时')}{' '}
        <span className="font-bold text-[var(--studio-text-primary)]">
          {formatDuration(currentItem.durationMs)}
        </span>
      </span>
      {currentItem.firstTokenMs != null && currentItem.firstTokenMs > 0 && (
        <span>
          TTFT{' '}
          <span className="font-bold text-[var(--studio-text-primary)]">
            {formatDuration(currentItem.firstTokenMs)}
          </span>
        </span>
      )}
      {currentItem.tokensPerSecond != null && currentItem.tokensPerSecond > 0 && (
        <span className="font-bold text-[var(--studio-text-accent)]">
          {Math.round(currentItem.tokensPerSecond)} tok/s
        </span>
      )}
      {currentItem.contextTokens != null && currentItem.contextTokens > 0 && (
        <ContextUsageIndicator
          contextTokens={currentItem.contextTokens}
          contextLimit={resolveModelContextProfile(
            [currentItem.upstreamModel, currentItem.runtimeModel, currentItem.requestedModel],
            config,
            officialCatalog,
          )}
          breakdown={currentItem.contextBreakdown}
          size="xs"
        >
          <span className="font-bold text-[var(--studio-text-primary)]">
            Ctx {formatTokens(currentItem.contextTokens)}
          </span>
        </ContextUsageIndicator>
      )}
      {currentItem.inputTokens != null && currentItem.inputTokens > 0 && (
        <span className="font-bold text-[var(--studio-text-secondary)]">
          {en ? 'In' : '输入'} {formatTokens(currentItem.inputTokens)}
        </span>
      )}
      {currentItem.outputTokens != null && currentItem.outputTokens > 0 && (
        <span className="font-bold text-[var(--studio-text-secondary)]">
          {en ? 'Out' : '输出'} {formatTokens(currentItem.outputTokens)}
        </span>
      )}
      {currentItem.cacheHitPercent != null && (
        <span className="font-bold text-[var(--studio-text-success)]">
          {en ? 'Cache' : '缓存'} {Number(currentItem.cacheHitPercent.toFixed(1))}%
        </span>
      )}
    </div>
  );
}

function activeTicker(props: ActiveTickerProps) {
  const model = tickerModel(props);
  return (
    <div className="w-full flex h-full min-h-0 flex-col justify-center gap-1.5 py-2 text-xs">
      {tickerHeading(props, model)}
      <div data-ticker-line className="flex min-w-0 items-center justify-between gap-3 text-xs">
        {tickerRoute(props, model)}
        {tickerUsageMetrics(props)}
      </div>
    </div>
  );
}

export const TopologyLiveTickerStrip: React.FC<TopologyLiveTickerStripProps> = (props) => {
  const {
    currentItem, isGatewayRunning, isDark, isPrivacy, isCollapsed, isHovered: hoveredProp,
    onHoverChange, language, en, s, onCollapseClick, onLayoutMotion,
  } = props;
  const [localHovered, setLocalHovered] = useState(false);
  const isHovered = hoveredProp ?? localHovered;

  const setHovered = (next: boolean) => {
    setLocalHovered(next);
    onHoverChange?.(next);
  };

  const idleText =
    isGatewayRunning === true
      ? s.topologyTickerGatewayReady
      : isGatewayRunning === false
        ? (en ? 'Proxy service is stopped' : '代理服务未启动')
        : (en ? 'Loading proxy status…' : '正在读取代理状态…');

  const collapseButton = onCollapseClick ? (
    <button
      type="button"
      onClick={onCollapseClick}
      aria-expanded={!isCollapsed}
      className="shrink-0 flex size-7 items-center justify-center rounded-lg text-[var(--studio-text-tertiary)] hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)] cursor-pointer transition-colors active:scale-95"
      title={
        isCollapsed
          ? (s.topologyTickerExpand || (en ? 'Expand dispatch details' : '展开调度信息'))
          : (s.topologyTickerCollapse || (en ? 'Collapse dispatch details' : '折叠调度信息'))
      }
    >
      <ChevronDown size={14} className={`transition-transform duration-200 ${isCollapsed ? 'rotate-180' : ''}`} />
    </button>
  ) : null;

  return (
    <div
      data-ticker-bar="true"
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
      aria-hidden={isCollapsed}
      inert={isCollapsed}
      onTransitionEnd={(event) => {
        if (event.target === event.currentTarget) onLayoutMotion?.(0);
      }}
      className="w-full shrink-0 select-none border-t overflow-hidden transition-[height,opacity,background-color] duration-300"
      style={{
        boxSizing: 'border-box',
        height: isCollapsed ? 0 : TOPOLOGY_TICKER_HEIGHT,
        opacity: isCollapsed ? 0 : 1,
        borderTopWidth: isCollapsed ? 0 : 1,
        borderColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-outline, #475569) 40%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
        backgroundColor: isHovered
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 85%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 50%, transparent)',
      }}
    >
      <div className="flex items-center gap-2 px-6" style={{ height: TOPOLOGY_TICKER_HEIGHT }}>
        <div className="min-w-0 flex-1 h-full">
          <TickerContentTransition key={`${language}-${isPrivacy}`} itemKey={currentItem?.id ?? 'idle'}>
            {!currentItem ? (
              <div data-ticker-line className="w-full flex h-full min-h-0 items-center gap-2.5 text-[12.5px]">
                <GitBranch size={14} className="shrink-0 text-[var(--studio-text-accent)]" />
                <span className="shrink-0 font-bold text-[var(--studio-text-primary)]">
                  {s.topologyTickerLatestDispatch}
                </span>
                <span
                  className={`inline-flex items-center gap-1.5 truncate font-medium ${
                    isGatewayRunning ? 'text-[var(--studio-text-secondary)]' : 'text-[var(--studio-text-muted)]'
                  }`}
                >
                  <span
                    className={`size-2 rounded-full shrink-0 ${
                      isGatewayRunning === true
                        ? 'bg-[var(--studio-badge-success-dot)]'
                        : 'bg-[var(--studio-badge-neutral-dot)]'
                    }`}
                  />
                  <span className="truncate">{idleText}</span>
                </span>
              </div>
            ) : (
              activeTicker({ ...props, currentItem })
            )}
          </TickerContentTransition>
        </div>
        {collapseButton && <div className="flex shrink-0 items-center">{collapseButton}</div>}
      </div>
    </div>
  );
};
