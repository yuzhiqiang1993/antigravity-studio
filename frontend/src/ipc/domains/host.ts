import { currentMessage } from '../../i18n/index.ts';
import { StudioService } from "../../mygo";
import type {
  ComposerHUDConfig,
  HostCDPStatus,
  HostComposerPetPreview,
  HostControlResult,
  HostDetailedStatus,
  HostExperimentsConfig,
  HostExperimentsStatus,
  HostLaunchPreflightResult,
  HostLaunchPreview,
  HostLaunchVerificationResult,
  HostProxyToggleResult,
  PromptOptimizeRequest,
  PromptOptimizeResult,
  TitleModelOption,
} from "../../types/ipc";

export function requireHostStatuses(value: unknown, method: string): HostDetailedStatus[] {
  if (!Array.isArray(value) || value.length === 0) {
    const received = value === null ? 'null' : Array.isArray(value) ? '[]' : typeof value;
    throw new Error(currentMessage('ipcHostStatusMissing', { method, value: received }));
  }
  return value as HostDetailedStatus[];
}

export const hostApi = {

  /** 自定义宿主路径存在性校验（文件或目录）。 */
  hostPathExists: async (targetPath: string): Promise<boolean> => {
    return Boolean(await StudioService.hostPathExists(targetPath));
  },

  // Host Environments & Proxy Controls
  getHosts: async (): Promise<HostDetailedStatus[]> =>
    requireHostStatuses(await StudioService.getHosts(), 'StudioService.GetHosts'),

  refreshHosts: async (): Promise<HostDetailedStatus[]> =>
    requireHostStatuses(await StudioService.refreshHosts(), 'StudioService.RefreshHosts'),

  checkHostVersions: async (force: boolean = false): Promise<HostDetailedStatus[]> => {
    return (await StudioService.checkHostVersions(force)) || [];
  },

  injectHostProxy: async (hostType: string): Promise<HostProxyToggleResult | null> => {
    return (await StudioService.injectHostProxy(hostType)) ?? null;
  },

  restoreHostProxy: async (hostType: string): Promise<HostProxyToggleResult | null> => {
    return (await StudioService.restoreHostProxy(hostType)) ?? null;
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

  /** 获取通过 Studio 启动宿主时自动注入的命令行参数与环境变量预览。 */
  getHostLaunchPreview: async (hostType: string): Promise<HostLaunchPreview | null> => {
    return (await StudioService.getHostLaunchPreview(hostType)) ?? null;
  },

  /** 一键真实检测宿主启动路径、回环放行、透传代理与 Google 认证链路。 */
  verifyHostLaunchConfig: async (hostType = ''): Promise<HostLaunchVerificationResult> => {
    const result = await StudioService.verifyHostLaunchConfig(hostType);
    if (!result) {
      throw new Error(currentMessage('ipcInvalidResponse', { method: 'VerifyHostLaunchConfig' }));
    }
    return result;
  },

  /** 启动或重启已接管宿主前的模型目录实时预检。 */
  prepareHostLaunch: async (hostType: string): Promise<HostLaunchPreflightResult> => {
    const result = await StudioService.prepareHostLaunch(hostType);
    if (!result || !['ok', 'failed', 'warning', 'skipped'].includes(result.status)) {
      throw new Error(currentMessage('ipcInvalidResponse', { method: 'PrepareHostLaunch' }));
    }
    if (result.status === 'skipped' && !['not_managed', 'no_catalog_account'].includes(result.skip_reason ?? '')) {
      throw new Error(`PrepareHostLaunch: ${result.skip_reason || currentMessage('ipcHostSkipped')}`);
    }
    return result;
  },

  migrateSharedHostEnvironment: async (): Promise<void> => {
    await StudioService.migrateSharedHostEnvironment();
  },

  clearHostLocalGeminiApiKey: async (hostType: string): Promise<void> => {
    await StudioService.clearHostLocalGeminiApiKey(hostType);
  },

  getHostCDPStatus: async (): Promise<HostCDPStatus[]> => {
    return (await StudioService.getHostCDPStatus()) ?? [];
  },

  enableHostCDPDebug: async (hostType: string): Promise<void> => {
    await StudioService.enableHostCDPDebug(hostType);
  },

  injectHostComposer: async (hostType = 'all'): Promise<void> => {
    await StudioService.injectHostComposer(hostType);
  },

  stopHostComposer: async (hostType = 'all'): Promise<void> => {
    await StudioService.stopHostComposer(hostType);
  },

  getComposerConfig: async (): Promise<ComposerHUDConfig> => {
    const cfg = await StudioService.getComposerConfig();
    if (!cfg || typeof cfg.auto_inject !== 'boolean' || typeof cfg.optimize_model !== 'string' || typeof cfg.optimize_style !== 'string') {
      throw new Error(currentMessage('hostConfigIncomplete'));
    }
    return cfg;
  },

  saveComposerConfig: async (cfg: ComposerHUDConfig): Promise<void> => {
    await StudioService.saveComposerConfig(cfg);
  },

  getActiveComposerPet: async (): Promise<HostComposerPetPreview> => {
    const res = await StudioService.getActiveComposerPet();
    return res ?? { status: 'no_theme' };
  },

  getPromptOptimizeModelOptions: (): Promise<TitleModelOption[]> => StudioService.getPromptOptimizeModelOptions(),

  optimizePrompt: async (req: PromptOptimizeRequest): Promise<PromptOptimizeResult> => {
    const res = await StudioService.optimizePrompt(req);
    if (!res) {
      throw new Error(currentMessage('ipcOptimizeEmpty'));
    }
    return res;
  },

  getHostExperimentsStatus: async (): Promise<HostExperimentsStatus> => {
    const status = await StudioService.getHostExperimentsStatus();
    return status ?? {
      relay_proxy_running: false,
      enabled: false,
      active_override_count: 0,
      intercept_count: 0,
      last_intercepted_at_ms: 0,
      last_applied_count: 0,
      last_upstream_flag_count: 0,
    };
  },

  saveHostExperimentsConfig: async (cfg: HostExperimentsConfig): Promise<void> => {
    await StudioService.saveHostExperimentsConfig(cfg);
  },
};
