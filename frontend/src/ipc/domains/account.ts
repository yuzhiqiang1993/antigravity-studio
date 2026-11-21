import { StudioService } from "../../mygo";
import { isMyGo } from "mygo-runtime";
import type {
  AccountAPIDebugResult,
  AccountInfo,
  AccountPoolRelayConfig,
  AccountProxyConfig,
  AccountQuotaSnapshot,
  AccountSwitchReport,
  AccountWakeItemState,
  AccountWakeProgress,
  AccountWakeRequest,
  AccountWakeTarget,
  ModelDispatchEvaluation,
  OAuthURLResponse,
  QuotaRefreshResult,
  QuotaRefreshState,
  RelayServingAssignment,
} from "../../types/ipc";

export type AccountDebugEndpoint = "loadCodeAssist" | "retrieveUserQuotaSummary" | "fetchAvailableModels" | "streamGenerateContent";
export type AccountExportFormat = "studio" | "cpa" | "sub2api" | "refresh_tokens";

export const accountApi = {

  // Accounts & Quotas
  getAccounts: async (): Promise<AccountInfo[]> => {
    const accs = await StudioService.getAccounts();
    return accs || [];
  },

  debugAccountAPI: async (accountId: string, endpoint: AccountDebugEndpoint, targetModel?: string): Promise<AccountAPIDebugResult> => {
    const result = targetModel
      ? await StudioService.debugAccountAPI(accountId, endpoint, targetModel)
      : await StudioService.debugAccountAPI(accountId, endpoint);
    if (!result) throw new Error('账号接口调试未返回结果');
    return result;
  },

  getQuotaRefreshStates: (): Promise<Record<string, QuotaRefreshState>> =>
    StudioService.getQuotaRefreshStates(),

  getQuotas: async (): Promise<Record<string, AccountQuotaSnapshot>> => {
    const quotas = await StudioService.getQuotas();
    return quotas || {};
  },

  syncHostAccounts: async (): Promise<AccountInfo[]> =>
    (await StudioService.syncHostAccounts()) || [],

  getHostActiveEmails: async (): Promise<Record<string, string>> => {
    const emails = await StudioService.getHostActiveEmails();
    if (!emails || typeof emails !== 'object' || Array.isArray(emails) ||
        Object.values(emails).some((email) => typeof email !== 'string')) {
      throw new Error('StudioService.GetHostActiveEmails: expected a host email map');
    }
    return emails;
  },

  refreshQuotas: (): Promise<Record<string, QuotaRefreshResult>> => StudioService.refreshQuotas(),

  updateQuotaRefreshConfig: async (
    enabled: boolean,
    activeIntervalSec: number,
    backgroundIntervalSec: number
  ): Promise<void> => {
    try {
      await StudioService.updateQuotaRefreshConfig(
        enabled,
        activeIntervalSec,
        backgroundIntervalSec
      );
    } catch (err) {
      console.error('[IPC] updateQuotaRefreshConfig failed:', err);
      throw err;
    }
  },

  saveAccount: async (acc: AccountInfo): Promise<void> => {
    await StudioService.saveAccount(acc);
  },

  deleteAccount: async (id: string): Promise<void> => {
    await StudioService.deleteAccount(id);
  },

  setPrimaryAccount: async (id: string): Promise<void> => {
    await StudioService.setPrimaryAccount(id);
  },

  refreshAccountQuota: (accountId: string): Promise<QuotaRefreshResult | null> =>
    StudioService.refreshAccountQuota(accountId),

  updateAccountTags: async (id: string, tags: string[], note: string): Promise<void> => {
    try {
      await StudioService.updateAccountTags(id, tags, note);
    } catch (err) {
      console.warn('[IPC] updateAccountTags fallback:', err);
      throw err;
    }
  },

  updateAccountProxyConfig: async (id: string, proxyConfig: AccountProxyConfig | null): Promise<void> => {
    try {
      await StudioService.updateAccountProxyConfig(id, proxyConfig);
    } catch (err) {
      console.warn('[IPC] updateAccountProxyConfig fallback:', err);
      throw err;
    }
  },

  startGoogleOAuth: async (openBrowser: boolean = true): Promise<OAuthURLResponse | null> => {
    return await StudioService.startGoogleOAuth(openBrowser);
  },

  submitOAuthCode: async (code: string): Promise<AccountInfo | null> => {
    try {
      return await StudioService.submitOAuthCode(code);
    } catch (err) {
      console.error('[IPC] submitOAuthCode failed:', err);
      throw err;
    }
  },

  togglePinAccount: async (id: string): Promise<void> => {
    try {
      await StudioService.togglePinAccount(id);
    } catch (err) {
      console.error('[IPC] togglePinAccount failed:', err);
      throw err;
    }
  },

  switchAccount: async (req: {
    targetAccountId: string;
    applyToIde: boolean;
    applyToAppCli: boolean;
    restartIde: boolean;
    restartApp: boolean;
    restartVsCode: boolean;
  }): Promise<AccountSwitchReport | null> => {
    try {
      return await StudioService.switchAccount(req);
    } catch (err) {
      console.error('[IPC] switchAccount failed:', err);
      throw err;
    }
  },

  getTopRelayBackupAccounts: async (
    hostAccountId: string,
    modelId: string
  ): Promise<AccountInfo[]> => {
    try {
      return (await StudioService.getTopRelayBackupAccounts(hostAccountId, modelId)) || [];
    } catch (err) {
      console.warn('[IPC] getTopRelayBackupAccounts failed:', err);
      throw err;
    }
  },

  getAccountPoolCooldownScopes: async (): Promise<Record<string, string[]>> => {
    try {
      return (await StudioService.getAccountPoolCooldownScopes()) || {};
    } catch (err) {
      console.warn('[IPC] getAccountPoolCooldownScopes fallback:', err);
      return {};
    }
  },

  getActiveRelayAssignments: async (): Promise<RelayServingAssignment[]> => {
    try {
      return (await StudioService.getActiveRelayAssignments()) || [];
    } catch (err) {
      console.warn('[IPC] getActiveRelayAssignments fallback:', err);
      return [];
    }
  },

  cancelOAuthFlow: async (): Promise<void> => {
    try {
      await StudioService.cancelOAuthFlow();
    } catch (err) {
      console.warn('[IPC] cancelOAuthFlow failed:', err);
    }
  },

  waitForOAuthResult: async (timeoutSeconds: number = 180): Promise<AccountInfo | null> => {
    try {
      return await StudioService.waitForOAuthResult(timeoutSeconds);
    } catch (err) {
      console.error('[IPC] waitForOAuthResult failed:', err);
      throw err;
    }
  },

  importBatchInput: async (rawText: string) => {
    try {
      return await StudioService.importBatchInput(rawText);
    } catch (err) {
      console.error('[IPC] importBatchInput failed:', err);
      throw err;
    }
  },

  getCustomTags: async (): Promise<string[]> => {
    try {
      return (await StudioService.getCustomTags()) || [];
    } catch (err) {
      console.error('[IPC] getCustomTags failed:', err);
      throw err;
    }
  },

  getSuppressedHostSyncEmails: async (): Promise<string[]> => {
    try {
      return (await StudioService.getSuppressedHostSyncEmails()) || [];
    } catch (err) {
      console.error('[IPC] getSuppressedHostSyncEmails failed:', err);
      throw err;
    }
  },

  createCustomTag: async (tag: string): Promise<void> => {
    try {
      await StudioService.createCustomTag(tag);
    } catch (err) {
      console.error('[IPC] createCustomTag failed:', err);
      throw err;
    }
  },

  renameCustomTag: async (oldTag: string, newTag: string): Promise<void> => {
    try {
      await StudioService.renameCustomTag(oldTag, newTag);
    } catch (err) {
      console.error('[IPC] renameCustomTag failed:', err);
      throw err;
    }
  },

  deleteCustomTag: async (tag: string): Promise<void> => {
    try {
      await StudioService.deleteCustomTag(tag);
    } catch (err) {
      console.error('[IPC] deleteCustomTag failed:', err);
      throw err;
    }
  },

  cleanInvalidAccounts: async (): Promise<number> => {
    try {
      return await StudioService.cleanInvalidAccounts();
    } catch (err) {
      console.error('[IPC] cleanInvalidAccounts failed:', err);
      throw err;
    }
  },

  getAccountToken: async (accountId: string): Promise<string> => {
    return await StudioService.getAccountToken(accountId);
  },

  exportAccounts: async (): Promise<string> => {
    try {
      return await StudioService.exportAccounts();
    } catch (err) {
      console.error('[IPC] exportAccounts failed:', err);
      throw err;
    }
  },

  exportAccountsForFormat: async (format: AccountExportFormat): Promise<string> => {
    return await StudioService.exportAccountsForFormat(format);
  },

  exportAccountsToFile: async (format: AccountExportFormat, title: string): Promise<string> => {
    return await StudioService.exportAccountsToFile(format, title);
  },

  setRelayConfig: async (config: AccountPoolRelayConfig, expectedRevision: number): Promise<void> => {
    if (!Number.isSafeInteger(expectedRevision) || expectedRevision < 0) {
      throw new Error('SetRelayConfig requires an explicit non-negative expectedRevision');
    }
    await StudioService.setRelayConfig(config, expectedRevision);
  },

  evaluateModelDispatch: async (draft: AccountPoolRelayConfig): Promise<ModelDispatchEvaluation> => {
    const res = await StudioService.evaluateModelDispatch(draft);
    return {
      series_options: Array.isArray(res?.series_options) ? res.series_options : [],
      availability: res?.availability && typeof res.availability === 'object' ? res.availability : {},
    };
  },

  openRelayConfigDialog: async (targetMode = ''): Promise<void> => {
    if (!isMyGo()) return;
    try {
      await StudioService.openRelayConfigDialog(targetMode);
    } catch (err) {
      console.warn('[IPC] openRelayConfigDialog fallback:', err);
    }
  },

  getAvailableClaudeModels: async () => {
    return await StudioService.getAvailableClaudeModels();
  },

  prepareAccountWake: async (
    accounts: { account_id: string; email: string }[]
  ): Promise<AccountWakeProgress> => {
    return await StudioService.prepareAccountWake(accounts);
  },

  setAccountWakeSelection: async (
    accountIDs: string[],
    selected: boolean
  ): Promise<AccountWakeProgress> => {
    return await StudioService.setAccountWakeSelection(accountIDs, selected);
  },

  startAccountWake: async (req: AccountWakeRequest): Promise<void> => {
    await StudioService.startAccountWake(req);
  },

  stopAccountWake: async (): Promise<AccountWakeProgress> => {
    return await StudioService.stopAccountWake();
  },

  getAccountWakeProgress: async (): Promise<AccountWakeProgress> => {
    return await StudioService.getAccountWakeProgress();
  },

  quickWakeAccount: async (
    accountID: string,
    targets: AccountWakeTarget[],
    prompt: string
  ): Promise<AccountWakeItemState | null> => {
    return await StudioService.quickWakeAccount(accountID, targets, prompt);
  },

  stopQuickWakeAccount: async (accountID: string): Promise<void> => {
    await StudioService.stopQuickWakeAccount(accountID);
  },

  prepareClaudeScreening: async (defaultRounds: number = 1, modelCount: number = 0) => {
    return await StudioService.prepareClaudeScreening(defaultRounds, modelCount);
  },

  toggleClaudeScreeningAccount: async (accountID: string, isSelected: boolean) => {
    await StudioService.toggleClaudeScreeningAccount(accountID, isSelected);
  },

  setAllClaudeScreeningSelected: async (selected: boolean) => {
    await StudioService.setAllClaudeScreeningSelected(selected);
  },

  startClaudeScreening: async (modelIDs: string[], rounds: number = 1, concurrency: number = 3) => {
    await StudioService.startClaudeScreening(modelIDs, rounds, concurrency);
  },

  stopClaudeScreening: async () => {
    await StudioService.stopClaudeScreening();
  },

  applyClaudeScreeningResults: async () => {
    return await StudioService.applyClaudeScreeningResults();
  },

  getClaudeScreeningProgress: async () => {
    return await StudioService.getClaudeScreeningProgress();
  },
};
