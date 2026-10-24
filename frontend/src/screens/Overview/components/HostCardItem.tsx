import React, { useState } from 'react';
import {
  ArrowUpRight,
  RotateCw,
  Power,
  Folder,
  Check,
  Copy,
  Play,
  RotateCcw,
} from 'lucide-react';
import rotateCw from 'react-useanimations/lib/rotateCw';
import rotateCcw from 'react-useanimations/lib/rotateCcw';
import power from 'react-useanimations/lib/power';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioAnimatedIcon } from '../../../components/StudioAnimatedIcon';
import { useTranslation } from '../../../i18n';
import type { HostDetailedStatus } from '../../../types';
import type { HostKey } from '../types';
import { HOST_ICON_SRC } from '../types';
import { hostBrandColor } from './hostTheme';

export interface HostCardItemProps {
  hostKey: HostKey;
  host?: HostDetailedStatus;
  actualPort: number;
  isDark: boolean;
  isLoading?: boolean;
  isRefreshing?: boolean;
  isVisible?: boolean;
  onToggleProxy: (hostKey: HostKey, currentActive: boolean) => void;
  onControlHost: (hostKey: HostKey, action: string) => void;
  onRefreshHost: (hostKey: HostKey) => void;
  onConfigurePath?: (hostKey: HostKey) => void;
  className?: string;
}

