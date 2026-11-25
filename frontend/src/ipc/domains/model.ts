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
    return (await StudioService.getProviderPresets()) || [];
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
    await StudioService.deleteProviderConfig(providerId);
  },

  syncOfficialModels: async (): Promise<void> => {
    await StudioService.syncOfficialModels();
  },

  ensureOfficialCatalog: async (): Promise<void> => {
    await StudioService.ensureOfficialCatalog();
  },

  getOfficialCatalog: async () => {
    return (await StudioService.getOfficialCatalog()) || null;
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
    await StudioService.saveProviderWithBindings(provider, bindings);
  },

  saveSingleProviderModel: async (binding: ProviderModelBinding): Promise<void> => {
    await StudioService.saveSingleProviderModel(binding);
  },

  toggleOfficialModelGroup: async (modelIds: string[], enable: boolean): Promise<void> => {
    await StudioService.toggleOfficialModelGroup(modelIds, enable);
  },

  setOfficialCatalogAccount: async (accountID: string): Promise<void> => {
    await StudioService.setOfficialCatalogAccount(accountID);
  },

  setOfficialCatalogHost: async (host: string): Promise<void> => {
    await StudioService.setOfficialCatalogHost(host);
  },

  toggleCustomModel: async (bindingId: string): Promise<void> => {
    await StudioService.toggleCustomModel(bindingId);
  },

  deleteSingleModel: async (bindingId: string): Promise<void> => {
    await StudioService.deleteSingleModel(bindingId);
  },

  saveCompressionPolicy: async (
    targetType: string,
    targetId: string,
    policy: ModelCompressionPolicy | null
  ): Promise<void> => {
    await StudioService.saveCompressionPolicy(targetType, targetId, policy);
  },

  testProviderModels: async (providerId: string): Promise<ModelTestResult[]> => {
    return await StudioService.testProviderModels(providerId);
  },

  testModelConnection: async (req: ModelTestRequest): Promise<ModelTestResult | null> => {
    return await StudioService.testModelConnection(req);
  },
};
