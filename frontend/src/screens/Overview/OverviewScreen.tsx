import React, { useState, useMemo, useEffect, useRef } from "react";
import type {
  AccountInfo,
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
import { HostCardItem } from "./components/HostCardItem";
import { HostCardSkeleton } from "./components/HostCardSkeleton";
import { AddHostDiscoveryCard } from "./components/AddHostDiscoveryCard";
import { HostDiscoveryDialog } from "./components/HostDiscoveryDialog";
import { HostOnboardingPanel } from "./components/HostOnboardingPanel";
import { ExternalEnvironmentNoticeBanner } from "./components/ExternalEnvironmentNoticeBanner";
import { EcosystemCockpitBanner } from "./components/EcosystemCockpitBanner";
import { CustomHostPathDialog } from "../Settings/dialogs/CustomHostPathDialog";
import { useOverviewStore } from "../../stores/useOverviewStore";
import { useModelStore } from "../../stores/useModelStore";
import { useThemeStore } from "../../stores/useThemeStore";
import { usePrivacyStore } from "../../stores/usePrivacyStore";
import { useTranslation } from "../../i18n";
import type { HostKey } from "./types";
import { resolveHostGridColumns } from "./hostGrid";

interface OverviewScreenProps {
  summary?: SystemSummary | null;
  accounts?: AccountInfo[];
  recentLogs?: any[];
  hosts?: HostDetailedStatus[];
  latestEvent?: TopologyEvent | null;
  activeSessions?: ActiveSessionTrack[];
  config?: any;
  onRefresh?: () => void;
}

const SORTED_HOST_KEYS: HostKey[] = ["app", "extension", "cli", "ide"];

export const OverviewScreen: React.FC<OverviewScreenProps> = ({
  summary: propSummary,
  recentLogs: propRecentLogs,
  hosts: propHosts,
  latestEvent: propLatestEvent,
  activeSessions: propActiveSessions,
  config: propConfig,
  onRefresh = () => {},
}) => {
  const storeSummary = useOverviewStore((st) => st.summary);
  const storeHosts = useOverviewStore((st) => st.hosts);
  const storeRecentLogs = useOverviewStore((st) => st.recentLogs);
  const storeLatestEvent = useOverviewStore((st) => st.latestEvent);
  const storeActiveSessions = useOverviewStore((st) => st.activeSessions);
  const hostsLoaded = useOverviewStore((st) => st.hostsLoaded);
  const storeConfig = useModelStore((st) => st.config);

  const config = propConfig ?? storeConfig;
  const summary = propSummary ?? storeSummary;
  const hosts = propHosts ?? storeHosts;
  const recentLogs = propRecentLogs ?? storeRecentLogs;
  const latestEvent = propLatestEvent ?? storeLatestEvent;
  const activeSessions = propActiveSessions ?? storeActiveSessions;
  const { s } = useTranslation();
  const themeMode = useThemeStore((st) => st.themeMode);
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const isDark =
    themeMode === "dark" ||
    (themeMode === "system" &&
      typeof window !== "undefined" &&
      Boolean(window.matchMedia?.("(prefers-color-scheme: dark)").matches));

  const [tickerCollapsed, setTickerCollapsed] = useState(false);
  const [operatingHost, setOperatingHost] = useState<string | null>(null);
  const [refreshingHost, setRefreshingHost] = useState<string | null>(null);
  const [showDiscoveryDialog, setShowDiscoveryDialog] = useState(false);
  const [isCockpitInstalled, setIsCockpitInstalled] = useState<boolean | null>(null);
  const [revealedCardKeys, setRevealedCardKeys] = useState<Set<string>>(new Set());
  const contentRef = useRef<HTMLDivElement | null>(null);
  const [hostGridColumns, setHostGridColumns] = useState<1 | 2 | 3>(2);
  const [customPathDialogState, setCustomPathDialogState] = useState<{
    key: HostKey;
    title: string;
    path: string;
  } | null>(null);

  // 端口口径统一走 resolveGatewayPort：真实监听端口 > 配置端口 > Go 版默认端口
  const port = resolveGatewayPort(summary?.proxy_port, config?.go_proxy_port);

  useEffect(() => {
    const element = contentRef.current;
    if (!element) return undefined;
    const updateColumns = () => setHostGridColumns(resolveHostGridColumns(element.clientWidth));
    updateColumns();
    const observer = new ResizeObserver(updateColumns);
    observer.observe(element);
    return () => observer.disconnect();
  }, []);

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

  const installedHostKeys = useMemo(() => {
    return SORTED_HOST_KEYS.filter((k) => Boolean(hostMap[k]?.is_installed));
  }, [hostMap]);

  const isIdeInstalled = Boolean(hostMap["ide"]?.is_installed);

  // 串行阶梯波浪入场动效：每隔 110ms 依次点亮一张卡片（1:1 对齐 CMP revealedCardKeys）
  useEffect(() => {
    if (installedHostKeys.length === 0) {
      setRevealedCardKeys(new Set());
      return;
    }
    const timers: ReturnType<typeof setTimeout>[] = [];
    installedHostKeys.forEach((key, index) => {
      const timer = setTimeout(() => {
        setRevealedCardKeys((prev) => new Set([...prev, key]));
      }, index * 110);
      timers.push(timer);
    });
    return () => timers.forEach(clearTimeout);
  }, [installedHostKeys.join(",")]);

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
    setOperatingHost(hostKey);
    const targetEnabled = !currentActive;
    try {
      await useOverviewStore.getState().toggleHostProxy(hostKey, targetEnabled);
      if (targetEnabled) {
        notify.success(`已为 ${getHostMetaTitle(hostKey)} 开启本地代理接管`);
      } else {
        notify.success(`已恢复 ${getHostMetaTitle(hostKey)} 为官方直连`);
      }
    } catch (err: any) {
      notify.error(`切换代理失败: ${err?.message || "未知错误"}`);
    } finally {
      setTimeout(() => setOperatingHost(null), 300);
    }
  };

  const executeControlHost = async (hostKey: HostKey, action: string) => {
    setOperatingHost(hostKey);
    try {
      const res = await StudioApi.controlHostProcess(hostKey, action);
      if (res && res.message) {
        notify.info(res.message);
      }
      setTimeout(onRefresh, 700);
    } catch (err: any) {
      notify.error(`操作失败: ${err?.message || "未知错误"}`);
    } finally {
      setTimeout(() => setOperatingHost(null), 800);
    }
  };

  // 高危操作二次确认防护（1:1 对齐 CMP requestKill / requestRestart ConfirmDialog 机制）
  const handleControlHost = (hostKey: HostKey, action: string) => {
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
      notify.success("已清除外部残留环境变量并同步至当前 Studio 环境");
      onRefresh();
    } catch (err: any) {
      notify.error(`环境迁移失败: ${err?.message || "未知错误"}`);
    }
  };

  const handleRefreshHost = (hostKey: HostKey) => {
    setRefreshingHost(hostKey);
    onRefresh();
    setTimeout(() => setRefreshingHost(null), 600);
  };

  const handleCopyAddress = () => {
    navigator.clipboard.writeText(`http://127.0.0.1:${port}`);
    notify.success("本地透明网关地址已复制至剪贴板");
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

  // 首次进入一律先展示骨架屏：只有探测结果返回后，才能判定「确实未安装」
  const isInitialDetecting = !hostsLoaded;
  // 1:1 对齐 CMP HostGridState：探测中 / 零宿主引导 / 宿主卡片三态
  const hostGridState: "detecting" | "onboarding" | "hosts" = isInitialDetecting
    ? "detecting"
    : installedHostKeys.length === 0
      ? "onboarding"
      : "hosts";

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
      {/* 顶部固定 Header 区域: 页面标题 (完全固定在顶部，不参与上下滚动，1:1 对齐 CMP OverviewScreen.kt) */}
      <div
        className="shrink-0 px-8 pt-7 pb-3 z-20 cursor-default select-none app-region-drag"
        data-app-region="drag"
        style={dragRegionStyle}
      >
        <div className="flex items-center justify-between min-h-[36px]">
          <h1 className="text-2xl font-bold text-[var(--studio-text-accent)] tracking-tight select-none">概览</h1>
        </div>
      </div>

      {/* 主体内容滚动容器 (内部独立平滑滚动，下滑时卡片自然穿入吸顶标题下方，标题始终固定在视口顶端) */}
      <div ref={contentRef} className="flex-1 min-h-0 overflow-y-auto px-8 pb-12 space-y-6">
        {/* 核心调度拓扑区：结构化三列拓扑 + 网关中枢 + 调度情报栏 (1:1 对齐 CMP OverviewTopologySection) */}
        <OverviewTopologySection
          hosts={hosts}
          activeSessions={activeSessions as any}
          summary={summary}
          recentLogs={recentLogs}
          latestEvent={latestEvent}
          isDark={isDark}
          isPrivacy={isPrivacyMode}
          isTickerCollapsed={tickerCollapsed}
          onTickerCollapseChange={setTickerCollapsed}
          onCopyAddress={handleCopyAddress}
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

        {/* 下方宿主生态管理大卡片 (1/2/3 列响应式网格，1:1 对齐 CMP) */}
        {/* 三态切换用 key 触发 180ms 淡入，对齐 CMP AnimatedContent */}
        <div key={hostGridState} className="studio-fade-in">
          {hostGridState === "detecting" ? (
            <div
              className="grid gap-5 auto-rows-fr"
              style={{ gridTemplateColumns: `repeat(${hostGridColumns}, minmax(0, 1fr))` }}
            >
              <HostCardSkeleton isDark={isDark} />
              <HostCardSkeleton isDark={isDark} />
              <HostCardSkeleton isDark={isDark} />
              <HostCardSkeleton isDark={isDark} />
            </div>
          ) : hostGridState === "onboarding" ? (
            <HostOnboardingPanel
              onExploreAll={() => setShowDiscoveryDialog(true)}
              onConfigurePath={() => {
                setCustomPathDialogState({
                  key: "app",
                  title: getHostMetaTitle("app"),
                  path: (config?.custom_host_paths as any)?.["app"] || "",
                });
              }}
            />
          ) : (
            <div
              className="grid gap-5 auto-rows-fr"
              style={{ gridTemplateColumns: `repeat(${hostGridColumns}, minmax(0, 1fr))` }}
            >
              {installedHostKeys.map((key) => (
                <HostCardItem
                  key={key}
                  hostKey={key}
                  host={hostMap[key]}
                  actualPort={port}
                  isDark={isDark}
                  isVisible={revealedCardKeys.has(key)}
                  isLoading={operatingHost === key}
                  isRefreshing={refreshingHost === key}
                  onToggleProxy={handleToggleProxy}
                  onControlHost={handleControlHost}
                  onRefreshHost={handleRefreshHost}
                  onConfigurePath={(k) => {
                    const currentCustomPath =
                      (config?.custom_host_paths as any)?.[k] || hostMap[k]?.custom_path || "";
                    setCustomPathDialogState({
                      key: k,
                      title: getHostMetaTitle(k),
                      path: currentCustomPath,
                    });
                  }}
                />
              ))}

              {/* 若未装满 4 个已安装客户端，展示探索发现卡片 (1:1 对齐 CMP AddHostDiscoveryCard) */}
              {installedHostKeys.length < 4 && (
                <AddHostDiscoveryCard onClick={() => setShowDiscoveryDialog(true)} />
              )}
            </div>
          )}
        </div>

        {/* 底部生态联动 Cockpit 横幅：安装了 IDE 且未安装 Cockpit 插件时温和浮现 (1:1 对齐 CMP EcosystemCockpitBanner) */}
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
            setCustomPathDialogState({
              key: k,
              title: title,
              path: currentCustomPath,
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
          onSave={async (newPath) => {
            const currentPaths = { ...(config?.custom_host_paths || {}) };
            if (newPath) {
              currentPaths[customPathDialogState.key] = newPath;
            } else {
              delete currentPaths[customPathDialogState.key];
            }
            if (config) {
              await StudioApi.saveConfig({ ...config, custom_host_paths: currentPaths });
              notify.success("宿主安装路径已更新并重新探测");
              onRefresh();
            }
          }}
          onDismiss={() => setCustomPathDialogState(null)}
        />
      )}
    </div>
  );
};
