import React, { useState, useMemo, useEffect, useRef } from "react";
import { Eye, EyeOff } from "lucide-react";
import type {
  AccountInfo,
  ActivityLog,
  HostDetailedStatus,
  SystemSummary,
  TopologyEvent,
  ActiveSessionTrack,
} from "../../types";
import { StudioApi } from "../../ipc/bindings";
import { notify } from "../../stores/useNotificationStore";
import { dragRegionStyle } from "../../utils/windowControls";
import { resolveGatewayPort } from "../../utils/gatewayPort";

import { OverviewTopologySection } from "./components/OverviewTopologySection";
import { HostDiscoveryDialog } from "./components/HostDiscoveryDialog";
import { ExternalEnvironmentNoticeBanner } from "./components/ExternalEnvironmentNoticeBanner";
import { EcosystemCockpitBanner } from "./components/EcosystemCockpitBanner";
import { CustomHostPathDialog } from "../Settings/dialogs/CustomHostPathDialog";
import { useOverviewStore } from "../../stores/useOverviewStore";
import { useModelStore } from "../../stores/useModelStore";
import { useThemeStore } from "../../stores/useThemeStore";
import { usePrivacyStore } from "../../stores/usePrivacyStore";
import { useTranslation } from "../../i18n";
import type { HostKey } from "./types";

interface OverviewScreenProps {
  summary?: SystemSummary | null;
  accounts?: AccountInfo[];
  recentLogs?: ActivityLog[];
  hosts?: HostDetailedStatus[];
  latestEvent?: TopologyEvent | null;
  activeSessions?: ActiveSessionTrack[];
  config?: any;
  onRefresh?: () => void;
  onNavigateTab?: (tab: any) => void;
}

