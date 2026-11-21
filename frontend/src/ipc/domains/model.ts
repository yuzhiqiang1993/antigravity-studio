import { StudioService } from "../../mygo";
import type {
  EffectiveContextProfile,
  ModelCompressionPolicy,
  ModelTestRequest,
  ModelTestResult,
  Provider,
  ProviderModelBinding,
  ProviderModelCatalogResult,
} from "../../types/ipc";

export const modelApi = {

  // Provider model discovery
  fetchProviderModels: async (provider: Provider): Promise<ProviderModelCatalogResult> => {
    return await StudioService.fetchProviderModels(provider);
  },

  testProviderModelInline: async (provider: Provider, modelID: string): Promise<ModelTestResult | null> => {
    return await StudioService.testProviderModelInline(provider, modelID);
  },

  // Models Matrix
  getProviderPresets: async () => {
    try {
      return (await StudioService.getProviderPresets()) || [];
    } catch (err) {
      console.warn('[IPC] getProviderPresets fallback:', err);
      return [];
    }
  },

  /** 系统文件选择器选取 Google 服务账号凭据文件；取消时返回 null，文件无效时抛错。 */
  selectGoogleCredentialsFile: async (title: string) => {
    return await StudioService.selectGoogleCredentialsFile(title);
  },

  /** 校验手动填写的凭据文件路径，返回项目 ID 与服务账号邮箱。 */
  inspectGoogleCredentialsFile: async (path: string) => {
    return await StudioService.inspectGoogleCredentialsFile(path);
  },

  deleteProviderConfig: async (providerId: string) => {
    try {
      await StudioService.deleteProviderConfig(providerId);
    } catch (err) {
      console.error('[IPC] deleteProviderConfig failed:', err);
      throw err;
    }
  },

  syncOfficialModels: async (): Promise<void> => {
    await StudioService.syncOfficialModels();
  },

  ensureOfficialCatalog: async (): Promise<void> => {
    await StudioService.ensureOfficialCatalog();
  },

  getOfficialCatalog: async () => {
    try {
      return (await StudioService.getOfficialCatalog()) || null;
    } catch (err) {
      console.warn('[IPC] getOfficialCatalog fallback:', err);
      return null;
    }
  },

  getOfficialCatalogRaw: async (): Promise<string> => {
    return (await StudioService.getOfficialCatalogRaw()) || '';
  },

  getOfficialCatalogModified: async (): Promise<string> => {
    return (await StudioService.getOfficialCatalogModified()) || '';
  },

  resolveModelContextProfiles: async (
    modelIDs: string[],
  ): Promise<Record<string, EffectiveContextProfile>> => {
    if (!Array.isArray(modelIDs) || modelIDs.length === 0) return {};
    try {
      const res = await StudioService.resolveModelContextProfiles(modelIDs);
      return res && typeof res === 'object' ? res : {};
    } catch (err) {
      console.warn('[IPC] resolveModelContextProfiles fallback:', err);
      return {};
    }
  },

  saveProviderWithBindings: async (provider: Provider, bindings: ProviderModelBinding[]): Promise<void> => {
    try {
      await StudioService.saveProviderWithBindings(provider, bindings);
    } catch (err) {
      console.error('[IPC] saveProviderWithBindings failed:', err);
      throw err;
    }
  },

  toggleOfficialModelGroup: async (modelIds: string[], enable: boolean): Promise<void> => {
    try {
      await StudioService.toggleOfficialModelGroup(modelIds, enable);
    } catch (err) {
      console.error('[IPC] toggleOfficialModelGroup failed:', err);
      throw err;
    }
  },

  setOfficialCatalogAccount: async (accountID: string): Promise<void> => {
    await StudioService.setOfficialCatalogAccount(accountID);
  },

  setOfficialCatalogHost: async (host: string): Promise<void> => {
    try {
      await StudioService.setOfficialCatalogHost(host);
    } catch (err) {
      console.error('[IPC] setOfficialCatalogHost failed:', err);
      throw err;
    }
  },

  toggleCustomModel: async (bindingId: string): Promise<void> => {
    try {
      await StudioService.toggleCustomModel(bindingId);
    } catch (err) {
      console.error('[IPC] toggleCustomModel failed:', err);
      throw err;
    }
  },

  deleteSingleModel: async (bindingId: string): Promise<void> => {
    try {
      await StudioService.deleteSingleModel(bindingId);
    } catch (err) {
      console.error('[IPC] deleteSingleModel failed:', err);
      throw err;
    }
  },

  saveCompressionPolicy: async (
    targetType: string,
    targetId: string,
    policy: ModelCompressionPolicy | null
  ): Promise<void> => {
    try {
      await StudioService.saveCompressionPolicy(targetType, targetId, policy);
    } catch (err) {
      console.error('[IPC] saveCompressionPolicy failed:', err);
      throw err;
    }
  },

  testProviderModels: async (providerId: string): Promise<ModelTestResult[]> => {
    try {
      return await StudioService.testProviderModels(providerId);
    } catch (err) {
      console.warn('[IPC] testProviderModels failed:', err);
      throw err;
    }
  },

  testModelConnection: async (req: ModelTestRequest): Promise<ModelTestResult | null> => {
    try {
      return await StudioService.testModelConnection(req);
    } catch (err) {
      console.warn('[IPC] testModelConnection failed:', err);
      throw err;
    }
  },
};
