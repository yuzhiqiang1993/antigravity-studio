import { StudioService } from '../mygo';
import { currentWindow, isMyGo } from 'mygo-runtime';
import type {
  AccountProxyConfig,
  AppInfo,
  AccountAPIDebugResult,
  AccountPoolRelayConfig,
  AccountSwitchReport,
  ComposerHUDConfig,
  CustomDateRange,
  HostCDPStatus,
  HostControlResult,
  ModelCompressionPolicy,
  ModelTestRequest,
  ModelTestResult,
  OAuthURLResponse,
  OutboundProxyConfig,
  OutboundProxyTestResult,
  OverviewData,
  PromptOptimizeRequest,
  PromptOptimizeResult,
  Provider,
  ProviderModelBinding,
  ProviderModelCatalogResult,
  QuotaRefreshResult,
  QuotaRefreshState,
  RelayServingAssignment,
  TitleModelOption,
  UpdateCheckResult,
  UpdateDownloadState,
  UpdateSnapshot,
  OutboundProxyInspection,
  NetworkDiagnosis,
  RuntimePerformanceSnapshot,
  SessionCatalogResult,
  AccountWakeProgress,
  AccountWakeRequest,
  AccountWakeTarget,
  AccountWakeItemState,
  ActivityLogFilter,
  ModelPricingOverride,
  PricingCatalogCandidate,
  UsageFilter,
  UsageStats,
} from '../mygo';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
  ActivityLog,
  ActivityLogPage,
  ActivityPayload,
  AppConfig,
  HostDetailedStatus,
  SessionItem,
  SystemSummary,
} from '../types';

export type { AccountSwitchReport } from '../mygo';

export type AccountDebugEndpoint = 'loadCodeAssist' | 'retrieveUserQuotaSummary' | 'fetchAvailableModels' | 'streamGenerateContent';
export type AccountExportFormat = 'studio' | 'cpa' | 'sub2api' | 'refresh_tokens';

export function requireHostStatuses(value: unknown, method: string): HostDetailedStatus[] {
  if (!Array.isArray(value) || value.length === 0) {
    throw new Error(`${method}: expected a non-empty host status array, received ${value === null ? 'null' : Array.isArray(value) ? '[]' : typeof value}`);
  }
  return value as HostDetailedStatus[];
}

/**
 * 会话查询过滤参数（snake_case，与 Go 端 `model.SessionFilter` 的 json tag 严格对齐）。
 */
export interface SessionQueryFilter {
  query?: string;
  source_type?: string | null;
  selected_workspace?: string | null;
  group_by_path?: boolean;
  sort_order?: string;
}

export type SessionsWithStatus = SessionCatalogResult;

export interface SessionWorkspaceSyncStatus {
  synced_hosts: string[];
  pending_hosts: string[];
  warnings: string[];
}

export interface SessionWorkspaceMoveResult extends SessionWorkspaceSyncStatus {
  workspace: string;
  project_id: string;
}

function requireSessionWorkspaceSyncStatus(value: unknown, method: string): SessionWorkspaceSyncStatus {
  const status = value as SessionWorkspaceSyncStatus | null;
  if (!status || ![status.synced_hosts, status.pending_hosts, status.warnings].every(
    (items) => Array.isArray(items) && items.every((item) => typeof item === 'string')
  )) {
    throw new Error(`${method}: invalid response`);
  }
  return status;
}

/**
 * 强类型 MyGo IPC 客户端适配层 (StudioApi)
 * 100% 保持原有页面方法签名完全兼容，底层无缝桥接至 MyGo RPC。
 */
