import React, { useState, useLayoutEffect, useRef } from 'react';
import gsap from 'gsap';
import {
  Download,
  FolderSearch,
  RotateCw,
  Power,
  Play,
  Link,
  Plus,
  ChevronDown,
  Loader2,
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import type { HostDetailedStatus } from '../../../types';
import type { HostKey } from '../types';
import {
  HOST_ICON_SRC,
  HOST_DOWNLOAD_URL,
  HOST_OFFICIAL_URL,
  CLI_LAUNCH_COMMAND,
} from '../types';
import { DEFAULT_GATEWAY_PORT } from '../../../utils/gatewayPort';
import { hostBrandColor } from './hostTheme';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import type { TopologyMotionScheduler } from './TopologyCardMotion';
import { HostChannelBayItem } from './HostChannelBayItem';

export const SORTED_HOST_KEYS: HostKey[] = ['app', 'extension', 'ide', 'cli'];

export function getCliInstallCommand(platform?: string): string | null {
  return platform === 'darwin' || platform === 'linux'
    ? 'curl -fsSL https://antigravity.google/install.sh | bash'
    : null;
}

export function getCliLaunchCommand(actualPort: number): string {
  return actualPort > 0 && actualPort !== DEFAULT_GATEWAY_PORT
    ? `CLOUD_CODE_URL=http://127.0.0.1:${actualPort} agy-studio --dangerously-skip-permissions`
    : CLI_LAUNCH_COMMAND;
}

export function getHostMeta(hostKey: HostKey, s: any) {
  switch (hostKey) {
    case 'app':
      return {
        title: 'Antigravity App',
        downloadUrl: HOST_DOWNLOAD_URL.app,
        officialUrl: HOST_OFFICIAL_URL.app,
        desc: s.hostAppSubtitle || '官方桌面客户端 · 原生运行',
        onboardingDesc: s.hostAppOnboardingShort || '支持官方客户端直接接入',
      };
    case 'extension':
      return {
        title: 'Antigravity for VS Code',
        downloadUrl: HOST_DOWNLOAD_URL.extension,
        officialUrl: HOST_OFFICIAL_URL.extension,
        desc: s.hostExtensionSubtitle || 'VS Code 插件 · 实时拦截',
        onboardingDesc: s.hostExtensionOnboardingShort || '支持官方插件直接转发',
      };
    case 'cli':
      return {
        title: 'Antigravity CLI',
        downloadUrl: HOST_DOWNLOAD_URL.cli,
        officialUrl: HOST_OFFICIAL_URL.cli,
        desc: s.hostCliSubtitle || '命令行终端工具 · 守护进程',
        onboardingDesc: s.hostCliOnboardingShort || '终端里直接用的命令行版本',
      };
    case 'ide':
    default:
      return {
        title: 'Antigravity IDE',
        downloadUrl: HOST_DOWNLOAD_URL.ide,
        officialUrl: HOST_OFFICIAL_URL.ide,
        desc: s.hostIdeSubtitle || '官方定制 IDE · 深度集成',
        onboardingDesc: s.hostIdeOnboardingShort || '官方独立 IDE 版本',
      };
  }
}

export interface HostChannelColumnProps {
  hosts: HostDetailedStatus[];
  activeSessionCounts?: Record<string, number>;
  actualPort: number;
  isDark: boolean;
  operatingHost?: string | null;
  refreshingHost?: string | null;
  selectedHost?: HostKey | null;
  onSelectHost?: (key: HostKey) => void;
  onToggleProxy: (hostKey: HostKey, currentActive: boolean) => void;
  onControlHost: (hostKey: HostKey, action: string) => void;
  onRefreshHost: (hostKey: HostKey) => void;
  onConfigurePath?: (hostKey: HostKey) => void;
  onAnchorPositioned: (hostKey: HostKey, element: HTMLElement) => void;
  anchorOffsets?: Map<string, number>;
  sessionColors?: Map<string, string>;
  activeRequestsByHost?: Record<string, string[]>;
  onRequestHover?: (requestId: string | null) => void;
  onMotion?: TopologyMotionScheduler;
  className?: string;
}

export const HostChannelColumn: React.FC<HostChannelColumnProps> = ({
  hosts,
  activeSessionCounts = {},
  actualPort,
  isDark,
  operatingHost,
  refreshingHost,
  selectedHost,
  onSelectHost,
  onToggleProxy,
  onControlHost,
  onRefreshHost,
  onConfigurePath,
  onAnchorPositioned,
  anchorOffsets,
  sessionColors,
  activeRequestsByHost,
  onRequestHover,
  onMotion,
  className,
}) => {
  const { s } = useTranslation();
  const hostsLoaded = useOverviewStore((state) => state.hostsLoaded);
  const hostsError = useOverviewStore((state) => state.hostsError);
  const missingHostStatus = hostsError || hostsLoaded ? s.commonUnknown : s.hostStatusChecking;
  const [showIdleExpanded, setShowIdleExpanded] = useState(false);
  const isBusy = !!operatingHost;
  const isDetecting = !hostsLoaded || Boolean(refreshingHost);

  // 映射 hostKey -> HostDetailedStatus
  const hostMap = React.useMemo(() => {
    const map: Record<string, HostDetailedStatus | undefined> = {};
    (hosts ?? []).forEach((h) => {
      const type = (h.type || '').toLowerCase();
      if (type === 'app' || type === 'standalone_app' || type.includes('app')) map.app = h;
      else if (type === 'extension' || type === 'vscode' || type.includes('extension')) map.extension = h;
      else if (type === 'cli') map.cli = h;
      else if (type === 'ide') map.ide = h;
    });
    return map;
  }, [hosts]);

  // 判断是否为已接入拓扑网络的宿主
  const isManaged = (h?: HostDetailedStatus) =>
    h?.integration_state === 'MANAGED' && h?.configuration_state !== 'NEEDS_UPDATE';

  // 1. 已接入 / 有活跃流量的通道列表
  const connectedKeys = React.useMemo(() => {
    return SORTED_HOST_KEYS.filter((key) => {
      const h = hostMap[key];
      const activeCount = activeSessionCounts[key] ?? 0;
      return isManaged(h) || activeCount > 0;
    });
  }, [hostMap, activeSessionCounts]);

  // 2. 待接入（闲置/官方直连/未安装）的通道列表
  const idleKeys = React.useMemo(() => {
    return SORTED_HOST_KEYS.filter((key) => !connectedKeys.includes(key));
  }, [connectedKeys]);

  // 3. 抽屉手风琴折叠展开与子项交错入场 (GSAP Core 驱动)
  const drawerRef = useRef<HTMLDivElement | null>(null);
  const drawerContentRef = useRef<HTMLDivElement | null>(null);
  const arrowIconRef = useRef<SVGSVGElement | null>(null);
  const previousDrawerExpanded = useRef(showIdleExpanded);
  const reducedMotion = useReducedMotion();

  useLayoutEffect(() => {
    const el = drawerRef.current;
    const arrow = arrowIconRef.current;
    if (!el) return;

    const children = Array.from(drawerContentRef.current?.children ?? []);
    const changed = previousDrawerExpanded.current !== showIdleExpanded;
    previousDrawerExpanded.current = showIdleExpanded;
    if (!changed || reducedMotion) {
      if (!showIdleExpanded) {
        gsap.set(el, { height: 0, autoAlpha: 0, display: 'none', overflow: 'hidden' });
        if (arrow) gsap.set(arrow, { rotation: 0 });
      } else {
        gsap.set(el, { height: 'auto', autoAlpha: 1, display: 'block', overflow: 'visible' });
        if (arrow) gsap.set(arrow, { rotation: 180 });
      }
      gsap.set(children, { y: 0, autoAlpha: 1 });
      return;
    }

    if (showIdleExpanded) {
      if (arrow) {
        gsap.to(arrow, {
          rotation: 180,
          duration: 0.28,
          ease: 'power2.out',
          overwrite: 'auto',
        });
      }

      el.style.display = 'block';
      el.style.overflow = 'hidden';
      gsap.set(el, { height: 'auto', autoAlpha: 0 });
      const targetHeight = el.scrollHeight;
      gsap.set(el, { height: 0, autoAlpha: 0 });

      onMotion?.(320);

      gsap.to(el, {
        height: targetHeight,
        autoAlpha: 1,
        duration: 0.32,
        ease: 'power3.out',
        overwrite: 'auto',
        onComplete: () => {
          if (drawerRef.current) {
            drawerRef.current.style.height = 'auto';
            drawerRef.current.style.overflow = 'visible';
          }
        },
      });

      if (drawerContentRef.current) {
        const children = Array.from(drawerContentRef.current.children);
        if (children.length > 0) {
          gsap.fromTo(
            children,
            { y: -6, autoAlpha: 0 },
            {
              y: 0,
              autoAlpha: 1,
              duration: 0.22,
              stagger: 0.04,
              delay: 0.04,
              ease: 'power2.out',
              overwrite: 'auto',
              clearProps: 'transform,opacity,visibility',
            }
          );
        }
      }
    } else {
      if (arrow) {
        gsap.to(arrow, {
          rotation: 0,
          duration: 0.28,
          ease: 'power2.out',
          overwrite: 'auto',
        });
      }

      const currentHeight = el.offsetHeight;
      el.style.overflow = 'hidden';
      onMotion?.(260);

      gsap.fromTo(
        el,
        { height: currentHeight, autoAlpha: 1 },
        {
          height: 0,
          autoAlpha: 0,
          duration: 0.26,
          ease: 'power3.inOut',
          overwrite: 'auto',
          onComplete: () => {
            if (drawerRef.current) {
              drawerRef.current.style.display = 'none';
            }
          },
        }
      );
    }
    return () => {
      gsap.killTweensOf([el, ...children, ...(arrow ? [arrow] : [])]);
      gsap.set(children, { y: 0, autoAlpha: 1 });
    };
  }, [showIdleExpanded, onMotion, reducedMotion]);

  return (
    <div className={className ?? 'w-[308px] xl:w-[336px] 2xl:w-[360px] shrink-0 transition-all duration-200'}>
      {hostsError && (
        <div role="status" className="mb-2 text-xs text-[var(--md-sys-color-error)] break-words">
          {s.hostStatusCheckFailed.replace('$error', () => hostsError)}
        </div>
      )}
      {/* 活跃接入通道机架列表 */}
      <div>
        {connectedKeys.length === 0 ? (
          /* 冷启动空态：就地展示 4 路可用客户端卡片，一目了然且绝无弹窗截断 */
          <div
            className="rounded-xl border border-dashed border-slate-300 dark:border-slate-700 bg-white/70 dark:bg-slate-900/50 p-2.5 select-none shadow-2xs relative overflow-hidden"
          >
            <div className="flex items-center justify-between pb-2 mb-2 border-b border-slate-100 dark:border-slate-800">
              <div className="flex items-center gap-1.5">
                <Link size={13} className="text-[var(--studio-text-accent)]" />
                <span className="text-xs font-semibold text-slate-700 dark:text-slate-200">
                  接入本地开发工具
                </span>
                {isDetecting && (
                  <span className="inline-flex items-center gap-1 px-1.5 py-0.2 rounded-full text-[9px] font-medium bg-sky-50 dark:bg-sky-950/60 text-sky-600 dark:text-sky-400 border border-sky-200/80 dark:border-sky-800/80 animate-pulse">
                    <Loader2 size={8} className="animate-spin text-sky-500" />
                    <span>检测中</span>
                  </span>
                )}
              </div>
              <button
                type="button"
                disabled={isDetecting}
                onClick={() => onRefreshHost('cli')}
                className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] text-slate-500 hover:text-[var(--studio-text-accent)] dark:text-slate-400 dark:hover:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors cursor-pointer disabled:opacity-60 disabled:cursor-not-allowed"
                title="重新检测本地开发工具安装状态"
              >
                <RotateCw
                  size={10}
                  className={isDetecting ? 'animate-spin text-[var(--studio-text-accent)]' : ''}
                />
                <span>{isDetecting ? '检测中…' : '检测'}</span>
              </button>
            </div>

            {isDetecting && (
              <div className="relative -mt-2 mb-2 h-0.5 w-full overflow-hidden bg-sky-100/60 dark:bg-sky-950/40 rounded-full">
                <div className="h-full bg-gradient-to-r from-transparent via-[var(--studio-text-accent,#0284c7)] to-transparent w-full animate-pulse" />
              </div>
            )}

            <div className="flex flex-col gap-1.5">
              {SORTED_HOST_KEYS.map((key) => {
                const h = hostMap[key];
                const meta = getHostMeta(key, s);
                const isInstalled = h?.is_installed ?? false;
                const isRunning = h?.is_running ?? false;
                const brand = hostBrandColor(key, isDark);
                const version = h?.version;
                const hasUpdate = Boolean(h?.has_update);
                const latestVersion = h?.latest_version;
                const updateUrl = h?.version_update_url || meta.officialUrl;
                const isChecking = !h && missingHostStatus === s.hostStatusChecking;

                return (
                  <div
                    key={key}
                    className="flex w-full min-w-0 items-center justify-between gap-2 p-1.5 rounded-lg border border-slate-200/60 dark:border-slate-800/80 bg-white/80 dark:bg-slate-800/60 hover:border-slate-300 dark:hover:border-slate-700 transition-colors"
                  >
                    <div className="flex items-center gap-2 min-w-0 flex-1 overflow-hidden">
                      <span
                        className="w-6 h-6 rounded-md border flex items-center justify-center shrink-0"
                        style={{
                          backgroundColor: isDark ? `${brand}22` : `${brand}12`,
                          borderColor: `${brand}44`,
                        }}
                      >
                        <img
                          src={HOST_ICON_SRC[key]}
                          alt=""
                          className="w-3.5 h-3.5"
                          style={{ filter: isDark && key !== 'extension' ? 'brightness(0) invert(1)' : undefined }}
                        />
                      </span>
                      <div className="min-w-0 flex-1 overflow-hidden">
                        <div className="font-semibold text-slate-700 dark:text-slate-200 text-[11px] leading-tight flex items-center gap-1.5 min-w-0 flex-nowrap overflow-hidden">
                          <span className="min-w-0 truncate">{meta.title}</span>
                          {version && (
                            <span className="font-mono text-[9px] text-slate-500 dark:text-slate-400 shrink-0 whitespace-nowrap font-normal">
                              {version.startsWith('v') ? version : `v${version}`}
                            </span>
                          )}
                          {isRunning && (
                            <span className="w-1.5 h-1.5 rounded-full bg-emerald-500 shrink-0" title="正在运行" />
                          )}
                        </div>
                        <div className="text-[9.5px] text-slate-400 flex items-center gap-1.5 mt-0.5 min-w-0 overflow-hidden">
                          {isChecking ? (
                            <span className="inline-flex items-center gap-1 text-[9.5px] text-sky-600 dark:text-sky-400 font-medium">
                              <Loader2 size={9} className="animate-spin shrink-0 text-sky-500" />
                              <span>{s.hostStatusChecking || '探测中...'}</span>
                            </span>
                          ) : (
                            <span className="truncate">
                              {!h ? missingHostStatus : !isInstalled ? s.hostStatusNotInstalled : isRunning ? `${s.hostStatusRunning || '运行中'} · 官方直连` : '待命就绪'}
                            </span>
                          )}
                          {hasUpdate && latestVersion && !isChecking && (
                            <a
                              href={updateUrl}
                              target="_blank"
                              rel="noreferrer"
                              onClick={(e) => e.stopPropagation()}
                              className="inline-flex items-center gap-0.5 px-1 py-0.2 rounded text-[8.5px] font-mono font-bold bg-amber-500/15 text-amber-600 dark:text-amber-400 border border-amber-500/30 hover:bg-amber-500/25 transition-colors shrink-0 whitespace-nowrap cursor-pointer shadow-2xs"
                              title={`发现官方新版本 v${latestVersion.replace(/^v/, '')}，点击前往官网查看或更新 ↗`}
                            >
                              <span>↑ v{latestVersion.replace(/^v/, '')}</span>
                            </a>
                          )}
                        </div>
                      </div>
                    </div>

                    <div className="shrink-0 flex items-center gap-1">
                      {isInstalled ? (
                        <button
                          type="button"
                          disabled={isBusy}
                          onClick={() => onToggleProxy(key, false)}
                          className={`inline-flex items-center justify-center gap-1 h-6 min-w-[50px] px-2 rounded-md text-[10px] font-semibold transition-colors shadow-xs ${
                            operatingHost === key
                              ? 'bg-[var(--md-sys-color-primary)]/80 text-white cursor-wait'
                              : 'bg-[var(--md-sys-color-primary)] text-white hover:brightness-110 active:scale-95 cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed'
                          }`}
                          title="接入本地代理"
                        >
                          {operatingHost === key ? (
                            <RotateCw size={10} className="animate-spin shrink-0" />
                          ) : (
                            <Link size={10} className="shrink-0" />
                          )}
                          <span>接入</span>
                        </button>
                      ) : h && !isChecking ? (
                        <a
                          href={key === 'cli' ? meta.officialUrl : meta.downloadUrl}
                          title={key === 'cli' ? s.hostCliInstallManualHint : undefined}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex items-center gap-1 h-6 px-2 rounded-md text-[10px] font-medium bg-slate-100 dark:bg-slate-700 text-slate-700 dark:text-slate-200 hover:bg-slate-200 transition-all cursor-pointer"
                        >
                          <Download size={10} />
                          <span>{key === 'cli' ? s.hostCliInstallManual : '下载 ↗'}</span>
                        </a>
                      ) : isChecking ? (
                        <div className="h-6 w-11 rounded-md bg-slate-100 dark:bg-slate-800/60 border border-slate-200/40 dark:border-slate-700/40 animate-pulse flex items-center justify-center">
                          <span className="w-5 h-1.5 rounded-full bg-slate-200 dark:bg-slate-700" />
                        </div>
                      ) : null}
                      <HostCompactControls
                        hostKey={key}
                        isInstalled={isInstalled}
                        isRunning={isRunning}
                        isBusy={isBusy}
                        onControlHost={onControlHost}
                        onConfigurePath={onConfigurePath}
                      />
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-2 w-full">
            {connectedKeys.map((key) => (
              <HostChannelBayItem
                key={key}
                hostKey={key}
                host={hostMap[key]}
                missingHostStatus={missingHostStatus}
                activeCount={activeSessionCounts[key] ?? 0}
                actualPort={actualPort}
                isDark={isDark}
                isSelected={selectedHost === key}
                isLoading={operatingHost === key}
                actionsDisabled={isBusy}
                isRefreshing={refreshingHost === key}
                onSelect={() => onSelectHost?.(key)}
                onToggleProxy={onToggleProxy}
                onControlHost={onControlHost}
                onRefreshHost={onRefreshHost}
                onConfigurePath={onConfigurePath}
                onAnchorPositioned={onAnchorPositioned}
                activeRequests={activeRequestsByHost?.[key] ?? []}
                anchorOffsets={anchorOffsets}
                sessionColors={sessionColors}
                onRequestHover={onRequestHover}
              />
            ))}
          </div>
        )}
      </div>

      {/* 已接入时：底部轻量把手与就地抽屉 (就地折叠展开，杜绝 absolute 浮窗截断) */}
      {connectedKeys.length > 0 && idleKeys.length > 0 && (
        <div className="mt-2 w-full min-w-0 rounded-xl border border-dashed border-slate-300 dark:border-slate-700/80 bg-slate-50/50 dark:bg-slate-900/30 overflow-hidden shadow-2xs">
          <div className="w-full flex items-center justify-between px-3 py-1.5 hover:bg-slate-100/70 dark:hover:bg-slate-800/60 transition-colors">
            <button
              type="button"
              onClick={() => setShowIdleExpanded((prev) => !prev)}
              className="flex-1 flex items-center gap-1.5 min-w-0 overflow-hidden text-left text-slate-500 hover:text-slate-700 dark:hover:text-slate-200 text-[11px] font-medium cursor-pointer group"
              title="接入其他未接入的开发工具"
            >
              <Plus size={12} className="text-slate-400 group-hover:text-[var(--studio-text-accent)] transition-colors shrink-0" />
              <span className="shrink-0 whitespace-nowrap">接入其他工具</span>
              {idleKeys.some((k) => hostMap[k]?.has_update) ? (
                <span className="inline-flex items-center gap-1 px-1.5 py-0.2 rounded-full text-[9px] font-semibold bg-amber-500/15 text-amber-600 dark:text-amber-400 border border-amber-500/30 shrink-0 whitespace-nowrap">
                  <span>↑ 有新版本</span>
                </span>
              ) : idleKeys.some((k) => hostMap[k]?.is_running) ? (
                <span className="inline-flex items-center gap-1 px-1.5 py-0.2 rounded-full text-[9px] font-semibold bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 border border-emerald-500/25 shrink-0 whitespace-nowrap animate-pulse">
                  <span className="w-1.5 h-1.5 rounded-full bg-emerald-500" />
                  <span>有运行中工具</span>
                </span>
              ) : (
                <span className="min-w-0 truncate text-[10px] text-slate-400 dark:text-slate-500 font-mono">
                  ({idleKeys.map((k) => getHostMeta(k, s).title.replace('Antigravity ', '')).join(', ')})
                </span>
              )}
            </button>
            <div className="flex items-center gap-1 shrink-0 ml-1">
              <button
                type="button"
                disabled={isDetecting}
                onClick={(e) => {
                  e.stopPropagation();
                  onRefreshHost(idleKeys[0] ?? 'cli');
                }}
                className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] text-slate-500 hover:text-[var(--studio-text-accent)] dark:text-slate-400 dark:hover:text-slate-200 hover:bg-slate-200/60 dark:hover:bg-slate-700/60 transition-colors cursor-pointer disabled:opacity-60 disabled:cursor-not-allowed"
                title="重新检测宿主安装与版本更新状态"
              >
                <RotateCw
                  size={10}
                  className={isDetecting ? 'animate-spin text-[var(--studio-text-accent)]' : ''}
                />
                <span>{isDetecting ? '检测中…' : '检测'}</span>
              </button>
              <button
                type="button"
                onClick={() => setShowIdleExpanded((prev) => !prev)}
                className="p-0.5 text-slate-400 hover:text-[var(--studio-text-accent)] transition-colors cursor-pointer"
                aria-label="展开或收起其他工具"
              >
                <ChevronDown
                  ref={arrowIconRef}
                  size={12}
                  className="shrink-0"
                />
              </button>
            </div>
          </div>

          {/* 就地展开的轻量抽屉列表 (在文档流内自适应自然展开，无需限高与滚动条，GSAP 驱动平滑手风琴折叠展开) */}
          <div
            ref={drawerRef}
            style={{ height: 0, opacity: 0, display: 'none', overflow: 'hidden' }}
          >
            <div
              ref={drawerContentRef}
              className="px-2 pb-2 pt-1 border-t border-slate-200/60 dark:border-slate-800 flex flex-col gap-1.5"
            >
              {idleKeys.map((idleKey) => {
                const idleHost = hostMap[idleKey];
                const idleMeta = getHostMeta(idleKey, s);
                const isInstalled = idleHost?.is_installed ?? false;
                const isRunning = idleHost?.is_running ?? false;
                const brand = hostBrandColor(idleKey, isDark);
                const version = idleHost?.version;
                const hasUpdate = Boolean(idleHost?.has_update);
                const latestVersion = idleHost?.latest_version;
                const updateUrl = idleHost?.version_update_url || idleMeta.officialUrl;
                const isIdleChecking = !idleHost && missingHostStatus === s.hostStatusChecking;

                return (
                  <div
                    key={idleKey}
                    className="flex w-full min-w-0 items-center justify-between gap-2 p-1.5 rounded-lg border border-slate-200/50 dark:border-slate-700/50 bg-white/70 dark:bg-slate-800/70 hover:bg-white dark:hover:bg-slate-800 transition-colors"
                  >
                    <div className="flex items-center gap-2 min-w-0 flex-1 overflow-hidden">
                      <span
                        className="w-5 h-5 rounded-md border flex items-center justify-center shrink-0"
                        style={{
                          backgroundColor: isDark ? `${brand}22` : `${brand}12`,
                          borderColor: `${brand}44`,
                        }}
                      >
                        <img
                          src={HOST_ICON_SRC[idleKey]}
                          alt=""
                          className="w-3 h-3"
                          style={{
                            filter: isDark && idleKey !== 'extension' ? 'brightness(0) invert(1)' : undefined,
                          }}
                        />
                      </span>
                      <div className="min-w-0 flex-1 overflow-hidden">
                        <div className="font-semibold text-slate-700 dark:text-slate-200 text-[10.5px] leading-tight flex items-center gap-1.5 min-w-0 flex-nowrap overflow-hidden">
                          <span className="min-w-0 truncate">{idleMeta.title}</span>
                          {version && (
                            <span className="font-mono text-[9px] text-slate-500 dark:text-slate-400 shrink-0 whitespace-nowrap font-normal">
                              {version.startsWith('v') ? version : `v${version}`}
                            </span>
                          )}
                          {isRunning && (
                            <span className="w-1.5 h-1.5 rounded-full bg-emerald-500 shrink-0" title="正在运行" />
                          )}
                        </div>
                        <div className="text-[9px] text-slate-400 flex items-center gap-1.5 mt-0.5 min-w-0 overflow-hidden">
                          {isIdleChecking ? (
                            <span className="inline-flex items-center gap-1 text-[9px] text-sky-600 dark:text-sky-400 font-medium">
                              <Loader2 size={8} className="animate-spin shrink-0 text-sky-500" />
                              <span>{s.hostStatusChecking || '探测中...'}</span>
                            </span>
                          ) : (
                            <span className="truncate">
                              {!idleHost ? missingHostStatus : !isInstalled ? s.hostStatusNotInstalled : isRunning ? `${s.hostStatusRunning || '运行中'} · 官方直连` : '待命就绪'}
                            </span>
                          )}
                          {hasUpdate && latestVersion && !isIdleChecking && (
                            <a
                              href={updateUrl}
                              target="_blank"
                              rel="noreferrer"
                              onClick={(e) => e.stopPropagation()}
                              className="inline-flex items-center gap-0.5 px-1 py-0.2 rounded text-[8.5px] font-mono font-bold bg-amber-500/15 text-amber-600 dark:text-amber-400 border border-amber-500/30 hover:bg-amber-500/25 transition-colors shrink-0 whitespace-nowrap cursor-pointer shadow-2xs"
                              title={`发现官方新版本 v${latestVersion.replace(/^v/, '')}，点击前往官网查看或更新 ↗`}
                            >
                              <span>↑ v{latestVersion.replace(/^v/, '')}</span>
                            </a>
                          )}
                        </div>
                      </div>
                    </div>

                    <div className="shrink-0 flex items-center gap-1">
                      {isInstalled ? (
                        <button
                          type="button"
                          disabled={isBusy}
                          onClick={() => onToggleProxy(idleKey, false)}
                          className={`inline-flex items-center justify-center gap-1 h-5 min-w-[46px] px-2 rounded text-[9.5px] font-semibold transition-colors shadow-xs ${
                            operatingHost === idleKey
                              ? 'bg-[var(--md-sys-color-primary)]/80 text-white cursor-wait'
                              : 'bg-[var(--md-sys-color-primary)] text-white hover:brightness-110 active:scale-95 cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed'
                          }`}
                          title="接入本地代理"
                        >
                          {operatingHost === idleKey ? (
                            <RotateCw size={9} className="animate-spin shrink-0" />
                          ) : (
                            <Link size={9} className="shrink-0" />
                          )}
                          <span>接入</span>
                        </button>
                      ) : idleHost && !isIdleChecking ? (
                        <a
                          href={idleKey === 'cli' ? idleMeta.officialUrl : idleMeta.downloadUrl}
                          title={idleKey === 'cli' ? s.hostCliInstallManualHint : undefined}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex items-center gap-1 h-5 px-2 rounded text-[9.5px] font-medium bg-slate-100 dark:bg-slate-700 text-slate-700 dark:text-slate-200 hover:bg-slate-200 transition-all cursor-pointer"
                        >
                          <Download size={9} />
                          <span>{idleKey === 'cli' ? s.hostCliInstallManual : '下载 ↗'}</span>
                        </a>
                      ) : isIdleChecking ? (
                        <div className="h-5 w-10 rounded bg-slate-100 dark:bg-slate-800/60 border border-slate-200/40 dark:border-slate-700/40 animate-pulse flex items-center justify-center">
                          <span className="w-4 h-1.5 rounded-full bg-slate-200 dark:bg-slate-700" />
                        </div>
                      ) : null}
                      <HostCompactControls
                        hostKey={idleKey}
                        isInstalled={isInstalled}
                        isRunning={isRunning}
                        isBusy={isBusy}
                        onControlHost={onControlHost}
                        onConfigurePath={onConfigurePath}
                      />
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        </div>
      )}
    </div>
  );
};

interface HostCompactControlsProps {
  hostKey: HostKey;
  isInstalled: boolean;
  isRunning: boolean;
  isBusy: boolean;
  onControlHost: HostChannelColumnProps['onControlHost'];
  onConfigurePath?: HostChannelColumnProps['onConfigurePath'];
}

const HostCompactControls: React.FC<HostCompactControlsProps> = ({
  hostKey,
  isInstalled,
  isRunning,
  isBusy,
  onControlHost,
  onConfigurePath,
}) => {
  const { s } = useTranslation();
  const buttonClass = 'inline-flex items-center justify-center w-5 h-5 rounded text-slate-500 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-700 transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed';

  return (
    <>
      {onConfigurePath && (
        <button
          type="button"
          onClick={() => onConfigurePath(hostKey)}
          className={buttonClass}
          title={s.hostConfigurePath}
          aria-label={s.hostConfigurePath}
        >
          <FolderSearch size={11} />
        </button>
      )}
      {isInstalled && hostKey !== 'cli' && (
        <button
          type="button"
          disabled={isBusy}
          onClick={() => onControlHost(hostKey, isRunning ? 'restart' : 'launch')}
          className={buttonClass}
          title={isRunning ? s.hostRestart : s.hostLaunch}
          aria-label={isRunning ? s.hostRestart : s.hostLaunch}
        >
          {isRunning ? <RotateCw size={11} /> : <Play size={11} />}
        </button>
      )}
      {isInstalled && isRunning && hostKey !== 'cli' && (
        <button
          type="button"
          disabled={isBusy}
          onClick={() => onControlHost(hostKey, 'terminate')}
          className={buttonClass}
          title={s.hostQuitTooltip}
          aria-label={s.hostQuitTooltip}
        >
          <Power size={11} />
        </button>
      )}
    </>
  );
};
