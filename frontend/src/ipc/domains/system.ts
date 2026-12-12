import { StudioService } from "../../mygo";
import { currentWindow, isMyGo } from "mygo-runtime";
import type {
  AccountProxyConfig,
  AppConfig,
  AppInfo,
  AntigravityRegions,
  EgressRegionResult,
  NetworkDiagnosis,
  NodeCheckRequest,
  OutboundProxyConfig,
  OutboundProxyInspection,
  OutboundProxyTestResult,
  OverviewData,
  RuntimePerformanceSnapshot,
  UpstreamHealthStatus,
} from "../../types/ipc";
import type { SystemSummary } from "../../types";

function requireUpstreamHealth(status: UpstreamHealthStatus, method: string): UpstreamHealthStatus {
  if (!status || typeof status.status !== 'string' || !status.status) {
    throw new Error(`StudioService.${method}: invalid response`);
  }
  return status;
}

export const systemApi = {
  discoverNodeSources: () => StudioService.discoverNodeSources(),
  selectNodeConfig: () => StudioService.selectNodeConfig(),
  selectNodeKernel: () => StudioService.selectNodeKernel(),
  startNodeCheck: (req: NodeCheckRequest) => StudioService.startNodeCheck(req),
  getNodeCheckSnapshot: () => StudioService.getNodeCheckSnapshot(),
  cancelNodeCheck: (runID: number) => StudioService.cancelNodeCheck(runID),

  // System summary & running status
  getSummary: async (): Promise<SystemSummary> => {
    return await StudioService.getSummary();
  },

  // App info
  getAppInfo: async (): Promise<AppInfo> => {
    return await StudioService.getAppInfo();
  },

  getRuntimePerformanceSnapshot: async (): Promise<RuntimePerformanceSnapshot> => {
    return await StudioService.getRuntimePerformanceSnapshot();
  },

  inspectOutboundProxy: async (cfg: OutboundProxyConfig): Promise<OutboundProxyInspection> => {
    return await StudioService.inspectOutboundProxy(cfg);
  },

  /** 网络体检：后端完成判定，前端按 issue 本地化文案。 */
  diagnoseNetwork: async (): Promise<NetworkDiagnosis> => {
    return await StudioService.diagnoseNetwork();
  },

  /** 可选的大模型润色建议；失败返回空串，不阻断体检结果展示。 */
  explainNetworkDiagnosis: async (diag: NetworkDiagnosis): Promise<string> => {
    try {
      return (await StudioService.explainNetworkDiagnosis(diag)) || '';
    } catch (err) {
      console.warn('[IPC] explainNetworkDiagnosis fallback:', err);
      return '';
    }
  },

  openExternalURL: async (target: string): Promise<void> => {
    await StudioService.openExternalURL(target);
  },

  restartProxy: async (desiredPort: number): Promise<number> => {
    return await StudioService.restartProxy(desiredPort);
  },

  triggerGC: async () => {
    return await StudioService.triggerGC();
  },

  // Overview cockpit
  getOverviewData: async (): Promise<OverviewData | null> => StudioService.getOverviewData(),

  revealInFileManager: async (targetPath: string): Promise<void> => {
    await StudioService.revealInFileManager(targetPath);
  },

  testOutboundProxy: async (cfg: OutboundProxyConfig): Promise<OutboundProxyTestResult | null> => {
    return await StudioService.testOutboundProxy(cfg);
  },

  getAntigravityRegions: (force: boolean): Promise<AntigravityRegions> =>
    StudioService.getAntigravityRegions(force),

  detectGlobalEgressRegion: async (): Promise<EgressRegionResult | null> => {
    return await StudioService.detectGlobalEgressRegion();
  },

  detectAccountProxyEgressRegions: async (expected: Record<string, AccountProxyConfig>): Promise<Record<string, EgressRegionResult>> => {
    return (await StudioService.detectAccountProxyEgressRegions(expected)) ?? {};
  },

  /** 获取当前上游代理节点与官方模型目录健康状态快照。 */
  getUpstreamHealth: async (): Promise<UpstreamHealthStatus> => {
    return requireUpstreamHealth(await StudioService.getUpstreamHealth(), 'GetUpstreamHealth');
  },

  /** 清理系统代理缓存与空闲连接后重新同步官方目录，返回最新节点健康态。 */
  retryUpstreamSync: async (): Promise<UpstreamHealthStatus> => {
    return requireUpstreamHealth(await StudioService.retryUpstreamSync(), 'RetryUpstreamSync');
  },

  // App Configuration
  setWindowBackgroundColor: async (color: string): Promise<void> => {
    if (!isMyGo()) return;
    await StudioService.setWindowBackgroundColor(color);
  },

  getConfig: async (): Promise<AppConfig> => {
    return await StudioService.getConfig();
  },

  saveConfig: async (cfg: AppConfig): Promise<void> => {
    // 浏览器预览无原生运行时，保留原有 no-op；原生保存失败必须由调用方处理。
    if (!isMyGo()) return;
    const revision = cfg.config_revision ?? 0;
    await StudioService.saveConfig(cfg);
    // 后端 CAS 成功恰好推进一版；本地草稿保留该提交版本，便于连续编辑。
    cfg.config_revision = revision + 1;
  },

  showWindow: async (): Promise<void> => {
    try {
      await StudioService.showWindow();
    } catch (err) {
      console.warn('[IPC] showWindow fallback:', err);
    }
  },

  hideWindow: async (): Promise<void> => {
    try {
      await StudioService.hideWindow();
    } catch (err) {
      console.warn('[IPC] hideWindow fallback:', err);
    }
  },

  quitApp: async (): Promise<void> => {
    try {
      await StudioService.quitApp();
    } catch (err) {
      console.warn('[IPC] quitApp fallback:', err);
    }
  },

  setLightweightMode: async (enabled: boolean): Promise<void> => {
    await StudioService.setLightweightMode(enabled);
  },

  openTrayPanel: async (): Promise<void> => {
    try {
      await StudioService.openTrayPanel();
    } catch (err) {
      console.warn('[IPC] openTrayPanel fallback:', err);
    }
  },

  syncTrayFlyoutSize: async (
    kind: 'panel' | 'menu',
    contentWidth: number,
    contentHeight: number,
    viewportWidth: number,
  ): Promise<void> => {
    if (!isMyGo()) return;
    try {
      await StudioService.syncTrayFlyoutSize(kind, contentWidth, contentHeight, viewportWidth);
    } catch (err) {
      console.warn('[IPC] syncTrayFlyoutSize fallback:', err);
    }
  },

  closeTrayPopup: async (): Promise<void> => {
    if (!isMyGo()) return;
    try {
      await currentWindow?.close?.();
    } catch (err) {
      console.warn('[IPC] closeTrayPopup fallback:', err);
    }
  },
};
