import { currentMessage } from '../../i18n/index.ts';
import { StudioService } from "../../mygo";
import type {
  AccountAPIDebugResult,
  AccountAvailabilityCheckResult,
  AccountInfo,
  AccountPoolRelayConfig,
  AccountProxyConfig,
  AccountQuotaSnapshot,
  AccountSwitchReport,
  AccountSwitchRequest,
  AccountWakeItemState,
  AccountWakeProgress,
  AccountWakeRequest,
  AccountWakeTarget,
  OAuthURLResponse,
  OutboundProxyTestResult,
  QuotaRefreshResult,
  QuotaRefreshState,
  RelayServingAssignment,
  StartOAuthBrowserOptions,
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
    if (!result) throw new Error(currentMessage('ipcDebugEmpty'));
    return result;
  },

  getQuotaRefreshStates: (): Promise<Record<string, QuotaRefreshState>> =>
    StudioService.getQuotaRefreshStates(),

  getQuotas: async (): Promise<Record<string, AccountQuotaSnapshot>> => {
    const quotas = await StudioService.getQuotas();
    return quotas || {};
  },

  syncHostAuthorization: (accountId: string): Promise<void> =>
    StudioService.syncHostAuthorization(accountId),

  syncHostAccounts: async (): Promise<AccountInfo[]> =>
    (await StudioService.syncHostAccounts()) || [],

  getHostActiveEmails: async (): Promise<Record<string, string>> => {
    const emails = await StudioService.getHostActiveEmails();
    if (!emails || typeof emails !== 'object' || Array.isArray(emails) ||
        Object.values(emails).some((email) => typeof email !== 'string')) {
      throw new Error(currentMessage('ipcInvalidResponse', { method: 'StudioService.GetHostActiveEmails' }));
    }
    return emails;
  },

  refreshQuotas: (checkAvailability?: boolean): Promise<Record<string, QuotaRefreshResult>> =>
    checkAvailability === undefined
      ? StudioService.refreshQuotas()
      : StudioService.refreshQuotasWithOptions(checkAvailability),

  updateQuotaRefreshConfig: (
    enabled: boolean,
    activeIntervalSec: number,
    backgroundIntervalSec: number,
    backgroundEnabled: boolean,
  ): Promise<void> => StudioService.updateQuotaRefreshConfig(
    enabled, activeIntervalSec, backgroundIntervalSec, backgroundEnabled,
  ),

  saveAccount: async (acc: AccountInfo): Promise<void> => {
    await StudioService.saveAccount(acc);
  },

  deleteAccount: async (id: string): Promise<void> => {
    await StudioService.deleteAccount(id);
  },

  setPrimaryAccount: async (id: string): Promise<void> => {
    await StudioService.setPrimaryAccount(id);
  },

  refreshAccountQuota: (accountId: string, checkAvailability?: boolean): Promise<QuotaRefreshResult | null> =>
    checkAvailability === undefined
      ? StudioService.refreshAccountQuota(accountId)
      : StudioService.refreshAccountQuotaWithOptions(accountId, checkAvailability),

  checkAccountAvailability: async (accountId: string): Promise<AccountAvailabilityCheckResult> => {
    const result = await StudioService.checkAccountAvailability(accountId);
    if (!result) throw new Error(currentMessage('ipcAvailabilityEmpty'));
    return result;
  },

  updateAccountTags: async (id: string, tags: string[], note: string): Promise<void> => {
    await StudioService.updateAccountTags(id, tags, note);
  },

  updateAccountNote: async (id: string, note: string): Promise<void> => {
    await StudioService.updateAccountNote(id, note);
  },

  updateAccountUltraTier: async (id: string, ultraTier: string): Promise<void> => {
    await StudioService.updateAccountUltraTier(id, ultraTier);
  },

  updateAccountProxyConfig: async (id: string, proxyConfig: AccountProxyConfig | null): Promise<void> => {
    await StudioService.updateAccountProxyConfig(id, proxyConfig);
  },

  testAccountProxy: async (
    accountId: string,
    proxyConfig: AccountProxyConfig,
  ): Promise<OutboundProxyTestResult | null> => {
    return await StudioService.testAccountProxy(accountId, proxyConfig);
  },

  startAccountReauthorization: (accountId: string, openBrowser: boolean): Promise<OAuthURLResponse | null> =>
    StudioService.startAccountReauthorization(accountId, openBrowser),

  startAccountReauthorizationWithOptions: (
    accountId: string,
    opts: StartOAuthBrowserOptions,
  ): Promise<OAuthURLResponse | null> =>
    StudioService.startAccountReauthorizationWithOptions(accountId, opts),

  startGoogleOAuth: async (openBrowser: boolean = true): Promise<OAuthURLResponse | null> => {
    return await StudioService.startGoogleOAuth(openBrowser);
  },

  startGoogleOAuthWithOptions: (opts: StartOAuthBrowserOptions): Promise<OAuthURLResponse | null> =>
    StudioService.startGoogleOAuthWithOptions(opts),

  submitOAuthCode: async (code: string): Promise<AccountInfo | null> => {
    return await StudioService.submitOAuthCode(code);
  },

  togglePinAccount: async (id: string): Promise<void> => {
    await StudioService.togglePinAccount(id);
  },

  switchAccount: async (req: AccountSwitchRequest): Promise<AccountSwitchReport | null> => {
    return await StudioService.switchAccount(req);
  },

  getTopRelayBackupAccounts: async (
    hostAccountId: string,
    modelId: string
  ): Promise<AccountInfo[]> => {
    return (await StudioService.getTopRelayBackupAccounts(hostAccountId, modelId)) || [];
  },

  getAccountPoolCooldownScopes: async (): Promise<Record<string, string[]>> => {
    return (await StudioService.getAccountPoolCooldownScopes()) || {};
  },

  getActiveRelayAssignments: async (): Promise<RelayServingAssignment[]> => {
    return (await StudioService.getActiveRelayAssignments()) || [];
  },

  skipOAuthBrowserBinding: (state: string): Promise<void> => StudioService.skipOAuthBrowserBinding(state),

  cancelOAuthFlow: async (): Promise<void> => {
    await StudioService.cancelOAuthFlow();
  },

  waitForOAuthResult: async (timeoutSeconds: number = 180): Promise<AccountInfo | null> => {
    return await StudioService.waitForOAuthResult(timeoutSeconds);
  },

  importBatchInput: async (rawText: string) => {
    return await StudioService.importBatchInput(rawText);
  },

  getCustomTags: async (): Promise<string[]> => {
    return (await StudioService.getCustomTags()) || [];
  },

  getSuppressedHostSyncEmails: async (): Promise<string[]> => {
    return (await StudioService.getSuppressedHostSyncEmails()) || [];
  },

  createCustomTag: async (tag: string): Promise<void> => {
    await StudioService.createCustomTag(tag);
  },

  renameCustomTag: async (oldTag: string, newTag: string): Promise<void> => {
    await StudioService.renameCustomTag(oldTag, newTag);
  },

  deleteCustomTag: async (tag: string): Promise<void> => {
    await StudioService.deleteCustomTag(tag);
  },

  cleanInvalidAccounts: async (): Promise<number> => {
    return await StudioService.cleanInvalidAccounts();
  },

  getAccountToken: async (accountId: string): Promise<string> => {
    return await StudioService.getAccountToken(accountId);
  },

  exportAccounts: async (): Promise<string> => {
    return await StudioService.exportAccounts();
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

  claimAccountBankedQuotaReset: async (
    accountID: string,
    resetID: string
  ): Promise<AccountQuotaSnapshot | null> => {
    return await StudioService.claimAccountBankedQuotaReset(accountID, resetID);
  },
};
