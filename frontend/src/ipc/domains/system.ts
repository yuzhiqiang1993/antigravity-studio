import { StudioService } from "../../mygo";
import { currentWindow, isMyGo } from "mygo-runtime";
import type {
  AppConfig,
  AppInfo,
  NetworkDiagnosis,
  OutboundProxyConfig,
  OutboundProxyInspection,
  OutboundProxyTestResult,
  OverviewData,
  RuntimePerformanceSnapshot,
  UpstreamHealthStatus,
} from "../../types/ipc";
import type { SystemSummary } from "../../types";

export const systemApi = {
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
    try {
      return await StudioService.triggerGC();
    } catch (err) {
      console.warn('[IPC] triggerGC fallback:', err);
      return null;
    }
  },

  // Overview cockpit
  getOverviewData: async (): Promise<OverviewData | null> => StudioService.getOverviewData(),

  revealInFileManager: async (targetPath: string) => {
    try {
      await StudioService.revealInFileManager(targetPath);
    } catch (err) {
      console.error('[IPC] revealInFileManager failed:', err);
    }
  },

  testOutboundProxy: async (cfg: OutboundProxyConfig): Promise<OutboundProxyTestResult | null> => {
    return await StudioService.testOutboundProxy(cfg);
  },

  /** 获取当前上游代理节点与官方模型目录健康状态快照。 */
  getUpstreamHealth: async (): Promise<UpstreamHealthStatus> => {
    try {
      const status = await StudioService.getUpstreamHealth();
      if (status && typeof status.status === 'string') {
        return status;
      }
    } catch (err) {
      console.warn('[IPC] getUpstreamHealth fallback:', err);
    }
    return { status: 'healthy', kind: 'healthy', cached_model_count: 0 };
  },

  /** 清理系统代理缓存与空闲连接后重新同步官方目录，返回最新节点健康态。 */
  retryUpstreamSync: async (): Promise<UpstreamHealthStatus> => {
    return await StudioService.retryUpstreamSync();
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
    try {
      await StudioService.setLightweightMode(enabled);
    } catch (err) {
      console.warn('[IPC] setLightweightMode failed:', err);
      throw err;
    }
  },

  openTrayPanel: async (): Promise<void> => {
    try {
      await StudioService.openTrayPanel();
    } catch (err) {
      console.warn('[IPC] openTrayPanel fallback:', err);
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