export const StudioApi = {
  // System summary & running status
  getSummary: async (): Promise<SystemSummary> => {
    return await StudioService.getSummary();
  },

  // App info
  getAppInfo: async (): Promise<AppInfo> => {
    return await StudioService.getAppInfo();
  },

  // Provider model discovery
  fetchProviderModels: async (provider: Provider): Promise<ProviderModelCatalogResult> => {
    return await StudioService.fetchProviderModels(provider);
  },

  testProviderModelInline: async (provider: Provider, modelID: string): Promise<ModelTestResult | null> => {
    return await StudioService.testProviderModelInline(provider, modelID);
  },

  // App update
  checkForUpdate: async (): Promise<UpdateCheckResult | null> => {
    return await StudioService.checkForUpdate();
  },

  getUpdateDownloadState: async (): Promise<UpdateDownloadState> => {
    return await StudioService.getUpdateDownloadState();
  },

  getUpdateSnapshot: async (): Promise<UpdateSnapshot | null> => {
    try {
      return await StudioService.getUpdateSnapshot();
    } catch {
      return null;
    }
  },

  consumePendingUpdateDialog: async (): Promise<boolean> => {
    try {
      return Boolean(await StudioService.consumePendingUpdateDialog());
    } catch {
      return false;
    }
  },

  openUpdateDialog: async (): Promise<void> => {
    await StudioService.openUpdateDialog();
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

  startUpdateDownload: async (version: string): Promise<void> => {
    await StudioService.startUpdateDownload(version);
  },

  cancelUpdateDownload: async (): Promise<void> => {
    await StudioService.cancelUpdateDownload();
  },

  installUpdate: async (): Promise<void> => {
    await StudioService.installUpdate();
  },

  quitAfterUpdate: async (): Promise<void> => {
    await StudioService.quitAfterUpdate();
  },

  showUpdateInFolder: async (): Promise<void> => {
    await StudioService.showUpdateInFolder();
  },

  ignoreUpdateVersion: async (version: string): Promise<void> => {
    await StudioService.ignoreUpdateVersion(version);
  },

  clearIgnoredVersion: async (): Promise<void> => {
    await StudioService.clearIgnoredVersion();
  },

  autoInstallUpdate: async (): Promise<void> => {
    await StudioService.autoInstallUpdate();
  },

  openExternalURL: async (target: string): Promise<void> => {
    await StudioService.openExternalURL(target);
  },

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

  updateAccountNote: async (id: string, note: string): Promise<void> => {
    try {
      await StudioService.updateAccountNote(id, note);
    } catch (err) {
      console.warn('[IPC] updateAccountNote fallback:', err);
      throw err;
    }
  },

  updateAccountTier: async (id: string, tier: string): Promise<void> => {
    try {
      await StudioService.updateAccountTier(id, tier);
    } catch (err) {
      console.warn('[IPC] updateAccountTier fallback:', err);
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

  getHostServingAccounts: async (): Promise<Record<string, string>> => {
    try {
      return (await StudioService.getHostServingAccounts()) || {};
    } catch (err) {
      console.warn('[IPC] getHostServingAccounts fallback:', err);
      return {};
    }
  },

  getAllServingAccountIDs: async (): Promise<string[]> => {
    try {
      return (await StudioService.getAllServingAccountIDs()) || [];
    } catch (err) {
      console.warn('[IPC] getAllServingAccountIDs fallback:', err);
      return [];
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

  importManualToken: async (token: string): Promise<AccountInfo> => {
    try {
      const res = await StudioService.importManualToken(token);
      if (!res) {
        throw new Error('导入失败: 无法换取用户资料');
      }
      return res;
    } catch (err) {
      console.error('[IPC] importManualToken failed:', err);
      throw err;
    }
  },

  importBatchTokens: async (tokens: string[]): Promise<AccountInfo[]> => {
    try {
      return await StudioService.importBatchTokens(tokens);
    } catch (err) {
      console.error('[IPC] importBatchTokens failed:', err);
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

  importAccounts: async (jsonContent: string): Promise<number> => {
    try {
      return await StudioService.importAccounts(jsonContent);
    } catch (err) {
      console.error('[IPC] importAccounts failed:', err);
      throw err;
    }
  },

  // Activity Logs & Payload Audit
  // 概览只查询已结束的调用；失败交给 store 处理，不能用空列表覆盖已有记录。
  getRecentLogs: async (limit: number = 20): Promise<ActivityLog[]> => {
    return (await StudioService.getRecentLogs(limit)) || [];
  },

  queryLogs: async (
    page: number,
    pageSize: number,
    search: string = '',
    modelId: string = '',
    statusCode: number = 0
  ): Promise<ActivityLogPage> => {
    try {
      return await StudioService.queryLogs(page, pageSize, search, modelId, statusCode);
    } catch (err) {
      console.warn('[IPC] queryLogs fallback:', err);
      return {
        items: [],
        total: 0,
        page,
        page_size: pageSize,
        total_pages: 0,
        statistics: {
          total_count: 0,
          failed_count: 0,
          average_first_token_ms: 0,
          first_token_samples: 0,
          average_tps: 0,
          tps_samples: 0,
          average_e2e_tps: 0,
          e2e_tps_samples: 0,
          average_duration: 0,
          duration_samples: 0,
          cache_hit_rate: 0,
          cache_samples: 0,
        },
      };
    }
  },

  // 时间范围与多维过滤共用后端查询，分页及统计由后端统一计算。
  queryLogsFiltered: async (query: ActivityLogFilter) => {
    try {
      const res = await StudioService.getActivityLogs(query);
      return res;
    } catch (err) {
      console.warn('[IPC] queryLogsFiltered fallback:', err);
      return null;
    }
  },

  // 聚合所选时间与筛选范围内的全部样本，不受分页影响。
  getModelLatencyStats: (query: ActivityLogFilter) => StudioService.getModelLatencyStats(query),

  getActivityDbDirectory: async () => {
    try {
      return (await StudioService.getActivityDbDirectory()) as string;
    } catch (err) {
      console.warn('[IPC] getActivityDbDirectory fallback:', err);
      return '';
    }
  },

  getActivityFilterFacets: async (limit: number = 50, query: ActivityLogFilter | null = null) => {
    try {
      const res = await StudioService.getActivityFilterFacets(limit, query);
      return res;
    } catch (err) {
      console.warn('[IPC] getActivityFilterFacets fallback:', err);
      return null;
    }
  },

  getLogPayload: async (logId: string): Promise<ActivityPayload | null> => {
    try {
      return await StudioService.getLogPayload(logId);
    } catch (err) {
      console.warn('[IPC] getLogPayload fallback:', err);
      return null;
    }
  },

  clearLogs: async (): Promise<void> => {
    await StudioService.clearLogs();
  },

  /** 活动日志库物理占用（db + wal + shm），返回字节数。 */
  getActivityDbSizeBytes: async (): Promise<number> => {
    try {
      return (await StudioService.getActivityDbSizeBytes()) || 0;
    } catch (err) {
      console.warn('[IPC] getActivityDbSizeBytes fallback:', err);
      return 0;
    }
  },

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

  // Sessions Roaming
  getSessions: async (filter: SessionQueryFilter = {}): Promise<SessionItem[]> => {
    const payload = {
      query: filter.query ?? '',
      source_type: filter.source_type ?? undefined,
      selected_workspace: filter.selected_workspace ?? undefined,
      group_by_path: filter.group_by_path ?? false,
      sort_order: filter.sort_order ?? 'recent',
    };
    try {
      return (await StudioService.getSessions(payload)) || [];
    } catch (err) {
      console.warn('[IPC] getSessions fallback:', err);
      return [];
    }
  },

  getSessionsWithStatus: async (filter: SessionQueryFilter = {}): Promise<SessionsWithStatus> => {
    const payload = {
      query: filter.query ?? '',
      source_type: filter.source_type ?? undefined,
      selected_workspace: filter.selected_workspace ?? undefined,
      group_by_path: filter.group_by_path ?? false,
      sort_order: filter.sort_order ?? 'recent',
    };
    const result = await StudioService.getSessionsWithStatus(payload);
    if (!result || !Array.isArray(result.items) || typeof result.source_detection_incomplete !== 'boolean') {
      throw new Error('StudioService.GetSessionsWithStatus: invalid response');
    }
    return result;
  },

  generateSessionTitles: async (sessionId: string, rejectedTitles: string[] = []): Promise<string[]> => {
    return (await StudioService.generateSessionTitles(sessionId, rejectedTitles)) || [];
  },

  updateAiTitleModel: async (modelId: string): Promise<void> => {
    await StudioService.updateAiTitleModel(modelId);
  },

  getAiTitleModelOptions: (): Promise<TitleModelOption[]> => StudioService.getAiTitleModelOptions(),

  renameSession: async (sessionId: string, newTitle: string) => {
    try {
      await StudioService.renameSession(sessionId, newTitle);
    } catch (err) {
      console.error('[IPC] renameSession failed:', err);
      throw err;
    }
  },

  deleteSession: async (sessionId: string) => {
    try {
      await StudioService.deleteSession(sessionId);
    } catch (err) {
      console.error('[IPC] deleteSession failed:', err);
      throw err;
    }
  },

  deleteSessions: async (sessionIds: string[]): Promise<number> => {
    return await StudioService.deleteSessions(sessionIds);
  },

  moveSessionWorkspace: async (sessionId: string, newWorkspace: string): Promise<SessionWorkspaceMoveResult> => {
    try {
      const result = await StudioService.moveSessionWorkspaceWithStatus(sessionId, newWorkspace);
      const status = requireSessionWorkspaceSyncStatus(result, 'StudioService.MoveSessionWorkspaceWithStatus');
      if (!result || typeof result.workspace !== 'string' || typeof result.project_id !== 'string') {
        throw new Error('StudioService.MoveSessionWorkspaceWithStatus: invalid response');
      }
      return { ...status, workspace: result.workspace, project_id: result.project_id };
    } catch (err) {
      console.error('[IPC] moveSessionWorkspace failed:', err);
      throw err;
    }
  },

  checkSessionWorkspaceSync: async (sessionId: string, newWorkspace: string): Promise<SessionWorkspaceSyncStatus> => {
    try {
      return requireSessionWorkspaceSyncStatus(
        await StudioService.checkSessionWorkspaceSync(sessionId, newWorkspace),
        'StudioService.CheckSessionWorkspaceSync'
      );
    } catch (err) {
      console.error('[IPC] checkSessionWorkspaceSync failed:', err);
      throw err;
    }
  },

  togglePinSession: async (sessionId: string) => {
    try {
      await StudioService.togglePinSession(sessionId);
    } catch (err) {
      console.error('[IPC] togglePinSession failed:', err);
      throw err;
    }
  },

  revealInFileManager: async (targetPath: string) => {
    try {
      await StudioService.revealInFileManager(targetPath);
    } catch (err) {
      console.error('[IPC] revealInFileManager failed:', err);
    }
  },

  // Usage Analytics & Trends
  getUsageStats: async (
    timeRange: string = '7d',
    customRange?: CustomDateRange | null,
    filters?: UsageFilter | null
  ): Promise<UsageStats | null> => {
    // 计价加载失败必须由用量页展示，不能回退成空值后继续显示旧金额。
    return await StudioService.getUsageStats(timeRange, customRange ?? null, filters ?? null);
  },
  refreshUsageStats: async (
    timeRange: string = '7d',
    customRange?: CustomDateRange | null,
    filters?: UsageFilter | null
  ): Promise<UsageStats | null> => {
    return await StudioService.refreshUsageStats(timeRange, customRange ?? null, filters ?? null);
  },
  searchPricingCatalog: async (
    query: string,
    limit: number = 30
  ): Promise<PricingCatalogCandidate[]> => {
    return (await StudioService.searchPricingCatalog(query, limit)) || [];
  },
  setModelPricingOverride: async (
    targetKey: string,
    override: ModelPricingOverride | null
  ): Promise<void> => {
    await StudioService.setModelPricingOverride(targetKey, override);
  },

  // 日志页自动滚动开关持久化
  setActivityAutoScroll: async (enabled: boolean): Promise<void> => {
    try {
      await StudioService.setActivityAutoScroll(enabled);
    } catch (err) {
      console.warn('[IPC] setActivityAutoScroll failed:', err);
    }
  },
  updateSessionAutoRefresh: async (seconds: number): Promise<void> => {
    try {
      await StudioService.updateSessionAutoRefresh(seconds);
    } catch (err) {
      console.error('[IPC] updateSessionAutoRefresh failed:', err);
      throw err;
    }
  },

  // Models Matrix
  getModels: async () => {
    try {
      return (await StudioService.getModels()) || [];
    } catch (err) {
      console.warn('[IPC] getModels fallback:', err);
      return [];
    }
  },

  getModelPresets: async () => {
    try {
      return (await StudioService.getModelPresets()) || [];
    } catch (err) {
      console.warn('[IPC] getModelPresets fallback:', err);
      return [];
    }
  },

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

  saveProviderConfig: async (provider: Provider) => {
    try {
      await StudioService.saveProviderConfig(provider);
    } catch (err) {
      console.error('[IPC] saveProviderConfig failed:', err);
      throw err;
    }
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

  updateSingleModel: async (binding: ProviderModelBinding): Promise<void> => {
    try {
      await StudioService.updateSingleModel(binding);
    } catch (err) {
      console.error('[IPC] updateSingleModel failed:', err);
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

  testOutboundProxy: async (cfg: OutboundProxyConfig): Promise<OutboundProxyTestResult | null> => {
    return await StudioService.testOutboundProxy(cfg);
  },

  // App Configuration
  setWindowBackgroundColor: (color: string): Promise<void> => StudioService.setWindowBackgroundColor(color),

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

  updateProxyPort: async (port: number): Promise<number> => {
    return await StudioService.updateProxyPort(port);
  },

  setRelayConfig: async (config: AccountPoolRelayConfig, expectedRevision: number): Promise<void> => {
    if (!Number.isSafeInteger(expectedRevision) || expectedRevision < 0) {
      throw new Error('SetRelayConfig requires an explicit non-negative expectedRevision');
    }
    await StudioService.setRelayConfig(config, expectedRevision);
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

export type {
  AccountWakeProgress,
  AccountWakeRequest,
  AccountWakeItemState,
  ClaudeModelOption,
  ClaudeScreeningStatus,
  AccountClaudeScreeningState,
  ClaudeScreeningProgress,
  ComposerHUDConfig,
  HostCDPStatus,
  PromptOptimizeRequest,
  PromptOptimizeResult,
} from '../mygo';
