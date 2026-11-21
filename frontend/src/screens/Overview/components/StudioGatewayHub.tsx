import React, { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from '../../../i18n';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { formatGroupedInt, splitLatencyText } from '../../../domain/topology/types';
import { themePrimary } from './hostTheme';
import { TopologyPin } from './TopologyPin';
import { accountPoolStrategyLabel } from '../../../utils/accountPoolStrategy';
import { HubCenterVisual } from './HubCenterVisual';

export interface HubPinItem {
  id: string;
  top: number | string;
  ringColor?: string;
  dotColor?: string;
  requestId?: string;
  isActive?: boolean;
}

export interface StudioGatewayHubProps {
  gatewayPort: number;
  isGatewayRunning: boolean;
  totalRequestsToday: number;
  avgLatencyText: string;
  activeChannelsCount: number;
  activeSessionCount: number;
  routingStrategyName: string;
  isDark: boolean;
  onHubPositioned: (element: HTMLElement) => void;
  onCenterIconPositioned?: (element: HTMLElement) => void;
  onCopyAddress?: () => void;
  leftPins?: HubPinItem[];
  rightPins?: HubPinItem[];
  onRequestHover?: (requestId: string | null) => void;
  motionEnabled?: boolean;
  className?: string;
}

/** 本地调度中枢：稳定卡片、中心光效、可复制地址与 2x2 指标。 */
export const StudioGatewayHub: React.FC<StudioGatewayHubProps> = ({
  gatewayPort,
  isGatewayRunning,
  totalRequestsToday,
  avgLatencyText,
  activeChannelsCount,
  activeSessionCount,
  routingStrategyName,
  isDark,
  onHubPositioned,
  onCenterIconPositioned,
  onCopyAddress,
  leftPins,
  rightPins,
  onRequestHover,
  motionEnabled = true,
  className,
}) => {
  const { s } = useTranslation();
  const hubRef = useRef<HTMLDivElement | null>(null);
  const iconRef = useRef<HTMLDivElement | null>(null);
  const [isAddressHovered, setIsAddressHovered] = useState(false);
  const isWorking = activeChannelsCount > 0 || activeSessionCount > 0;
  const reduceMotion = useReducedMotion();
  const primary = themePrimary();
  const strategyName = useMemo(() => formatStrategyName(routingStrategyName, s), [routingStrategyName, s]);
  const latency = useMemo(() => splitLatencyText(avgLatencyText), [avgLatencyText]);
  const formattedCount = useMemo(() => formatGroupedInt(totalRequestsToday), [totalRequestsToday]);

  useLayoutEffect(() => {
    const element = hubRef.current;
    if (!element) return undefined;
    const report = () => onHubPositioned(element);
    report();
    const observer = new ResizeObserver(report);
    observer.observe(element);
    window.addEventListener('resize', report);
    return () => {
      observer.disconnect();
      window.removeEventListener('resize', report);
    };
  }, [onHubPositioned]);

  useEffect(() => {
    const element = iconRef.current;
    if (!element || !onCenterIconPositioned) return undefined;
    const report = () => onCenterIconPositioned(element);
    report();
    const observer = new ResizeObserver(report);
    observer.observe(element);
    window.addEventListener('resize', report);
    return () => {
      observer.disconnect();
      window.removeEventListener('resize', report);
    };
  }, [onCenterIconPositioned]);

  const cardBorderColor = isGatewayRunning
    ? `color-mix(in srgb, ${primary} ${isDark ? 30 : 25}%, var(--md-sys-color-outline-variant))`
    : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)';

  return (
    <div
      ref={hubRef}
      data-topo-hub="true"
      className={`relative ${className ?? 'shrink-0'}`}
      style={{
        width: 176,
        height: 268,
        borderRadius: 20,
        backgroundColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #0D131F) 96%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 96%, transparent)',
        border: `1.2px solid ${cardBorderColor}`,
        boxShadow: isDark
          ? '0 12px 28px -10px rgba(0, 0, 0, 0.45), 0 0 0 1px rgba(255, 255, 255, 0.05)'
          : '0 10px 24px -10px rgba(15, 23, 42, 0.12), 0 0 0 1px rgba(15, 23, 42, 0.04)',
        display: 'flex',
        flexDirection: 'column',
      }}
    >
      {leftPins?.map((pin) => (
        <TopologyPin
          key={pin.id}
          side="left"
          top={pin.top}
          ringColor={pin.ringColor ?? (isGatewayRunning ? 'color-mix(in srgb, var(--md-sys-color-primary) 90%, transparent)' : cardBorderColor)}
          dotColor={pin.dotColor ?? (isGatewayRunning ? primary : 'var(--studio-text-tertiary)')}
          requestId={pin.requestId}
          onHover={onRequestHover}
          isActive={pin.isActive}
        />
      ))}

      {rightPins?.map((pin) => (
        <TopologyPin
          key={pin.id}
          side="right"
          top={pin.top}
          ringColor={pin.ringColor ?? (isGatewayRunning ? 'color-mix(in srgb, var(--md-sys-color-primary) 90%, transparent)' : cardBorderColor)}
          dotColor={pin.dotColor ?? (isGatewayRunning ? primary : 'var(--studio-text-tertiary)')}
          requestId={pin.requestId}
          onHover={onRequestHover}
          isActive={pin.isActive}
        />
      ))}

      <div className="flex h-full w-full flex-col items-center justify-between px-2.5 py-3">
        <HubCenterVisual
          iconRef={iconRef}
          primary={primary}
          isDark={isDark}
          isGatewayRunning={isGatewayRunning}
          isWorking={isWorking}
          totalRequestsToday={totalRequestsToday}
          motionEnabled={motionEnabled && !reduceMotion}
          contentDescription={s.topologyGatewayHubContentDesc}
        />

        <StudioTooltip
          text={
            isGatewayRunning
              ? interpolatePort(s.overviewGatewayRunningTooltip, gatewayPort)
              : s.overviewGatewayStoppedTooltip
          }
        >
          <button
            type="button"
            onClick={onCopyAddress}
            onMouseEnter={() => setIsAddressHovered(true)}
            onMouseLeave={() => setIsAddressHovered(false)}
            disabled={!onCopyAddress}
            className="flex items-center gap-1.5 rounded-md border px-2.5 py-1 transition-colors disabled:cursor-default"
            style={{
              backgroundColor: isAddressHovered && onCopyAddress
                ? 'var(--md-sys-color-surface-container-highest)'
                : isDark
                  ? 'var(--md-sys-color-surface-container-lowest)'
                  : 'var(--md-sys-color-surface-variant)',
              borderColor: 'var(--md-sys-color-outline-variant)',
              borderWidth: 0.8,
              cursor: onCopyAddress ? 'pointer' : 'default',
            }}
          >
            <span
              aria-hidden="true"
              className="h-1.5 w-1.5 shrink-0 rounded-full"
              style={{
                backgroundColor: isGatewayRunning
                  ? 'var(--studio-badge-success-dot)'
                  : 'var(--studio-badge-neutral-dot)',
              }}
            />
            <span
              className="whitespace-nowrap font-mono text-[11px] font-semibold"
              style={{
                color: isGatewayRunning
                  ? 'var(--studio-text-primary)'
                  : 'var(--studio-text-tertiary)',
              }}
            >
              127.0.0.1:{gatewayPort}
            </span>
          </button>
        </StudioTooltip>

        <div className="flex w-full flex-col gap-2">
          <div
            className="h-px w-full"
            style={{
              background: 'linear-gradient(to right, transparent, var(--md-sys-color-outline-variant), transparent)',
            }}
          />

          <div className="relative flex w-full flex-col gap-2.5">
            <div
              aria-hidden="true"
              className="pointer-events-none absolute bottom-0 left-1/2 top-0 w-px -translate-x-1/2"
              style={{
                background: `linear-gradient(to bottom, transparent, ${isDark ? 'rgba(148, 163, 184, 0.22)' : 'rgba(100, 116, 139, 0.18)'}, transparent)`,
              }}
            />

            <div className="flex w-full gap-2.5">
              <div className="min-w-0 flex-1">
                <div className="text-[10px] font-medium leading-4" style={{ color: 'var(--studio-text-secondary)' }}>
                  {s.topologyGatewayActiveSessions}
                </div>
                <div
                  className="mt-0.5 text-[14px] font-semibold leading-5 tabular-nums"
                  style={{ color: activeSessionCount > 0 ? 'var(--studio-text-accent)' : 'var(--studio-text-primary)' }}
                >
                  {activeSessionCount}
                  {s.topologyGatewayActiveUnit.trim() !== '' && (
                    <span
                      className="ml-0.5 text-[10.5px] font-normal leading-none"
                      style={{ color: 'var(--studio-text-tertiary)' }}
                    >
                      {s.topologyGatewayActiveUnit}
                    </span>
                  )}
                </div>
              </div>

              <div className="min-w-0 flex-1">
                <div className="text-[10px] font-medium leading-4" style={{ color: 'var(--studio-text-secondary)' }}>
                  {s.topologyGatewayPoolStrategy}
                </div>
                <div
                  className="mt-0.5 truncate text-[14px] font-semibold leading-5"
                  style={{ color: 'var(--studio-text-primary)' }}
                  title={strategyName}
                >
                  {strategyName}
                </div>
              </div>
            </div>

            <div className="flex w-full gap-2.5">
              <div className="min-w-0 flex-1">
                <StudioTooltip text={s.topologyGatewayTodayRequestsTooltip} className="w-full">
                  <div className="w-full">
                    <div className="text-[10px] font-medium leading-4" style={{ color: 'var(--studio-text-secondary)' }}>
                      {s.topologyGatewayTodayRequests}
                    </div>
                    <div className="mt-0.5 text-[14px] font-semibold leading-5 tabular-nums" style={{ color: 'var(--studio-text-primary)' }}>
                      {formattedCount}
                      {s.topologyGatewayTodayRequestsUnit.trim() !== '' && (
                        <span
                          className="ml-0.5 text-[10.5px] font-normal leading-none"
                          style={{ color: 'var(--studio-text-tertiary)' }}
                        >
                          {s.topologyGatewayTodayRequestsUnit}
                        </span>
                      )}
                    </div>
                  </div>
                </StudioTooltip>
              </div>

              <div className="min-w-0 flex-1">
                <StudioTooltip text={s.topologyGatewayAvgLatencyTooltip} className="w-full">
                  <div className="w-full">
                    <div className="text-[10px] font-medium leading-4" style={{ color: 'var(--studio-text-secondary)' }}>
                      {s.topologyGatewayAvgLatency}
                    </div>
                    <div className="mt-0.5 text-[14px] font-semibold leading-5 tabular-nums">
                      <span className="font-mono" style={{ color: 'var(--studio-text-success)' }}>
                        {latency.value}
                      </span>
                      <span
                        className="ml-0.5 text-[10.5px] font-normal leading-none"
                        style={{ color: 'var(--studio-text-secondary)' }}
                      >
                        {latency.unit}
                      </span>
                    </div>
                  </div>
                </StudioTooltip>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};

function formatStrategyName(rawName: string, s: Record<string, string>): string {
  const raw = String(rawName ?? '').toUpperCase();
  const pick = (key: string, fallback: string) => (s[key] as string) ?? fallback;
  if (raw.includes('未启用') || raw.includes('DISABLED') || raw.includes('OFF') || raw.includes('关闭')) {
    return pick('accountsPoolDisabledStatus', rawName);
  }
  return accountPoolStrategyLabel(rawName || undefined, (key) => s[key]);
}

function interpolatePort(template: string, port: number): string {
  return String(template ?? '')
    .split('{{port}}')
    .join(String(port))
    .replace(/\$port\b/g, String(port));
}