export const HostCardItem: React.FC<HostCardItemProps> = ({
  hostKey,
  host,
  actualPort,
  isDark,
  isLoading = false,
  isRefreshing = false,
  isVisible = true,
  onToggleProxy,
  onControlHost,
  onRefreshHost,
  onConfigurePath,
  className,
}) => {
  const { s } = useTranslation();
  const [copiedCmd, setCopiedCmd] = useState(false);

  const isInstalled = host?.is_installed ?? false;
  const isRunning = host?.is_running ?? false;
  const isProxyActive = host?.integration_state === 'MANAGED';
  const needsUpdate = host?.configuration_state === 'NEEDS_UPDATE';
  const version = host?.version || '';

  const hasUpdate = host?.has_update ?? false;
  const latestVersion = host?.latest_version || '';
  const rolloutPercent = host?.rollout_percent;
  const isStagedRollout = rolloutPercent !== undefined && rolloutPercent !== null && rolloutPercent < 100;

  // 文案与副标题严格对齐 CMP `CoreStringsZh`，且不再用硬编码版本兜底
  const meta = (() => {
    switch (hostKey) {
      case 'app':
        return {
          title: s.hostAppTitle || 'Antigravity App',
          subtitle: s.hostAppSubtitle || '官方桌面客户端',
          officialUrl: 'https://antigravity.google/download#antigravity-2',
        };
      case 'extension':
        return {
          title: s.hostExtensionTitle || 'Antigravity for VS Code',
          subtitle: s.hostExtensionSubtitle || 'VS Code 编辑器插件',
          officialUrl: 'https://marketplace.visualstudio.com/items?itemName=Google.antigravity',
        };
      case 'cli':
        return {
          title: s.hostCliTitle || 'Antigravity CLI',
          subtitle: s.hostCliSubtitle || '命令行终端工具',
          officialUrl: 'https://antigravity.google/download#cli',
        };
      case 'ide':
        return {
          title: s.hostIdeTitle || 'Antigravity IDE',
          subtitle: s.hostIdeSubtitle || '官方定制 IDE',
          officialUrl: 'https://antigravity.google/download#ide',
        };
    }
  })();
  const iconSrc = HOST_ICON_SRC[hostKey];
  const brand = hostBrandColor(hostKey, isDark);

  const updateUrl = host?.version_update_url || meta.officialUrl;
  const updateBadgeText = (() => {
    const vText = latestVersion.startsWith('v') ? latestVersion : `v${latestVersion}`;
    if (isStagedRollout) {
      return `可更新至 ${vText} (灰度 ${rolloutPercent}%)`;
    }
    return `可更新至 ${vText}`;
  })();

  const updateTooltip = isStagedRollout
    ? (
        s.hostVersionStagedRolloutTooltip ||
        '该版本当前处于官方 $rolloutPercent% 灰度发布阶段，官网可能暂未同步提供安装包。若客户端尚未自动更新，请耐心等待官方全量推送。'
      ).replace('$rolloutPercent', String(rolloutPercent))
    : '点击前往官方页面下载';

  const badgeConfig = (() => {
    if (needsUpdate) {
      return {
        label: s.hostStatusNeedsUpdate || '待更新',
        bg: isDark ? 'bg-amber-500/15 border-amber-500/30' : 'bg-amber-50 border-amber-200',
        text: isDark ? 'text-amber-400' : 'text-amber-700',
        dot: 'bg-amber-500',
        pulse: false,
      };
    }
    if (isRunning) {
      return {
        label: s.hostStatusRunning || '运行中',
        bg: 'bg-[var(--md-sys-color-primary-container)] border-[color-mix(in_srgb,var(--md-sys-color-primary)_30%,transparent)]',
        text: 'text-[var(--md-sys-color-on-primary-container)]',
        dot: 'bg-[var(--md-sys-color-primary)]',
        pulse: true,
      };
    }
    if (isInstalled) {
      return {
        label: s.hostStatusInstalled || '已安装',
        bg: 'bg-[var(--md-sys-color-surface-variant)] border-[var(--md-sys-color-outline-variant)]',
        text: 'text-[var(--md-sys-color-on-surface-variant)]',
        dot: 'bg-[var(--studio-icon-muted)]',
        pulse: false,
      };
    }
    return {
      label: s.hostStatusNotInstalled || '未安装',
      bg: isDark ? 'bg-slate-800 border-slate-700' : 'bg-slate-100 border-slate-200',
      text: 'text-[var(--studio-text-muted)]',
      dot: 'bg-slate-400',
      pulse: false,
    };
  })();

  // 与 CMP `OverviewScreen.kt` 的 integrationDetail 完全一致
  const integrationDetail = (() => {
    const pending = (s.hostProxyPendingUpdate || '代理端口已变更为 {port}，需更新配置').replace(
      '{port}',
      String(actualPort)
    );
    if (needsUpdate) return pending;
    if (isRunning && isProxyActive) {
      return s.hostProxyActiveRunning || '正在通过本地代理运行';
    }
    if (isProxyActive) {
      if (hostKey === 'cli') return s.hostProxyActiveCli || '已接入代理，在终端运行 agy-studio 即可';
      if (hostKey === 'ide') return s.hostProxyActiveIde || '已接入本地代理，点击「打开」启动';
      return s.hostProxyActiveApp || '已接入代理，点击「打开」启动';
    }
    if (hostKey === 'cli') return s.hostProxyOfficialDirectCli || '官方直连，终端运行原有 agy 即可';
    return s.hostProxyOfficialDirect || '官方直连，未经过本地代理';
  })();

  const handleCopyCliCommand = () => {
    const cmd =
      actualPort > 0 && actualPort !== 8045
        ? `CLOUD_CODE_URL=http://127.0.0.1:${actualPort} agy-studio --dangerously-skip-permissions`
        : 'agy-studio --dangerously-skip-permissions';
    navigator.clipboard.writeText(cmd);
    setCopiedCmd(true);
    setTimeout(() => setCopiedCmd(false), 2000);
  };

  const isCardVisible = isVisible ?? true;

  return (
    <div
      className={`rounded-2xl border p-5 flex flex-col justify-between shadow-2xs hover:shadow-md transition-shadow ${className ?? ''}`}
      style={{
        minHeight: 250,
        backgroundColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 70%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 88%, transparent)',
        borderColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-outline) 65%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
        backdropFilter: 'blur(12px)',
        opacity: isCardVisible ? 1 : 0,
        transform: isCardVisible ? 'translateY(0) scale(1)' : 'translateY(18px) scale(0.96)',
        transition:
          'opacity 240ms cubic-bezier(0.4, 0, 0.2, 1), transform 240ms cubic-bezier(0.4, 0, 0.2, 1), box-shadow 200ms ease',
      }}
    >
      {/* 1. 卡片顶部: 图标 + 标题 + 版本药丸 + 状态徽标 */}
      <div className="flex items-start justify-between gap-3">
        <div className="flex items-center gap-3 min-w-0">
          <div
            className="w-11 h-11 rounded-xl flex items-center justify-center shrink-0 border"
            style={{
              backgroundColor: isDark ? `${brand}22` : `${brand}12`,
              borderColor: `${brand}44`,
            }}
          >
            <img src={iconSrc} alt={meta.title} className="w-6 h-6 object-contain" />
          </div>

          <div className="min-w-0">
            <div className="flex items-center gap-2.5">
              <h3 className="text-base font-bold text-slate-800 dark:text-slate-100 truncate">
                {meta.title}
              </h3>
              {version && (
                <a
                  href={meta.officialUrl}
                  target="_blank"
                  rel="noreferrer"
                  title="查看官方页面"
                  className={`studio-version-chip group inline-flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-1 text-[11px] font-mono font-medium leading-none cursor-pointer ${
                    isDark ? 'text-slate-300' : 'text-slate-600'
                  }`}
                >
                  <span className="tabular-nums">{version.startsWith('v') ? version : `v${version}`}</span>
                  <ArrowUpRight
                    size={12}
                    strokeWidth={2.2}
                    className="opacity-55 transition-all duration-150 group-hover:-translate-y-px group-hover:translate-x-px group-hover:opacity-100"
                  />
                </a>
              )}
            </div>
            <div className="mt-1 flex min-w-0 items-center gap-2">
              <p className="text-xs text-slate-600 dark:text-slate-300 truncate">
                {meta.subtitle}
              </p>
              {hasUpdate && latestVersion && (
                <StudioTooltip text={updateTooltip}>
                  <a
                    href={updateUrl}
                    target="_blank"
                    rel="noreferrer"
                    className="group inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-md px-2 py-1 text-[11px] font-semibold leading-none transition-colors cursor-pointer bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_60%,transparent)] text-[var(--studio-text-accent)] hover:bg-[var(--md-sys-color-primary-container)]"
                  >
                    <span>{updateBadgeText}</span>
                    <ArrowUpRight
                      size={11}
                      strokeWidth={2.2}
                      className="opacity-60 transition-all duration-150 group-hover:-translate-y-px group-hover:translate-x-px group-hover:opacity-100"
                    />
                  </a>
                </StudioTooltip>
              )}
            </div>
          </div>
        </div>

        <span
          className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold border shrink-0 ${badgeConfig.bg} ${badgeConfig.text}`}
        >
          <span
            className={`w-2 h-2 rounded-full ${badgeConfig.dot} ${
              badgeConfig.pulse ? 'animate-pulse' : ''
            }`}
          />
          <span>{badgeConfig.label}</span>
        </span>
      </div>

      {/* 2. 核心代理状态嵌板 (Sub-surface Glass Plate) */}
      <div
        className="my-3.5 rounded-xl border p-3 flex items-center justify-between transition-colors"
        style={{
          backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant) ${isDark ? 35 : 50}%, transparent)`,
          borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant) ${isDark ? 30 : 40}%, transparent)`,
        }}
      >
        <div className="flex items-center gap-3 min-w-0 pr-3">
          <div
            className="w-5 h-5 rounded-full flex items-center justify-center shrink-0"
            style={{
              backgroundColor: isProxyActive ? '#10b98122' : isDark ? '#ffffff10' : '#0000000a',
            }}
          >
            <span
              className="w-2 h-2 rounded-full"
              style={{
                backgroundColor: isProxyActive ? '#10b981' : isDark ? '#64748b' : '#94a3b8',
              }}
            />
          </div>

          <div className="min-w-0">
            <div className="text-xs font-semibold text-slate-800 dark:text-slate-200">
              {s.hostProxyMode || '代理模式'}
            </div>
            <div
              className={`text-[11px] truncate mt-0.5 ${
                needsUpdate
                  ? 'text-amber-600 dark:text-amber-400 font-medium'
                  : isProxyActive
                  ? 'text-emerald-700 dark:text-emerald-400 font-medium'
                  : 'text-slate-600 dark:text-slate-300'
              }`}
            >
              {integrationDetail}
            </div>
          </div>
        </div>

        {needsUpdate ? (
          <StudioAnimatedIcon
            animation={rotateCw}
            fallback={<RotateCw size={13} />}
            size={13}
            interaction="click-replay"
            disabled={isLoading || !isInstalled}
            playing={isLoading}
            onActivate={() => onToggleProxy(hostKey, isProxyActive)}
            render={(events, icon) => (
              <button
                {...events}
                type="button"
                disabled={isLoading || !isInstalled}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[var(--md-sys-color-primary)] hover:brightness-95 text-[var(--md-sys-color-on-primary)] text-xs font-semibold shadow-xs transition-colors cursor-pointer shrink-0 disabled:opacity-50 disabled:cursor-not-allowed"
                title="更新代理端口配置"
              >
                {icon}
                <span>{s.hostUpdateAction || '更新配置'}</span>
              </button>
            )}
          />
        ) : (
          <button
            type="button"
            disabled={isLoading || !isInstalled}
            onClick={() => onToggleProxy(hostKey, isProxyActive)}
            className={`relative inline-flex h-6 w-11 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none ${
              isProxyActive ? 'bg-[var(--md-sys-color-primary)]' : 'bg-[var(--md-sys-color-surface-container-highest)]'
            } ${isLoading || !isInstalled ? 'opacity-50 cursor-not-allowed' : ''}`}
            title={isProxyActive ? '恢复直连' : '开启代理接管'}
          >
            <span
              className={`pointer-events-none inline-block h-5 w-5 transform rounded-full bg-white shadow-lg ring-0 transition duration-200 ease-in-out ${
                isProxyActive ? 'translate-x-5' : 'translate-x-0'
              }`}
            />
          </button>
        )}
      </div>

      {/* 3. 自定义路径显示（若有） */}
      {host?.custom_path && (
        <div
          onClick={() => onConfigurePath?.(hostKey)}
          title="点击修改安装路径"
          className="flex items-center gap-1.5 text-[11px] font-mono text-[var(--studio-text-muted)] hover:text-[var(--studio-text-accent)] cursor-pointer mb-2 truncate"
        >
          <Folder size={12} />
          <span className="truncate">{host.custom_path}</span>
        </div>
      )}

      {/* 4. 底部统一右对齐的操作按钮组：图标只在真实点击后播放一次 */}
      <div className="flex items-center justify-end gap-2 pt-2 border-t border-slate-100 dark:border-slate-800/60">
        <StudioAnimatedIcon
          animation={rotateCw}
          fallback={<RotateCw size={13} className="text-slate-500 dark:text-slate-400" />}
          size={13}
          interaction="click-replay"
          disabled={isRefreshing || isLoading}
          playing={isRefreshing}
          onActivate={() => onRefreshHost(hostKey)}
          render={(events, icon) => (
            <button
              {...events}
              type="button"
              disabled={isRefreshing || isLoading}
              title="刷新宿主状态与版本"
              className={`flex items-center gap-1.5 px-3 py-1.5 rounded-xl border text-slate-700 dark:text-slate-200 hover:text-slate-900 dark:hover:text-white bg-white hover:bg-slate-50 dark:bg-slate-800 dark:hover:bg-slate-700 transition-colors cursor-pointer shadow-2xs text-xs font-semibold ${
                isDark ? 'border-slate-700' : 'border-slate-200'
              }`}
            >
              <span className={`inline-flex shrink-0 ${isRefreshing ? 'text-[var(--studio-text-accent)]' : 'text-slate-500 dark:text-slate-400'}`}>{icon}</span>
              <span>刷新</span>
            </button>
          )}
        />

        {isRunning && (
          <StudioAnimatedIcon
            animation={power}
            fallback={<Power size={13} />}
            size={13}
            interaction="click-replay"
            disabled={isLoading}
            onActivate={() => onControlHost(hostKey, 'terminate')}
            render={(events, icon) => (
              <button
                {...events}
                type="button"
                disabled={isLoading}
                title="强制退出该宿主进程"
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-xl border border-rose-200 dark:border-rose-900/60 text-xs font-bold text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950/40 transition-colors cursor-pointer shadow-2xs"
              >
                {icon}
                <span>{s.hostQuitTooltip || '关闭'}</span>
              </button>
            )}
          />
        )}

        {hostKey === 'cli' ? (
          <button
            type="button"
            disabled={!isProxyActive || isLoading}
            onClick={handleCopyCliCommand}
            title={!isProxyActive ? (s.hostCliLaunchCommandRequiresIntegration || '请先开启 CLI 代理接管') : undefined}
            className={`flex items-center gap-1.5 px-3.5 py-1.5 rounded-xl text-xs font-semibold transition-colors ${
              !isProxyActive || isLoading
                ? 'bg-slate-100 hover:bg-slate-200/80 dark:bg-slate-800 dark:hover:bg-slate-700 text-slate-600 dark:text-slate-400 border border-slate-200/80 dark:border-slate-700 cursor-pointer shadow-2xs'
                : 'bg-[var(--md-sys-color-primary)] hover:brightness-95 text-[var(--md-sys-color-on-primary)] shadow-xs cursor-pointer'
            }`}
          >
            {copiedCmd ? <Check size={13} /> : <Copy size={13} />}
            <span>{copiedCmd ? s.hostCopiedCliCommand || '已复制命令' : s.hostCopyCliLaunchCommand || '复制启动命令'}</span>
          </button>
        ) : isRunning ? (
          <StudioAnimatedIcon
            animation={rotateCcw}
            fallback={<RotateCcw size={13} />}
            size={13}
            interaction="click-replay"
            disabled={isLoading}
            onActivate={() => onControlHost(hostKey, 'restart')}
            render={(events, icon) => (
              <button
                {...events}
                type="button"
                disabled={isLoading}
                className="flex items-center gap-1.5 px-3.5 py-1.5 rounded-xl bg-[var(--md-sys-color-primary)] hover:brightness-95 text-[var(--md-sys-color-on-primary)] text-xs font-bold shadow-xs transition-colors cursor-pointer"
              >
                {icon}
                <span>{s.hostRestart || '重启'}</span>
              </button>
            )}
          />
        ) : isInstalled ? (
          <button
            type="button"
            onClick={() => onControlHost(hostKey, 'launch')}
            className="flex items-center gap-1.5 px-3.5 py-1.5 rounded-xl bg-[var(--md-sys-color-primary)] hover:brightness-95 text-[var(--md-sys-color-on-primary)] text-xs font-bold shadow-xs transition-colors cursor-pointer"
          >
            <Play size={13} />
            <span>{s.hostLaunch || '打开'}</span>
          </button>
        ) : (
          <button
            type="button"
            onClick={() => onConfigurePath?.(hostKey)}
            className="flex items-center gap-1.5 px-3.5 py-1.5 rounded-xl border border-slate-200 dark:border-slate-700 text-xs font-bold text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 transition-colors cursor-pointer shadow-2xs"
          >
            <Folder size={13} />
            <span>配置路径</span>
          </button>
        )}
      </div>
    </div>
  );
};
