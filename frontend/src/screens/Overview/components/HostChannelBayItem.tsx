import React, { useState, useEffect, useLayoutEffect, useRef } from 'react';
import {
  Download,
  FolderSearch,
  Copy,
  Check,
  RotateCw,
  Power,
  Play,
  Link,
  Unlink,
  MoreHorizontal,
  ExternalLink,
  Loader2,
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import type { HostDetailedStatus } from '../../../types';
import type { HostKey } from '../../../domain/topology/types';
import { HOST_ICON_SRC } from '../../../domain/topology/types';
import { hostBrandColor } from './hostTheme';
import { TopologyPin } from './TopologyPin';
import { getHostMeta, getCliLaunchCommand } from './HostChannelColumn';

export interface HostChannelBayItemProps {
  hostKey: HostKey;
  host?: HostDetailedStatus;
  missingHostStatus: string;
  activeCount: number;
  actualPort: number;
  isDark: boolean;
  isSelected: boolean;
  isLoading?: boolean;
  actionsDisabled: boolean;
  isRefreshing: boolean;
  onSelect: () => void;
  onToggleProxy: (hostKey: HostKey, currentActive: boolean) => void;
  onControlHost: (hostKey: HostKey, action: string) => void;
  onRefreshHost: (hostKey: HostKey) => void;
  onConfigurePath?: (hostKey: HostKey) => void;
  onAnchorPositioned: (hostKey: HostKey, element: HTMLElement) => void;
  activeRequests?: string[];
  anchorOffsets?: Map<string, number>;
  sessionColors?: Map<string, string>;
  onRequestHover?: (requestId: string | null) => void;
}

export const HostChannelBayItem: React.FC<HostChannelBayItemProps> = ({
  hostKey,
  host,
  missingHostStatus,
  activeCount,
  actualPort,
  isDark,
  isSelected,
  isLoading = false,
  actionsDisabled,
  isRefreshing,
  onSelect,
  onToggleProxy,
  onControlHost,
  onRefreshHost,
  onConfigurePath,
  onAnchorPositioned,
  activeRequests = [],
  anchorOffsets,
  sessionColors,
  onRequestHover,
}) => {
  const { s } = useTranslation();
  const bayRef = useRef<HTMLDivElement | null>(null);
  const menuRef = useRef<HTMLDivElement | null>(null);
  const [copied, setCopied] = useState(false);
  const copyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [showMenu, setShowMenu] = useState(false);

  // 清理复制状态定时器
  useEffect(() => {
    return () => {
      if (copyTimerRef.current !== null) {
        clearTimeout(copyTimerRef.current);
        copyTimerRef.current = null;
      }
    };
  }, []);

  // 点击外部收起菜单
  useEffect(() => {
    if (!showMenu) return;
    const handleClickOutside = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setShowMenu(false);
      }
    };
    window.addEventListener('mousedown', handleClickOutside);
    return () => window.removeEventListener('mousedown', handleClickOutside);
  }, [showMenu]);

  // 物理端点几何位置回传：挂载与尺寸变化时回传自身 DOM 元素
  useLayoutEffect(() => {
    const el = bayRef.current;
    if (!el) return undefined;
    const report = () => onAnchorPositioned(hostKey, el);
    report();
    const ro = new ResizeObserver(report);
    ro.observe(el);
    window.addEventListener('resize', report);
    return () => {
      ro.disconnect();
      window.removeEventListener('resize', report);
    };
  }, [hostKey, onAnchorPositioned]);

  const isInstalled = host?.is_installed ?? false;
  const isRunning = host?.is_running ?? false;
  const isConnected = isInstalled && host?.integration_state === 'MANAGED';
  const needsUpdate = host?.configuration_state === 'NEEDS_UPDATE';
  const version = host?.version || '';
  const hasUpdate = host?.has_update ?? false;
  const latestVersion = host?.latest_version || '';
  const brand = hostBrandColor(hostKey, isDark);
  const meta = getHostMeta(hostKey, s);
  const updateUrl = host?.version_update_url || meta.officialUrl;

  const handleCopyCliLaunch = (e: React.MouseEvent) => {
    e.stopPropagation();
    const cmd = getCliLaunchCommand(actualPort);
    navigator.clipboard.writeText(cmd);
    setCopied(true);
    notify.success(s.hostCliLaunchCommandCopied || '启动命令已复制，在终端直接粘贴运行即可');
    if (copyTimerRef.current !== null) {
      clearTimeout(copyTimerRef.current);
    }
    copyTimerRef.current = setTimeout(() => {
      copyTimerRef.current = null;
      setCopied(false);
    }, 2000);
  };

  return (
    <div
      ref={bayRef}
      data-topo-host={hostKey}
      onClick={onSelect}
      className={`group relative w-full min-w-0 rounded-xl border px-2.5 py-2 select-none shadow-[0_2px_8px_-2px_rgba(15,23,42,0.06)] hover:shadow-md transition-all duration-200 ${
        !isInstalled
          ? 'border-dashed border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-low)_72%,transparent)]'
          : isSelected
            ? 'border-[var(--md-sys-color-primary)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_6%,var(--md-sys-color-surface-container-lowest))] shadow-xs'
            : isConnected
              ? 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_35%,var(--md-sys-color-outline-variant))] bg-[var(--md-sys-color-surface-container-lowest)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-high)_84%,transparent)] hover:border-[var(--md-sys-color-primary)]'
              : 'border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-lowest)_92%,transparent)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container)_80%,transparent)] hover:border-[var(--md-sys-color-outline)]'
      }`}
    >
      {/* 物理接驳端口端子 (Jack Pin - 严格跟随连线，无连线时不展示无头半圆) */}
      {isConnected && (
        activeRequests.length > 0 ? (
          activeRequests.map((requestId) => {
            const offset = anchorOffsets?.get(requestId) ?? 0;
            const color = sessionColors?.get(requestId) ?? 'var(--md-sys-color-primary)';
            return (
              <TopologyPin
                key={requestId}
                side="right"
                top={`calc(50% + ${offset}px)`}
                ringColor={`color-mix(in srgb, ${color} 90%, transparent)`}
                dotColor={color}
                requestId={requestId}
                onHover={onRequestHover}
                isActive={true}
              />
            );
          })
        ) : (
          <TopologyPin
            side="right"
            top="50%"
            ringColor="color-mix(in srgb, var(--md-sys-color-primary) 70%, transparent)"
            dotColor="var(--md-sys-color-primary)"
            isActive={false}
          />
        )
      )}

      {/* 1. 头部：图标 + 标题 + 运行状态 */}
      <div
        className="flex items-center justify-between gap-2 min-w-0"
        title={`${meta.title} (${version ? (version.startsWith('v') ? version : `v${version}`) : s.hostReadyLabel}) · ${isRunning ? s.hostStatusRunning : s.hostStatusStopped} · ${hostKey === 'ide' ? s.hostIdeIndependentCred : s.hostAppCliSharedCred}`}
      >
        <div className="flex items-center gap-2 min-w-0 flex-1 overflow-hidden">
          <div
            className={`w-7 h-7 rounded-lg border flex items-center justify-center shrink-0 ${
              !isInstalled ? 'opacity-60 grayscale border-dashed' : ''
            }`}
            style={{
              backgroundColor: isDark ? `${brand}22` : `${brand}12`,
              borderColor: `${brand}44`,
            }}
          >
            <img src={HOST_ICON_SRC[hostKey]} alt="" className="w-4 h-4 object-contain" />
          </div>

          <div className="min-w-0 flex-1 overflow-hidden">
            <div className="flex items-center gap-1.5 min-w-0 flex-nowrap overflow-hidden">
              <span className="min-w-0 truncate text-[12px] xl:text-[12.5px] font-bold text-[var(--studio-text-primary)]">
                {meta.title}
              </span>
              {version && (
                <span className="font-mono text-[9.5px] text-[var(--studio-text-secondary)] shrink-0 whitespace-nowrap">
                  {version.startsWith('v') ? version : `v${version}`}
                </span>
              )}
            </div>
            {/* 宽屏展示描述，有新版本时在副标题行展示更新徽标，避免挤压/覆盖右侧运行状态 */}
            {hasUpdate && latestVersion ? (
              <div className="mt-0.5 flex items-center gap-1.5 min-w-0 overflow-hidden">
                <span className="hidden xl:block min-w-0 truncate text-[9.5px] text-[var(--studio-text-muted)]">
                  {meta.desc}
                </span>
                <a
                  href={updateUrl}
                  target="_blank"
                  rel="noreferrer"
                  onClick={(e) => e.stopPropagation()}
                  className="inline-flex items-center gap-0.5 px-1.5 py-px rounded text-[8.5px] font-mono font-bold studio-badge-warning border hover:bg-[var(--studio-badge-warning-hover-bg)] transition-colors shrink-0 whitespace-nowrap cursor-pointer shadow-2xs"
                  title={s.hostNewVersionAvailableTitle.replace('$version', latestVersion.replace(/^v/, ''))}
                >
                  <span>↑ v{latestVersion.replace(/^v/, '')}</span>
                </a>
              </div>
            ) : (
              <div className="hidden xl:block text-[9.5px] text-[var(--studio-text-muted)] truncate mt-0.5">
                {meta.desc}
              </div>
            )}
          </div>
        </div>

        {/* 右上角运行状态微标 (胶囊化规范) */}
        <div className="shrink-0 flex items-center whitespace-nowrap">
          {!isInstalled ? (
            <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full text-[9px] font-medium studio-badge-neutral border">
              {!host && missingHostStatus === s.hostStatusChecking ? (
                <>
                  <Loader2 size={8} className="animate-spin text-[var(--studio-text-info)]" />
                  <span>{s.hostStatusChecking}</span>
                </>
              ) : (
                host ? s.hostStatusNotInstalled : missingHostStatus
              )}
            </span>
          ) : hostKey === 'cli' ? (
            <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full text-[9.5px] font-medium studio-badge-neutral border">
              <span className="w-1.5 h-1.5 rounded-full bg-[var(--studio-badge-neutral-dot)]" />
              <span>{s.hostReadyLabel}</span>
            </span>
          ) : isRunning ? (
            <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full text-[9.5px] font-semibold studio-badge-active border shadow-2xs">
              <span className="w-1.5 h-1.5 rounded-full bg-[var(--studio-badge-active-dot)]" />
              <span>{s.hostStatusRunning}</span>
            </span>
          ) : (
            <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full text-[9.5px] font-medium studio-badge-neutral border">
              <span className="w-1.5 h-1.5 rounded-full bg-[var(--studio-badge-neutral-dot)]" />
              <span>{s.hostStatusStopped}</span>
            </span>
          )}
        </div>
      </div>

      {/* 2. 下部操作区：连接状态 + 核心操作 (接入/断开 + 重启/打开 + 退出电源 + 更多) */}
      <div
        className="mt-2 pt-1.5 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_55%,transparent)] flex items-center justify-between gap-1.5"
        onClick={(e) => e.stopPropagation()}
      >
        {/* 左侧连接状态标签 (精简文案释放横向空间，杜绝换行与挤压) */}
        <div className="flex items-center gap-1.5 min-w-0 flex-1 overflow-hidden">
          {!isInstalled ? (
            <span className="text-[var(--studio-text-muted)] truncate text-[10px]">
              {!host && missingHostStatus === s.hostStatusChecking ? (
                <span className="inline-flex items-center gap-1 text-[10px] text-[var(--studio-text-info)] font-medium">
                  <Loader2 size={8} className="animate-spin shrink-0 text-[var(--studio-text-info)]" />
                  <span>{s.hostStatusChecking}</span>
                </span>
              ) : (
                host ? meta.onboardingDesc : missingHostStatus
              )}
            </span>
          ) : isConnected ? (
            <div className="flex items-center gap-1.5 whitespace-nowrap overflow-hidden text-ellipsis font-medium text-[11px]">
              {isLoading ? (
                <RotateCw size={10} className="animate-spin text-[var(--studio-text-accent)] shrink-0" />
              ) : (
                <span className="w-1.5 h-1.5 rounded-full bg-[var(--studio-text-accent)] shrink-0" />
              )}
              <span className="text-[var(--studio-text-accent)] font-bold shrink-0">
                {s.hostConnectedLabel}
              </span>
              {activeCount > 0 ? (
                <span className="font-mono text-[var(--studio-text-secondary)] text-[10px] shrink-0">
                  {s.hostActiveSessionsLabel.replace('$count', String(activeCount))}
                </span>
              ) : (
                <span className="text-[var(--studio-text-muted)] text-[10px] shrink-0">
                  {isLoading ? s.hostProcessingInline : s.hostStandbyInline}
                </span>
              )}
            </div>
          ) : (
            <div className="flex items-center gap-1.5 text-[var(--studio-text-tertiary)] text-[11px] whitespace-nowrap overflow-hidden text-ellipsis">
              {isLoading ? (
                <RotateCw size={10} className="animate-spin text-[var(--studio-text-tertiary)] shrink-0" />
              ) : (
                <span className="w-1.5 h-1.5 rounded-full bg-[var(--studio-badge-neutral-dot)] shrink-0" />
              )}
              <span className="font-medium text-[var(--studio-text-secondary)] shrink-0">
                {isLoading ? s.hostConfiguringLabel : s.hostDirectLabel}
              </span>
            </div>
          )}
        </div>

        {/* 右侧动作按钮组 (代理主控 + 进程双联按键[重启|强杀直出] + 更多) */}
        <div className="flex items-center gap-1.5 shrink-0">
          {!isInstalled ? (
            /* 未安装状态 */
            <>
              {host && (
                <a
                  href={meta.officialUrl}
                  title={hostKey === 'cli' ? s.hostCliInstallManualHint : undefined}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 h-7 px-2 rounded-md text-[10.5px] font-semibold bg-[var(--md-sys-color-inverse-surface)] text-[var(--md-sys-color-inverse-on-surface)] hover:brightness-110 active:scale-95 transition-all cursor-pointer"
                >
                  <Download size={11} />
                  <span>{hostKey === 'cli' ? s.hostCliInstallManual : s.hostDownloadLink}</span>
                </a>
              )}

              {onConfigurePath && (
                <button
                  type="button"
                  onClick={() => onConfigurePath(hostKey)}
                  className="inline-flex items-center justify-center w-7 h-7 rounded-md border border-[var(--md-sys-color-outline-variant)] text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-variant)] transition-colors cursor-pointer"
                  title={s.hostSpecifyPathTitle}
                >
                  <FolderSearch size={12} />
                </button>
              )}
            </>
          ) : (
            /* 已安装状态 */
            <>
              {/* 1. 代理主控：接入 Studio / 断开 */}
              {needsUpdate ? (
                <button
                  type="button"
                  disabled={actionsDisabled}
                  onClick={() => {
                    if (actionsDisabled) return;
                    onToggleProxy(hostKey, false);
                  }}
                  className="inline-flex items-center gap-1 h-7 px-2.5 rounded-md text-[10.5px] font-semibold studio-badge-warning border hover:bg-[var(--studio-badge-warning-hover-bg)] transition-all active:scale-95 shadow-2xs cursor-pointer"
                >
                  <RotateCw size={11} className={isLoading ? 'animate-spin' : ''} />
                  <span>{s.hostUpdateShortAction}</span>
                </button>
              ) : (
                <button
                  type="button"
                  disabled={actionsDisabled}
                  onClick={() => {
                    if (actionsDisabled) return;
                    onToggleProxy(hostKey, isConnected);
                  }}
                  className={`inline-flex items-center justify-center gap-1 h-7 min-w-[56px] px-2.5 rounded-md text-[10.5px] font-semibold transition-colors shadow-2xs ${
                    isLoading
                      ? 'border border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] cursor-wait opacity-85'
                      : isConnected
                        ? 'border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] text-[var(--studio-text-secondary)] hover:border-[var(--studio-badge-error-border)] hover:bg-[var(--studio-badge-error-bg)] hover:text-[var(--studio-badge-error-fg)] active:scale-95 cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed'
                        : 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] hover:brightness-105 active:scale-95 cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed'
                  }`}
                  title={isLoading ? s.hostProxyUpdatingTitle : isConnected ? s.hostDisconnectTitle : s.hostConnectTitle}
                >
                  {isLoading ? (
                    <RotateCw size={11} className="animate-spin shrink-0" />
                  ) : isConnected ? (
                    <Unlink size={11} className="shrink-0" />
                  ) : (
                    <Link size={11} className="shrink-0" />
                  )}
                  <span>{isConnected ? s.hostDisconnectBtn : s.hostConnectBtn}</span>
                </button>
              )}

              {/* 2. 进程实体操作：CLI启动 / 运行中(双联组[重启|关机]) / 未启动(打开) */}
              {hostKey === 'cli' ? (
                <button
                  type="button"
                  onClick={handleCopyCliLaunch}
                  className="inline-flex items-center gap-1 h-7 px-2 rounded-md text-[10.5px] font-semibold border border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] hover:bg-[var(--studio-badge-active-hover-bg)] transition-colors cursor-pointer"
                  title={s.hostCopyLaunchCmdTitle}
                >
                  {copied ? <Check size={11} /> : <Copy size={11} />}
                  <span>{s.hostLaunchCmdBtn}</span>
                </button>
              ) : isRunning ? (
                /* 运行中双联按键组：[ ↻ 重启 | ⏻ 退出高频直出 ] */
                <div className="inline-flex items-center rounded-md border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-lowest)] dark:bg-[var(--md-sys-color-surface-container-high)] overflow-hidden shadow-2xs shrink-0">
                  <button
                    type="button"
                    disabled={actionsDisabled}
                    onClick={() => onControlHost(hostKey, 'restart')}
                    className="inline-flex items-center justify-center h-7 px-2 text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-accent)] transition-colors cursor-pointer border-r border-[var(--md-sys-color-outline-variant)]"
                    title={s.hostRestartProcessTitle}
                  >
                    <RotateCw size={11} />
                  </button>
                  <button
                    type="button"
                    disabled={actionsDisabled}
                    onClick={() => onControlHost(hostKey, 'terminate')}
                    className="inline-flex items-center justify-center h-7 px-2 text-[var(--studio-text-tertiary)] hover:bg-[var(--studio-badge-error-bg)] hover:text-[var(--studio-badge-error-fg)] transition-colors cursor-pointer"
                    title={s.hostTerminateProcessTitle}
                  >
                    <Power size={11} />
                  </button>
                </div>
              ) : (
                <button
                  type="button"
                  disabled={actionsDisabled}
                  onClick={() => onControlHost(hostKey, 'launch')}
                  className="inline-flex items-center gap-1 h-7 px-2.5 rounded-md text-[10.5px] font-medium border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-lowest)] dark:bg-[var(--md-sys-color-surface-container-high)] text-[var(--studio-text-primary)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-variant)] transition-colors cursor-pointer"
                  title={s.hostLaunchClientTitle}
                >
                  <Play size={11} />
                  <span>{s.hostLaunchClientBtn}</span>
                </button>
              )}

              {/* 3. 辅助设置：更多菜单 [···] */}
              <div className="relative" ref={menuRef}>
                <button
                  type="button"
                  onClick={() => setShowMenu((prev) => !prev)}
                  className="inline-flex items-center justify-center w-7 h-7 rounded-md border border-[var(--md-sys-color-outline-variant)] text-[var(--studio-text-tertiary)] hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] transition-colors cursor-pointer"
                  title={s.hostMoreSettingsTitle}
                >
                  <MoreHorizontal size={12} />
                </button>

                {showMenu && (
                  <div
                    className="absolute right-0 bottom-full mb-1.5 w-38 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-lowest)] dark:bg-[var(--md-sys-color-surface-container-high)] shadow-lg p-1 z-50 text-[11px] flex flex-col gap-0.5"
                    onClick={() => setShowMenu(false)}
                  >
                    <div className="px-2 py-1 text-[9.5px] text-[var(--studio-text-muted)] border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] font-medium">
                      {hostKey === 'ide' ? s.hostIdeAuthScope : s.hostAppCliAuthScope}
                    </div>
                    <button
                      type="button"
                      disabled={isRefreshing || actionsDisabled}
                      onClick={() => onRefreshHost(hostKey)}
                      className="flex items-center gap-2 px-2 py-1.5 rounded text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] w-full text-left transition-colors cursor-pointer"
                    >
                      <RotateCw size={12} className={isRefreshing ? 'animate-spin' : ''} />
                      <span>{s.hostRefreshStatusMenu}</span>
                    </button>

                    {onConfigurePath && (
                      <button
                        type="button"
                        onClick={() => onConfigurePath(hostKey)}
                        className="flex items-center gap-2 px-2 py-1.5 rounded text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] w-full text-left transition-colors cursor-pointer"
                      >
                        <FolderSearch size={12} />
                        <span>{s.hostSpecifyPathMenu}</span>
                      </button>
                    )}

                    <a
                      href={meta.officialUrl}
                      target="_blank"
                      rel="noreferrer"
                      className="flex items-center gap-2 px-2 py-1.5 rounded text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] w-full text-left transition-colors"
                    >
                      <ExternalLink size={12} />
                      <span>{s.hostOfficialDocsMenu}</span>
                    </a>
                  </div>
                )}
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  );
};