export const OverviewScreen: React.FC<OverviewScreenProps> = ({
  summary: propSummary,
  recentLogs: propRecentLogs,
  hosts: propHosts,
  latestEvent: propLatestEvent,
  activeSessions: propActiveSessions,
  config: propConfig,
  onRefresh = () => {},
  onNavigateTab,
}) => {
  const storeSummary = useOverviewStore((st) => st.summary);
  const storeHosts = useOverviewStore((st) => st.hosts);
  const storeRecentLogs = useOverviewStore((st) => st.recentLogs);
  const storeConfig = useModelStore((st) => st.config);

  const config = propConfig ?? storeConfig;
  const summary = propSummary ?? storeSummary;
  const hosts = propHosts ?? storeHosts;
  const recentLogs = propRecentLogs ?? storeRecentLogs;
  const { t, s } = useTranslation();
  const themeMode = useThemeStore((st) => st.themeMode);
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const togglePrivacyMode = usePrivacyStore((state) => state.togglePrivacyMode);
  const isDark =
    themeMode === "dark" ||
    (themeMode === "system" &&
      typeof window !== "undefined" &&
      Boolean(window.matchMedia?.("(prefers-color-scheme: dark)").matches));

  const [tickerCollapsed, setTickerCollapsed] = useState(false);
  const [operatingHost, setOperatingHost] = useState<string | null>(null);
  const hostOperationInFlight = useRef(false);
  const [refreshingHost, setRefreshingHost] = useState<string | null>(null);
  const refreshingTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [showDiscoveryDialog, setShowDiscoveryDialog] = useState(false);
  const [isCockpitInstalled, setIsCockpitInstalled] = useState<boolean | null>(null);
  const contentRef = useRef<HTMLDivElement | null>(null);
  const [customPathDialogState, setCustomPathDialogState] = useState<{
    key: HostKey;
    title: string;
    path: string;
    detectedPath?: string;
  } | null>(null);

  // 端口口径统一走 resolveGatewayPort：真实监听端口 > 配置端口 > Go 版默认端口
  const port = resolveGatewayPort(summary?.proxy_port, config?.go_proxy_port);

  // 宿主映射表
  const hostMap = useMemo(() => {
    const map: Record<string, HostDetailedStatus | undefined> = {};
    hosts.forEach((h) => {
      if (h.type === "app" || h.type === "standalone_app") map["app"] = h;
      else if (h.type === "extension" || h.type === "vscode") map["extension"] = h;
      else if (h.type === "cli") map["cli"] = h;
      else if (h.type === "ide") map["ide"] = h;
    });
    return map;
  }, [hosts]);

  const isIdeInstalled = Boolean(hostMap["ide"]?.is_installed);

  // 挂载及切入概览页时即时同步宿主探测状态，并在卸载时清理微延时定时器
  useEffect(() => {
    useOverviewStore.getState().fetchHosts().catch(() => {});
    return () => {
      if (refreshingTimerRef.current !== null) {
        clearTimeout(refreshingTimerRef.current);
        refreshingTimerRef.current = null;
      }
    };
  }, []);

  // 当存在尚未安装的宿主时，设置 8 秒温和后台探测轮询，一旦全部安装完成立即自动停止
  const hasUninstalledHosts = useMemo(() => {
    return (
      !hostMap['app']?.is_installed ||
      !hostMap['extension']?.is_installed ||
      !hostMap['cli']?.is_installed ||
      !hostMap['ide']?.is_installed
    );
  }, [hostMap]);

  useEffect(() => {
    if (!hasUninstalledHosts) return;
    const timer = setInterval(() => {
      useOverviewStore.getState().fetchHosts(true).catch(() => {});
    }, 8000);
    return () => clearInterval(timer);
  }, [hasUninstalledHosts]);

  // 探测 Cockpit 插件安装状态（仅在安装了 IDE 时按需探测）
  useEffect(() => {
    if (!isIdeInstalled) {
      setIsCockpitInstalled(null);
      return;
    }
    StudioApi.isCockpitPluginInstalled()
      .then((installed) => setIsCockpitInstalled(installed))
      .catch(() => setIsCockpitInstalled(false));
  }, [isIdeInstalled]);

  // 提取系统残留外部端点
  const externalEndpoints = useMemo(() => {
    const list: string[] = [];
    hosts.forEach((h) => {
      if (h.external_endpoint && !list.includes(h.external_endpoint)) {
        list.push(h.external_endpoint);
      }
    });
    return list;
  }, [hosts]);

  const handleToggleProxy = async (hostKey: HostKey, currentActive: boolean) => {
    if (hostOperationInFlight.current) return;
    hostOperationInFlight.current = true;
    setOperatingHost(hostKey);
    const targetEnabled = !currentActive;
    try {
      await useOverviewStore.getState().toggleHostProxy(hostKey, targetEnabled);
      if (targetEnabled) {
        notify.success(t('overviewProxyTakeoverSuccess', { host: getHostMetaTitle(hostKey) }));
      } else {
        notify.success(t('overviewProxyDirectSuccess', { host: getHostMetaTitle(hostKey) }));
      }
    } catch (err: any) {
      notify.error(t('overviewProxyToggleFailed', { error: err?.message || s.commonUnknownError || "未知错误" }));
    } finally {
      hostOperationInFlight.current = false;
      setOperatingHost(null);
    }
  };

  const executeControlHost = async (hostKey: HostKey, action: string) => {
    if (hostOperationInFlight.current) return;
    hostOperationInFlight.current = true;
    setOperatingHost(hostKey);
    const hostTitle = getHostMetaTitle(hostKey);
    try {
      const res = await StudioApi.controlHostProcess(hostKey, action);
      if (res?.success) {
        const template =
          action === "restart"
            ? s.hostRestartSuccess
            : action === "terminate" || action === "stop"
              ? s.hostStopSuccess
              : s.hostLaunchSuccess;
        notify.success(template.replace("$hostName", hostTitle));
      } else if (res) {
        notify.error(
          s.hostActionFailed
            .replace("$host", hostTitle)
            .replace("$error", res.message || s.commonUnknownError)
        );
      }
      await useOverviewStore.getState().fetchHosts();
    } catch (err: any) {
      notify.error(
        s.hostActionFailed
          .replace("$host", hostTitle)
          .replace("$error", err?.message || s.commonUnknownError)
      );
    } finally {
      hostOperationInFlight.current = false;
      setOperatingHost(null);
    }
  };

  // 高危操作二次确认防护（1:1 对齐 CMP requestKill / requestRestart ConfirmDialog 机制）
  const handleControlHost = (hostKey: HostKey, action: string) => {
    if (hostOperationInFlight.current) return;
    const hostTitle = getHostMetaTitle(hostKey);

    if (action === "terminate" || action === "stop") {
      notify.confirm({
        title: (s.hostKillConfirmTitle || "确认终止 $hostName 进程").replace(
          "$hostName",
          hostTitle
        ),
        message: (
          s.hostKillConfirmMessage ||
          "确定要强制终止 $hostName 进程吗？未保存的工作可能会丢失。是否继续？"
        ).replace("$hostName", hostTitle),
        confirmLabel: s.hostKill || "强制关闭",
        cancelLabel: s.commonCancel || "取消",
        isDestructive: true,
        onConfirm: () => executeControlHost(hostKey, action),
      });
      return;
    }

    if (action === "restart") {
      notify.confirm({
        title: (s.hostRestartConfirmTitle || "确认重启 $hostName").replace(
          "$hostName",
          hostTitle
        ),
        message: (
          s.hostRestartConfirmMessage ||
          "确定要重启 $hostName 吗？将关闭当前实例并重新打开。是否继续？"
        ).replace("$hostName", hostTitle),
        confirmLabel: s.hostRestart || "重启",
        cancelLabel: s.commonCancel || "取消",
        isDestructive: false,
        onConfirm: () => executeControlHost(hostKey, action),
      });
      return;
    }

    executeControlHost(hostKey, action);
  };

  const handleMigrateEnvironment = async () => {
    try {
      await StudioApi.migrateSharedHostEnvironment();
      notify.success(t('overviewEnvMigratedSuccess'));
      onRefresh();
    } catch (err: any) {
      notify.error(t('overviewEnvMigrateFailed', { error: err?.message || s.commonUnknownError || "未知错误" }));
    }
  };

  const handleRefreshHost = async (hostKey: HostKey) => {
    setRefreshingHost(hostKey);
    try {
      const error = await useOverviewStore.getState().fetchHosts(true);
      if (error !== null) {
        notify.error(s.hostStatusCheckFailed.replace('$error', () => error));
      } else {
        await useOverviewStore.getState().checkHostVersions(true);
        onRefresh();
      }
    } catch (error) {
      notify.error(s.hostStatusCheckFailed.replace('$error', () =>
        error instanceof Error ? error.message : String(error)));
    } finally {
      if (refreshingTimerRef.current !== null) {
        clearTimeout(refreshingTimerRef.current);
      }
      refreshingTimerRef.current = setTimeout(() => {
        refreshingTimerRef.current = null;
        setRefreshingHost(null);
      }, 600);
    }
  };

  const handleCopyAddress = () => {
    navigator.clipboard.writeText(`http://127.0.0.1:${port}`);
    notify.success(t('overviewProxyAddressCopied'));
  };

  const getHostMetaTitle = (key: HostKey) => {
    switch (key) {
      case "app":
        return "Antigravity App";
      case "extension":
        return "Antigravity for VS Code";
      case "cli":
        return "Antigravity CLI";
      case "ide":
        return "Antigravity IDE";
    }
  };

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
      {/* 顶部固定 Header 区域: 页面标题 (完全固定在顶部，不参与上下滚动，1:1 对齐 CMP OverviewScreen.kt) */}
      <div
        className="shrink-0 px-8 pt-7 pb-3 z-20 cursor-default select-none app-region-drag"
        data-app-region="drag"
        style={dragRegionStyle}
      >
        <div className="flex items-center justify-between min-h-[36px]">
          <h1 className="text-2xl font-bold text-[var(--studio-text-accent)] tracking-tight select-none">{s.navOverview}</h1>
          <div className="flex items-center gap-2 app-region-no-drag" data-app-region="no-drag">
            <button
              type="button"
              onClick={togglePrivacyMode}
              className={`text-xs font-semibold px-2.5 py-1.5 rounded-lg border transition-all flex items-center gap-1.5 cursor-pointer active:scale-95 ${
                isPrivacyMode
                  ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_15%,transparent)] text-[var(--md-sys-color-primary)] border-[color-mix(in_srgb,var(--md-sys-color-primary)_35%,transparent)] shadow-2xs'
                  : 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] border-[var(--md-sys-color-outline-variant)]'
              }`}
              title={isPrivacyMode ? (s.privacyModeTooltipOn || '退出隐私模式（显示完整项目、会话与账号）') : (s.privacyModeTooltipOff || '开启隐私脱敏模式（脱敏项目、会话与账号，方便截图分享）')}
            >
              {isPrivacyMode ? <EyeOff size={14} className="text-[var(--md-sys-color-primary)]" /> : <Eye size={14} />}
              <span>{isPrivacyMode ? (s.privacyModeOn || '隐私模式已开') : (s.privacyModeOff || '隐私模式')}</span>
            </button>
          </div>
        </div>
      </div>

      {/* 主体内容滚动容器 */}
      <div ref={contentRef} className="flex-1 min-h-0 overflow-y-auto px-8 pb-12 space-y-6">
        {/* 核心调度拓扑大盘：左侧宿主接驳通道 + 中央网关中枢 + 右侧目标模型 + 底部调度信息 */}
        <OverviewTopologySection
          hosts={hosts}
          activeSessions={propActiveSessions as any}
          summary={summary}
          recentLogs={recentLogs}
          latestEvent={propLatestEvent}
          isDark={isDark}
          isPrivacy={isPrivacyMode}
          isTickerCollapsed={tickerCollapsed}
          onTickerCollapseChange={setTickerCollapsed}
          onViewAllLogs={() => onNavigateTab?.('activity')}

          onCopyAddress={handleCopyAddress}
          actualPort={port}
          operatingHost={operatingHost}
          refreshingHost={refreshingHost}
          onToggleProxy={handleToggleProxy}
          onControlHost={handleControlHost}
          onRefreshHost={handleRefreshHost}
          onConfigurePath={(k) => {
            const currentCustomPath =
              (config?.custom_host_paths as any)?.[k] || hostMap[k]?.custom_path || "";
            const detectedPath = hostMap[k]?.install_path || "";
            setCustomPathDialogState({
              key: k,
              title: getHostMetaTitle(k),
              path: currentCustomPath,
              detectedPath,
            });
          }}
        />

        {/* 外部环境变量冲突预警条 (1:1 对齐 CMP ExternalEnvironmentNoticeBanner) */}
        {externalEndpoints.map((endpoint) => (
          <ExternalEnvironmentNoticeBanner
            key={endpoint}
            endpoint={endpoint}
            onMigrate={handleMigrateEnvironment}
            isDark={isDark}
          />
        ))}

        {/* 底部生态联动 Cockpit 横幅：安装了 IDE 且未安装 Cockpit 插件时温和浮现 */}
        {isIdeInstalled && isCockpitInstalled === false && (
          <EcosystemCockpitBanner isDark={isDark} />
        )}
      </div>

      {/* 宿主生态全景发现对话框 */}
      {showDiscoveryDialog && (
        <HostDiscoveryDialog
          hosts={hosts}
          onDismiss={() => setShowDiscoveryDialog(false)}
          onConfigurePath={(k, title) => {
            const currentCustomPath =
              (config?.custom_host_paths as any)?.[k] || hostMap[k]?.custom_path || "";
            const detectedPath = hostMap[k]?.install_path || "";
            setCustomPathDialogState({
              key: k,
              title: title,
              path: currentCustomPath,
              detectedPath,
            });
          }}
        />
      )}

      {/* 自定义宿主安装路径对话框 */}
      {customPathDialogState && (
        <CustomHostPathDialog
          hostKey={customPathDialogState.key}
          hostTitle={customPathDialogState.title}
          initialPath={customPathDialogState.path}
          detectedPath={customPathDialogState.detectedPath}
          onSave={async (newPath) => {
            const currentPaths = { ...(config?.custom_host_paths || {}) };
            if (newPath) {
              currentPaths[customPathDialogState.key] = newPath;
            } else {
              delete currentPaths[customPathDialogState.key];
            }
            if (config) {
              await StudioApi.saveConfig({ ...config, custom_host_paths: currentPaths });
              notify.success(t('overviewHostPathUpdated'));
              onRefresh();
            }
          }}
          onDismiss={() => setCustomPathDialogState(null)}
        />
      )}
    </div>
  );
};
