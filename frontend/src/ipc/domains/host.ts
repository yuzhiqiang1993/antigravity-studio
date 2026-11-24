import { StudioService } from "../../mygo";
import type {
  ComposerHUDConfig,
  HostCDPStatus,
  HostControlResult,
  HostDetailedStatus,
  HostLaunchPreflightResult,
  PromptOptimizeRequest,
  PromptOptimizeResult,
  TitleModelOption,
} from "../../types/ipc";

export function requireHostStatuses(value: unknown, method: string): HostDetailedStatus[] {
  if (!Array.isArray(value) || value.length === 0) {
    throw new Error(`${method}: expected a non-empty host status array, received ${value === null ? "null" : Array.isArray(value) ? "[]" : typeof value}`);
  }
  return value as HostDetailedStatus[];
}

export const hostApi = {

  /** 自定义宿主路径存在性校验（文件或目录）。 */
  hostPathExists: async (targetPath: string): Promise<boolean> => {
    try {
      return Boolean(await StudioService.hostPathExists(targetPath));
    } catch (err) {
      console.warn('[IPC] hostPathExists fallback:', err);
      return false;
    }
  },

  // Host Environments & Proxy Controls
  getHosts: async (): Promise<HostDetailedStatus[]> =>
    requireHostStatuses(await StudioService.getHosts(), 'StudioService.GetHosts'),

  refreshHosts: async (): Promise<HostDetailedStatus[]> =>
    requireHostStatuses(await StudioService.refreshHosts(), 'StudioService.RefreshHosts'),

  checkHostVersions: async (force: boolean = false): Promise<HostDetailedStatus[]> => {
    return (await StudioService.checkHostVersions(force)) || [];
  },

  injectHostProxy: async (hostType: string): Promise<void> => {
    try {
      await StudioService.injectHostProxy(hostType);
    } catch (err) {
      console.error('[IPC] injectHostProxy failed:', err);
      throw err;
    }
  },

  restoreHostProxy: async (hostType: string): Promise<void> => {
    try {
      await StudioService.restoreHostProxy(hostType);
    } catch (err) {
      console.error('[IPC] restoreHostProxy failed:', err);
      throw err;
    }
  },

  controlHostProcess: async (hostType: string, action: string): Promise<HostControlResult> => {
    try {
      return (await StudioService.controlHostProcess(hostType, action)) ?? {
        success: false,
        message: '',
        host_type: hostType,
        action,
      };
    } catch (err) {
      console.warn('[IPC] controlHostProcess fallback:', err);
      return { success: false, message: String(err), host_type: hostType, action };
    }
  },

  /** 启动或重启已接管宿主前的模型目录实时预检。 */
  prepareHostLaunch: async (hostType: string): Promise<HostLaunchPreflightResult> => {
    try {
      const res = await StudioService.prepareHostLaunch(hostType);
      if (res && typeof res.status === 'string') {
        return res;
      }
    } catch (err) {
      console.warn('[IPC] prepareHostLaunch fallback:', err);
    }
    return {
      host_type: hostType,
      status: 'skipped',
      skip_reason: 'ipc_unavailable',
      model_count: 0,
      has_cached_catalog: false,
    };
  },

  migrateSharedHostEnvironment: async (): Promise<void> => {
    try {
      await StudioService.migrateSharedHostEnvironment();
    } catch (err) {
      console.error('[IPC] migrateSharedHostEnvironment failed:', err);
      throw err;
    }
  },

  getHostCDPStatus: async (): Promise<HostCDPStatus[]> => {
    try {
      return (await StudioService.getHostCDPStatus()) ?? [];
    } catch (err) {
      console.warn('[IPC] getHostCDPStatus fallback:', err);
      return [];
    }
  },

  enableHostCDPDebug: async (hostType: string): Promise<void> => {
    try {
      await StudioService.enableHostCDPDebug(hostType);
    } catch (err) {
      console.error('[IPC] enableHostCDPDebug failed:', err);
      throw err;
    }
  },

  injectHostComposer: async (hostType = 'all'): Promise<void> => {
    try {
      await StudioService.injectHostComposer(hostType);
    } catch (err) {
      console.error('[IPC] injectHostComposer failed:', err);
      throw err;
    }
  },

  stopHostComposer: async (hostType = 'all'): Promise<void> => {
    try {
      await StudioService.stopHostComposer(hostType);
    } catch (err) {
      console.error('[IPC] stopHostComposer failed:', err);
      throw err;
    }
  },

  getComposerConfig: async (): Promise<ComposerHUDConfig> => {
    const cfg = await StudioService.getComposerConfig();
    if (!cfg || typeof cfg.auto_inject !== 'boolean' || typeof cfg.optimize_model !== 'string' || typeof cfg.optimize_style !== 'string') {
      throw new Error('Incomplete Composer HUD configuration');
    }
    return cfg;
  },

  saveComposerConfig: async (cfg: ComposerHUDConfig): Promise<void> => {
    try {
      await StudioService.saveComposerConfig(cfg);
    } catch (err) {
      console.error('[IPC] saveComposerConfig failed:', err);
      throw err;
    }
  },

  getPromptOptimizeModelOptions: (): Promise<TitleModelOption[]> => StudioService.getPromptOptimizeModelOptions(),

  optimizePrompt: async (req: PromptOptimizeRequest): Promise<PromptOptimizeResult> => {
    try {
      const res = await StudioService.optimizePrompt(req);
      if (!res) {
        throw new Error('提示词优化返回空结果');
      }
      return res;
    } catch (err) {
      console.error('[IPC] optimizePrompt failed:', err);
      throw err;
    }
  },
};
