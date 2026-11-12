import React, { useMemo, useState, useEffect, useRef, useCallback } from 'react';
import { RefreshCw } from 'lucide-react';
import { useShallow } from 'zustand/react/shallow';
import type { AccountInfo, AccountQuotaSnapshot } from '../../types';
import type { QuotaRefreshState } from '../../mygo';
import { StudioApi } from '../../ipc/bindings';
import type { AccountExportFormat, AccountWakeProgress as BackendWakeProgress } from '../../ipc/bindings';
import { notify } from '../../stores/useNotificationStore';
import { useAccountStore } from '../../stores/useAccountStore';
import { useModelStore } from '../../stores/useModelStore';
import { useOverviewStore } from '../../stores/useOverviewStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useAccountViewStore } from '../../stores/useAccountViewStore';
import { useTranslation, type I18nDictionary } from '../../i18n';
import { AccountsTopBar } from './AccountsTopBar';
import { AccountPoolDashboard } from './AccountPoolDashboard';
import { AccountCard } from './AccountCard';
import {
  AccountPoolRelayConfig,
  AccountPoolRelayStrategy,
  type AccountModelTab,
  type AccountCardActions,
  type AccountCardState,
  type AccountOperationFeedback,
  isClaudeEligibleAccount,
  isAccountPoolMember,
  modelTabFamilyKey,
  toUiModel,
  resolveAccountAnomaly,
  resolveAccountTier,
  maskEmail,
  SORT_MODE_DEFAULT_DIRECTION,
  DEFAULT_CANDIDATE_MIN_PERCENT,
  DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS,
} from './types';
import { calculateDisplayAccounts } from './displaySorter';
import { runtimeSchedulingGroup, type SchedulingGroup } from './modelCapabilities';
import { resolveTierGroup, type TierGroup } from './tierResolver';
import { TierFilterChips, type TierFilterOption } from './TierFilterChips';
import { useCoalescedGridOrder, useFlipGridAnimation } from '../../hooks/useFlipGridAnimation';
import { useAccountsTransition } from './useAccountsTransition';
import { useQuotaResetClock } from '../../hooks/useQuotaResetClock';
import {
  accountSessionSignature,
  collectAccountModelActivity,
  collectActiveAccountRelays,
  resolveAccountHostEmails,
  type AccountRuntimeSession,
} from './accountActivity';
import { copyTextToClipboard } from '../../utils/clipboard';
import { DEFAULT_ACCOUNT_POOL_STRATEGY, accountPoolStrategyLabel } from '../../utils/accountPoolStrategy';
import {
  relayCandidateSelectionState,
  relaySuspensionMessageKeys,
  resolveRelayPoolDisableReason,
} from './dialogs/accountPoolRelayLogic';
import { configSaveErrorMessage, runConfigSave } from '../../utils/configSave';
import { dragRegionStyle, noDragStyle } from '../../utils/windowControls';

// 弹窗群按需动态懒加载（提升账号主界面渲染效率，避免初始解析 600KB 弹窗群）
const AddAccountModal = React.lazy(() => import('./dialogs/AddAccountModal').then(m => ({ default: m.AddAccountModal })));
const AccountExportDialog = React.lazy(() => import('./dialogs/AccountExportDialog').then(m => ({ default: m.AccountExportDialog })));
const AccountSwitchDialog = React.lazy(() => import('./dialogs/AccountSwitchDialog').then(m => ({ default: m.AccountSwitchDialog })));

const AccountWakeDialog = React.lazy(() => import('./dialogs/AccountWakeDialog').then(m => ({ default: m.AccountWakeDialog })));
const AccountAPIDebugDialog = React.lazy(() => import('./dialogs/AccountAPIDebugDialog').then(m => ({ default: m.AccountAPIDebugDialog })));
const AccountAnomalyDialog = React.lazy(() => import('./dialogs/AccountAnomalyDialog').then(m => ({ default: m.AccountAnomalyDialog })));
const AccountTagsDialog = React.lazy(() => import('./dialogs/AccountTagsDialog').then(m => ({ default: m.AccountTagsDialog })));
const ManageAccountTagsDialog = React.lazy(() => import('./dialogs/ManageAccountTagsDialog').then(m => ({ default: m.ManageAccountTagsDialog })));
const AccountProxyConfigDialog = React.lazy(() => import('./dialogs/AccountProxyConfigDialog').then(m => ({ default: m.AccountProxyConfigDialog })));
const AccountPoolRelayConfigDialog = React.lazy(() => import('./dialogs/AccountPoolRelayConfigDialog').then(m => ({ default: m.AccountPoolRelayConfigDialog })));
const QuotaRefreshConfigDialog = React.lazy(() => import('./dialogs/QuotaRefreshConfigDialog').then(m => ({ default: m.QuotaRefreshConfigDialog })));
const ClaudeScreeningDialog = React.lazy(() => import('./dialogs/ClaudeScreeningDialog').then(m => ({ default: m.ClaudeScreeningDialog })));
import type { ClaudeScreeningProgress } from '../../ipc/bindings';
import { StudioEvents } from '../../ipc/events';

const EMPTY_RELAY_BY_GROUP: NonNullable<AccountCardState['relayByGroup']> = {};
const EMPTY_RELAY_MAP = new Map<string, NonNullable<AccountCardState['relayByGroup']>>();
const EMPTY_SESSIONS: AccountRuntimeSession[] = [];

interface AccountCardHandlers {
  onSetActive: (acc: AccountInfo) => void;
  onRefresh: (accountId: string) => void;
  onCopyToken: (acc: AccountInfo) => void;
  onDelete: (acc: AccountInfo) => void;
  onTogglePin: (accountId: string) => void;
  onCopyEmail: (acc: AccountInfo) => void;
  onConfigureProxy: (acc: AccountInfo) => void;
  onWake: (accountId: string) => void;
  onManageTags: (acc: AccountInfo) => void;
  onScreenClaude: (accountId: string) => void;
  onNavigateToSession: (sessionId: string) => void;
  onDebugAPI: (acc: AccountInfo) => void;
  onOpenAnomaly: (acc: AccountInfo) => void;
}

interface AccountCardItemProps {
  acc: AccountInfo;
  snap: AccountQuotaSnapshot | null;
  isSingleRefreshing: boolean;
  quotaRefreshState: QuotaRefreshState | undefined;
  quotaRefreshFailed: boolean;
  availabilityNowSeconds: number;
  isPrivacyMode: boolean;
  isIdeActive: boolean;
  isAppCliActive: boolean;
  isAppActive: boolean;
  isSwitching: boolean;
  switchFeedback: AccountOperationFeedback | null;
  relayByGroup: NonNullable<AccountCardState['relayByGroup']>;
  rawAccountSessions: AccountRuntimeSession[];
  isInPool: boolean;
  isActivelyServing: boolean;
  servingModelFamily: string;
  isGeminiActive: boolean;
  isArgonActive: boolean;
  isClaudeActive: boolean;
  isDebugMode: boolean;
  modelTab: AccountModelTab;
  isDark: boolean;
  isCompactMode: boolean;
  hasNavigateToSession: boolean;
  handlers: AccountCardHandlers;
  s: I18nDictionary;
}

const AccountCardItem = React.memo<AccountCardItemProps>(({
  acc,
  snap,
  isSingleRefreshing,
  quotaRefreshState,
  quotaRefreshFailed,
  availabilityNowSeconds,
  isPrivacyMode,
  isIdeActive,
  isAppCliActive,
  isAppActive,
  isSwitching,
  switchFeedback,
  relayByGroup,
  rawAccountSessions,
  isInPool,
  isActivelyServing,
  servingModelFamily,
  isGeminiActive,
  isArgonActive,
  isClaudeActive,
  isDebugMode,
  modelTab,
  isDark,
  isCompactMode,
  hasNavigateToSession,
  handlers,
  s,
}) => {
  const cardUiModel = useMemo(() => toUiModel(acc), [acc]);
  const anomaly = useMemo(
    () => resolveAccountAnomaly(cardUiModel, snap, s),
    [cardUiModel, snap, s]
  );
  const accSessions = useMemo(() => {
    if (rawAccountSessions.length === 0) return EMPTY_SESSIONS;
    const filtered = rawAccountSessions.filter((session) =>
      modelTab === 'CLAUDE'
        ? runtimeSchedulingGroup(session) === 'claude'
        : runtimeSchedulingGroup(session) !== 'claude'
    );
    return filtered.length === 0 ? EMPTY_SESSIONS : filtered;
  }, [rawAccountSessions, modelTab]);

  const cardState = useMemo<AccountCardState>(() => ({
    isRefreshing: isSingleRefreshing,
    quotaRefreshState,
    quotaRefreshFailed,
    availabilityNowSeconds,
    isPrivacyMode,
    isIdeActive,
    isAppCliActive,
    isAppActive,
    isSwitching,
    switchFeedback,
    relayByGroup,
    activeSessions: accSessions,
    isInPool,
    isActivelyServing,
    servingModelFamily,
    isGeminiActive,
    isArgonActive,
    isClaudeActive,
    isPinned: acc.is_pinned,
    isDebugMode,
    modelTab,
  }), [
    isSingleRefreshing,
    quotaRefreshState,
    quotaRefreshFailed,
    availabilityNowSeconds,
    isPrivacyMode,
    isIdeActive,
    isAppCliActive,
    isAppActive,
    isSwitching,
    switchFeedback,
    relayByGroup,
    accSessions,
    isInPool,
    isActivelyServing,
    servingModelFamily,
    isGeminiActive,
    isArgonActive,
    isClaudeActive,
    acc.is_pinned,
    isDebugMode,
    modelTab,
  ]);

  const cardActions = useMemo<AccountCardActions>(() => ({
    onSetActive: () => handlers.onSetActive(acc),
    onRefresh: () => handlers.onRefresh(acc.id),
    onCopyToken: () => handlers.onCopyToken(acc),
    onDelete: () => handlers.onDelete(acc),
    onTogglePin: () => handlers.onTogglePin(acc.id),
    onCopyEmail: () => handlers.onCopyEmail(acc),
    onConfigureProxy: () => handlers.onConfigureProxy(acc),
    onWake: () => handlers.onWake(acc.id),
    onManageTags: () => handlers.onManageTags(acc),
    onScreenClaude: () => handlers.onScreenClaude(acc.id),
    onNavigateToSession: hasNavigateToSession ? handlers.onNavigateToSession : null,
    onDebugAPI: isDebugMode ? () => handlers.onDebugAPI(acc) : null,
  }), [acc, handlers, isDebugMode, hasNavigateToSession]);

  const onOpenAnomaly = useMemo(
    () => () => handlers.onOpenAnomaly(acc),
    [acc, handlers]
  );

  return (
    <div data-flip-id={acc.id} className="flex w-full flex-col">
      <AccountCard
        account={cardUiModel}
        quotaSnapshot={snap}
        state={cardState}
        actions={cardActions}
        anomaly={anomaly}
        onOpenAnomaly={onOpenAnomaly}
        isDark={isDark}
        isCompact={isCompactMode}
      />
    </div>
  );
});

export interface AccountsScreenProps {
  accounts?: AccountInfo[];
  quotas?: Record<string, AccountQuotaSnapshot>;
  onRefresh?: () => void;
  isDark?: boolean;
  onNavigateToSession?: (sessionId: string) => void;
}

export const AccountsScreen: React.FC<AccountsScreenProps> = ({
  accounts: propAccounts,
  quotas: propQuotas,
  onRefresh = () => {},
  isDark = false,
  onNavigateToSession,
}) => {
  const storeAccounts = useAccountStore((s) => s.accounts);
  const customTags = useAccountStore((s) => s.customTags);
  const storeQuotas = useAccountStore((s) => s.quotas);
  const accounts = propAccounts ?? storeAccounts;
  const quotas = propQuotas ?? storeQuotas;
  const quotaRefreshFailures = useAccountStore((state) => state.quotaRefreshFailures);
  const availabilityNowSeconds = useQuotaResetClock(quotas);
  const { t, s, language } = useTranslation();
  const isDebugMode = useModelStore((state) => Boolean(state.config?.developer_mode));
  const [debugAccount, setDebugAccount] = useState<{ id: string; email: string } | null>(null);

  useEffect(() => {
    if (!isDebugMode) setDebugAccount(null);
  }, [isDebugMode]);

  // 1. 模型族分段选项 (Gemini / Claude) — 提升至 store，切页后保留
  const modelTab = useAccountStore((s) => s.modelTab);
  const setModelTab = useAccountStore((s) => s.setModelTab);

  // 2. 搜索与筛选
  const searchQuery = useAccountStore((s) => s.searchQuery);
  const setSearchQuery = useAccountStore((s) => s.setSearchQuery);
  const selectedTag = useAccountStore((s) => s.selectedTag);
  const setSelectedTag = useAccountStore((s) => s.setSelectedTag);
  const tierFilter = useAccountStore((s) => s.tierFilter);
  const setTierFilter = useAccountStore((s) => s.setTierFilter);


  // 3. 排序模式与升降序
  const sortMode = useAccountStore((s) => s.sortMode);
  const setSortMode = useAccountStore((s) => s.setSortMode);
  const sortDirection = useAccountStore((s) => s.sortDirection);
  const setSortDirection = useAccountStore((s) => s.setSortDirection);

  // 4. 脱敏模式（对齐 CMP 全局 ActivityRepository.isPrivacyMode）
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const togglePrivacyMode = usePrivacyStore((state) => state.togglePrivacyMode);
  const isCompactMode = useAccountViewStore((state) => state.isCompactMode);
  const toggleCompactMode = useAccountViewStore((state) => state.toggleCompactMode);

  // 5. 正在刷新的账号 ID 集合与全局刷新状态
  const refreshingAccountIds = useAccountStore((state) => state.refreshingAccountIds);
  const isRefreshingAll = useAccountStore((state) => state.isRefreshingAll);
  const quotaRefreshStates = useAccountStore((state) => state.quotaRefreshStates);

  // 6. 已提交配置读取共享 store；排除列表内容未变时保持引用，避免重复查询候选账号。
  const configRevision = useModelStore((state) => state.config?.config_revision ?? null);
  const relayEnabled = useModelStore((state) => state.config?.account_pool_relay_config?.enabled ?? true);
  const relayStrategy = useModelStore((state) => state.config?.account_pool_relay_config?.strategy ?? DEFAULT_ACCOUNT_POOL_STRATEGY);
  const candidateMinPercent = useModelStore((state) => state.config?.account_pool_relay_config?.candidate_min_percent ?? DEFAULT_CANDIDATE_MIN_PERCENT);
  const rateLimitCooldownSeconds = useModelStore((state) => state.config?.account_pool_relay_config?.rate_limit_cooldown_seconds || DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS);
  const excludedAccountIds = useModelStore(useShallow((state) => state.config?.account_pool_relay_config?.excluded_account_ids ?? []));
  const relayConfig = useMemo<AccountPoolRelayConfig>(() => ({
    enabled: relayEnabled,
    strategy: relayStrategy as AccountPoolRelayStrategy,
    candidate_min_percent: candidateMinPercent,
    rate_limit_cooldown_seconds: rateLimitCooldownSeconds,
    excluded_account_ids: excludedAccountIds,
  }), [relayEnabled, relayStrategy, candidateMinPercent, rateLimitCooldownSeconds, excludedAccountIds]);
  const excludedAccountSet = useMemo(() => new Set(excludedAccountIds), [excludedAccountIds]);

  const relaySavePending = useRef(false);
  const [relaySaving, setRelaySaving] = useState(false);

  // 7. 配额自动刷新设置 (真实持久化状态)
  const quotaAutoRefreshEnabled = useModelStore((state) => state.config?.quota_auto_refresh_enabled ?? true);
  const quotaActiveIntervalSeconds = useModelStore((state) => state.config?.quota_active_interval_seconds ?? 60);
  const quotaBackgroundIntervalSeconds = useModelStore((state) => state.config?.quota_background_interval_seconds ?? 1800);

  useEffect(() => {
    // Only reads backend scheduling state; never starts an upstream quota fetch.
    void useAccountStore.getState().fetchQuotaRefreshStates();
  }, [accounts, quotaAutoRefreshEnabled, quotaActiveIntervalSeconds, quotaBackgroundIntervalSeconds]);

  // 8. 宿主状态与在途会话（真实运行态）
  const hosts = useOverviewStore((state) => state.hosts);
  const refreshSwitchHosts = React.useCallback(() => useOverviewStore.getState().fetchHosts(true), []);
  const [activeSessions, setActiveSessions] = useState<any[]>([]);
  const [hostActiveEmails, setHostActiveEmails] = useState<Record<string, string>>({});
  const resolvedHostEmails = useMemo(() => resolveAccountHostEmails(hostActiveEmails, hosts), [hostActiveEmails, hosts]);
  const hostEmailSnapshotVersion = useRef(0);
  const refreshHostActiveEmails = useCallback(async () => {
    const version = ++hostEmailSnapshotVersion.current;
    const emails = await StudioApi.getHostActiveEmails();
    if (version === hostEmailSnapshotVersion.current) setHostActiveEmails(emails);
  }, []);

  // 9. 弹窗状态
  const [showAddModal, setShowAddModal] = useState(false);
  const [exportMode, setExportMode] = useState<'copy' | 'file' | null>(null);
  const [showWakeModal, setShowWakeModal] = useState(false);
  const [wakeAccountId, setWakeAccountId] = useState<string | null>(null);
  const [showSwitchModal, setShowSwitchModal] = useState(false);
  const [accountToSwitch, setAccountToSwitch] = useState<AccountInfo | null>(null);

  const [showAnomalyModal, setShowAnomalyModal] = useState(false);
  const [accountForAnomaly, setAccountForAnomaly] = useState<AccountInfo | null>(null);
  const [showTagsModal, setShowTagsModal] = useState(false);
  const [accountForTags, setAccountForTags] = useState<AccountInfo | null>(null);
  const [showManageTagsModal, setShowManageTagsModal] = useState(false);
  const [showProxyModal, setShowProxyModal] = useState(false);
  const [accountForProxy, setAccountForProxy] = useState<AccountInfo | null>(null);
  const [showQuotaRefreshModal, setShowQuotaRefreshModal] = useState(false);
  const [showRelayConfigModal, setShowRelayConfigModal] = useState(false);
  const [showClaudeScreeningModal, setShowClaudeScreeningModal] = useState(false);
  const [claudeScreeningAccountId, setClaudeScreeningAccountId] = useState<string | null>(null);
  const [claudeScreeningProgress, setClaudeScreeningProgress] = useState<ClaudeScreeningProgress | null>(null);
  const [accountWakeProgress, setAccountWakeProgress] = useState<BackendWakeProgress | null>(null);
  const [switchingAccountId, setSwitchingAccountId] = useState<string | null>(null);
  const [switchFeedbackByAccountId, setSwitchFeedbackByAccountId] = useState<
    Record<string, AccountOperationFeedback>
  >({});
  const feedbackTimersRef = useRef<Map<string, ReturnType<typeof setTimeout>>>(new Map());

  useEffect(() => {
    return () => {
      feedbackTimersRef.current.forEach((timer) => window.clearTimeout(timer));
      feedbackTimersRef.current.clear();
    };
  }, []);
  const [relayPreviewGroup, setRelayPreviewGroup] = useState<SchedulingGroup>(modelTabFamilyKey(modelTab));
  const [relayPreview, setRelayPreview] = useState<{ group: SchedulingGroup; revision: number | null; accounts: AccountInfo[] } | null>(null);
  const topRelayAccounts = relayPreview?.group === relayPreviewGroup && relayPreview.revision === configRevision ? relayPreview.accounts : [];
  const [activeRelayAssignments, setActiveRelayAssignments] = useState<any[]>([]);
  const switchFeedbackSequence = useRef(0);

  const refreshServingState = React.useCallback(async () => {
    try {
      const assignments = await StudioApi.getActiveRelayAssignments();
      setActiveRelayAssignments(assignments || []);
    } catch (err) {
      console.warn('[AccountsScreen] refreshServingState error:', err);
    }
  }, []);

  // 配置由 App 全局初始化和订阅；本页同步宿主及原始在途会话。
  useEffect(() => {
    let disposed = false;
    let receivedSessionEvent = false;
    refreshServingState();
    const unlistenServing = StudioEvents.onAccountPoolServingChanged(() => {
      refreshServingState();
    });

    const refreshHostsAndSessions = async () => {
      if (disposed) return;
      void useOverviewStore.getState().fetchHosts();
      const data = await StudioApi.getOverviewData().catch(() => null);
      if (!disposed && !receivedSessionEvent && Array.isArray(data?.topology_sessions)) {
        setActiveSessions(data.topology_sessions);
      }
      if (!disposed) await refreshHostActiveEmails().catch(() => {});
    };

    StudioApi.syncHostAccounts()
      .then(() => refreshHostsAndSessions())
      .catch(() => refreshHostsAndSessions());

    // 实时监听活跃会话事件更新（加入结构性状态比对，阻断流式期间高频 token 广播引发的无意义全屏重渲染）
    const unlistenSessions = StudioEvents.onActiveSessions((sessions: any) => {
      if (!Array.isArray(sessions) || disposed) return;
      receivedSessionEvent = true;
      setActiveSessions((prev) => {
        if (prev.length !== sessions.length) return sessions;
        let isSame = true;
        for (let i = 0; i < sessions.length; i++) {
          const a = prev[i];
          const b = sessions[i];
          if (!a || !b) {
            isSame = false;
            break;
          }
          if (accountSessionSignature(a) !== accountSessionSignature(b)) {
            isSame = false;
            break;
          }
        }
        return isSame ? prev : sessions;
      });
    });
    const unlistenHosts = StudioEvents.onHostStatusChanged(() => {
      void useOverviewStore.getState().fetchHosts();
      void refreshHostActiveEmails().catch(() => {});
    });
    const unlistenActiveEmails = StudioEvents.onHostActiveEmailsChanged((emails) => {
      if (disposed) return;
      ++hostEmailSnapshotVersion.current;
      setHostActiveEmails(emails);
    });

    const unlistenScreening = StudioEvents.onClaudeScreeningProgress((p: ClaudeScreeningProgress) => {
      if (p) setClaudeScreeningProgress(p);
    });
    const unlistenWake = StudioEvents.onAccountWakeProgress((p) => {
      if (p) setAccountWakeProgress(p);
    });
    // 挂载时拉取一次当前筛查状态
    StudioApi.getClaudeScreeningProgress().then((p) => {
      if (p) setClaudeScreeningProgress(p);
    }).catch(() => {});
    StudioApi.getAccountWakeProgress().then((p) => {
      if (p) setAccountWakeProgress(p);
    }).catch(() => {});

    return () => {
      disposed = true;
      ++hostEmailSnapshotVersion.current;
      if (typeof unlistenServing === 'function') unlistenServing();
      if (typeof unlistenSessions === 'function') unlistenSessions();
      if (typeof unlistenHosts === 'function') unlistenHosts();
      if (typeof unlistenActiveEmails === 'function') unlistenActiveEmails();
      if (typeof unlistenScreening === 'function') unlistenScreening();
      if (typeof unlistenWake === 'function') unlistenWake();
    };
  }, []);

  // ── 统计计算 ──
  const claudeEligibleAccounts = useMemo(
    () => accounts.filter((acc) => isClaudeEligibleAccount(acc, quotas[acc.id])),
    [accounts, quotas]
  );
  const claudeCount = claudeEligibleAccounts.length;
  const geminiCount = accounts.length;
  const poolAccountCount = relayCandidateSelectionState(
    accounts, quotas, new Set(relayConfig.excluded_account_ids)
  ).selectedCount;

  const relayHostAccountIDs = useMemo(() => {
    const emailSet = new Set(
      Object.values(resolvedHostEmails)
        .map((email) => String(email || '').trim().toLowerCase())
        .filter(Boolean)
    );
    const ids = new Set(
      accounts
        .filter((acc) => emailSet.has(String(acc.profile?.email || '').trim().toLowerCase()))
        .map((acc) => acc.id)
    );
    if (ids.size > 0) return ids;
    return new Set(
      accounts
        .filter((acc) => acc.is_active && acc.status !== 'ERROR' && acc.status !== 'EXPIRED')
        .map((acc) => acc.id)
    );
  }, [accounts, resolvedHostEmails]);

  const relayDisableReason = useMemo(
    () => resolveRelayPoolDisableReason(accounts, quotas, excludedAccountSet, relayHostAccountIDs),
    [accounts, quotas, excludedAccountSet, relayHostAccountIDs]
  );

  const targetScopeAccounts = useMemo(
    () => (modelTab === 'CLAUDE' ? claudeEligibleAccounts : accounts),
    [modelTab, claudeEligibleAccounts, accounts]
  );

  // 订阅层级分布：按当前模型族标签页统计
  const tierCounts = useMemo(() => {
    const counts: Record<TierGroup, number> = {
      ULTRA: 0,
      PRO: 0,
      FREE: 0,
      UNAVAILABLE: 0,
      UNKNOWN: 0,
    };
    for (const account of targetScopeAccounts) {
      counts[resolveTierGroup(quotas[account.id], account.status)] += 1;
    }
    return counts;
  }, [targetScopeAccounts, quotas]);

  const tierFilterOptions = useMemo<TierFilterOption[]>(() => {
    const options: TierFilterOption[] = [
      { value: 'ALL', label: t('accountsTierFilterAll'), count: targetScopeAccounts.length },
    ];
    // 数量为 0 的分类不展示，避免表头堆一排无意义的 0。
    const groups: Array<[TierGroup, string]> = [
      ['ULTRA', t('accountsTierGroupUltra')],
      ['PRO', t('accountsTierGroupPro')],
      ['FREE', t('accountsTierGroupFree')],
      ['UNAVAILABLE', t('accountsTierGroupUnavailable')],
      ['UNKNOWN', t('accountsTierGroupUnknown')],
    ];
    for (const [group, label] of groups) {
      if (tierCounts[group] > 0) {
        options.push({ value: group, label, count: tierCounts[group] });
      }
    }
    return options;
  }, [t, targetScopeAccounts.length, tierCounts]);

  // 当前筛选的分类归零时（如切到 Claude 标签页）自动回到全部，避免停在空列表。
  useEffect(() => {
    if (tierFilter !== 'ALL' && tierCounts[tierFilter] === 0) setTierFilter('ALL');
  }, [tierFilter, tierCounts]);

  // 当账号池中没有 Claude 账号时，自动回到 Gemini 模型族，对齐老逻辑
  useEffect(() => {
    if (claudeCount === 0 && modelTab !== 'GEMINI') {
      setModelTab('GEMINI');
    }
  }, [claudeCount, modelTab]);

  // 切换模型族 Tab 并联动默认排序（对齐老逻辑）
  const handleSelectModelTab = useCallback(
    (tab: AccountModelTab) => {
      if (modelTab === tab) return;
      setModelTab(tab);
      if (tab === 'CLAUDE' && sortMode === 'DEFAULT') {
        setSortMode('CLAUDE_PRIORITY');
        setSortDirection(SORT_MODE_DEFAULT_DIRECTION.CLAUDE_PRIORITY);
      } else if (tab === 'GEMINI' && sortMode === 'CLAUDE_PRIORITY') {
        setSortMode('DEFAULT');
        setSortDirection(SORT_MODE_DEFAULT_DIRECTION.DEFAULT);
      }
    },
    [modelTab, sortMode]
  );

  const dashboardHostAccount = useMemo(
    () => accounts.find((account) => account.is_active) ?? accounts[0] ?? null,
    [accounts]
  );

  useEffect(() => {
    setRelayPreviewGroup(modelTabFamilyKey(modelTab));
  }, [modelTab]);

  useEffect(() => {
    if (!relayConfig.enabled || !dashboardHostAccount || configRevision === null) {
      setRelayPreview(null);
      return;
    }
    let cancelled = false;
    setRelayPreview(null);
    StudioApi.getTopRelayBackupAccounts(
      dashboardHostAccount.id,
      relayPreviewGroup
    )
      .then((accounts) => {
        if (!cancelled) setRelayPreview({ group: relayPreviewGroup, revision: configRevision, accounts });
      })
      .catch(() => {
        if (!cancelled) setRelayPreview(null);
      });
    return () => {
      cancelled = true;
    };
  }, [
    accounts,
    dashboardHostAccount?.id,
    relayPreviewGroup,
    configRevision,
    quotas,
    relayConfig.enabled,
    relayConfig.strategy,
    relayConfig.candidate_min_percent,
    relayConfig.excluded_account_ids,
  ]);

  // 所有可用标签与计数（合并全局自定义标签库与账号已绑定标签）
  const { allAvailableTags, tagCounts } = useMemo(() => {
    const counts: Record<string, number> = {};
    const set = new Set<string>();
    (customTags || []).forEach((tag) => {
      const trimmed = tag.trim();
      if (trimmed) {
        set.add(trimmed);
        counts[trimmed] = counts[trimmed] || 0;
      }
    });
    accounts.forEach((acc) => {
      (acc.tags || []).forEach((tag) => {
        const trimmed = tag.trim();
        if (trimmed) {
          set.add(trimmed);
          counts[trimmed] = (counts[trimmed] || 0) + 1;
        }
      });
    });
    return { allAvailableTags: Array.from(set).sort(), tagCounts: counts };
  }, [accounts, customTags]);

  // 保留的绑定只有匹配来源主号、服务账号、调度组与请求策略的在途请求才能激活。
  const targetFamily = modelTabFamilyKey(modelTab);

  const accountActivity = useMemo(
    () => collectAccountModelActivity(accounts, activeSessions),
    [accounts, activeSessions]
  );
  const activeTabRelays = useMemo(
    () => collectActiveAccountRelays(accounts, activeRelayAssignments, accountActivity).filter((assignment) =>
      modelTab === 'GEMINI' ? runtimeSchedulingGroup(assignment) !== 'claude' : runtimeSchedulingGroup(assignment) === 'claude'),
    [accounts, activeRelayAssignments, accountActivity, modelTab]
  );

  const relayByGroupByAccountId = useMemo(() => {
    if (activeTabRelays.length === 0) return EMPTY_RELAY_MAP;
    const emailById = new Map<string, string>();
    for (const account of accounts) {
      emailById.set(account.id, account.profile?.email || String(account.id));
    }
    const groups = ['gemini', 'gemini-argon', 'claude'] as const;
    const relaysByGroup = {
      gemini: activeTabRelays.filter((assignment) => runtimeSchedulingGroup(assignment) === 'gemini'),
      'gemini-argon': activeTabRelays.filter((assignment) => runtimeSchedulingGroup(assignment) === 'gemini-argon'),
      claude: activeTabRelays.filter((assignment) => runtimeSchedulingGroup(assignment) === 'claude'),
    };
    const involvedIds = new Set<string>();
    for (const assignment of activeTabRelays) {
      const sid = String(assignment.serving_account_id || assignment.servingAccountId || '');
      const hid = String(assignment.host_account_id || assignment.hostAccountId || '');
      if (sid) involvedIds.add(sid);
      if (hid) involvedIds.add(hid);
    }
    const map = new Map<string, NonNullable<AccountCardState['relayByGroup']>>();
    for (const acc of accounts) {
      if (!involvedIds.has(acc.id)) continue;
      const accEmail = (acc.profile?.email || '').trim().toLowerCase();
      const matchesHostEmail = (email: string) => Boolean(accEmail && accEmail === email);
      const isIdeActive = matchesHostEmail(resolvedHostEmails.ide);
      const isAppCliActive = [
        resolvedHostEmails.app,
        resolvedHostEmails.cli,
        resolvedHostEmails.vscode,
        resolvedHostEmails.app_cli,
      ].some(matchesHostEmail);
      const isHostAccount = isIdeActive || isAppCliActive;

      const relayByGroup: NonNullable<AccountCardState['relayByGroup']> = {};
      for (const group of groups) {
        const groupRelays = relaysByGroup[group];
        const targetRelay = isHostAccount
          ? groupRelays.find((assignment) => (assignment.host_account_id || assignment.hostAccountId) === acc.id)
          : undefined;
        const status: NonNullable<AccountCardState['relayByGroup']>[typeof group] = {
          isServing: groupRelays.some((assignment) => (assignment.serving_account_id || assignment.servingAccountId) === acc.id),
          servingStrategies: groupRelays
            .filter((assignment) => (assignment.serving_account_id || assignment.servingAccountId) === acc.id)
            .map((assignment) => assignment.routing_strategy as AccountPoolRelayStrategy),
        };
        if (targetRelay) {
          const servingId = String(targetRelay.serving_account_id || targetRelay.servingAccountId || '');
          const servingEmail = emailById.get(servingId) || servingId;
          const keys = relaySuspensionMessageKeys(
            String(targetRelay.suspended_reason || targetRelay.suspendedReason || ''),
            String(targetRelay.routing_strategy || '')
          );
          status.suspendedBadgeLabel = t(keys.label);
          status.suspendedTooltip = t(keys.tooltip, {
            threshold: relayConfig.candidate_min_percent,
            servingEmail: isPrivacyMode ? maskEmail(servingEmail) : servingEmail,
          });
        }
        relayByGroup[group] = status;
      }
      map.set(acc.id, relayByGroup);
    }
    return map;
  }, [activeTabRelays, accounts, resolvedHostEmails, relayConfig.candidate_min_percent, isPrivacyMode, t]);

  // 过滤与排序后的展示列表；边界时钟只负责使 memo 失效，评分使用重算时的当前时间。
  const displayAccounts = useMemo(() => {
    // 与卡片共用四宿主身份；全部清空时不能把默认主号重新当成运行中的宿主。
    const servingAccountIds = new Set<string>();
    for (const [id, activity] of accountActivity) {
      if (modelTab === 'GEMINI' ? activity.gemini || activity.argon : activity.claude) {
        servingAccountIds.add(id);
      }
    }

    return calculateDisplayAccounts(
      targetScopeAccounts,
      searchQuery,
      sortMode,
      sortDirection,
      quotas,
      selectedTag,
      modelTab,
      Math.floor(Date.now() / 1000),
      {
        activeHostEmails: Object.values(resolvedHostEmails),
        currentlyActiveAccountIds: servingAccountIds,
        candidateMinPercent: relayConfig.candidate_min_percent,
        pinActive: true,
        fallbackHostAccountId: dashboardHostAccount?.id,
      }
    );
  }, [
    targetScopeAccounts,
    searchQuery,
    sortMode,
    sortDirection,
    quotas,
    selectedTag,
    modelTab,
    availabilityNowSeconds,
    resolvedHostEmails,
    relayConfig.candidate_min_percent,
    accountActivity,
    dashboardHostAccount?.id,
  ]);

  // 层级筛选在排序结果之后叠加，不改变现有搜索/标签语义
  const visibleAccounts = useMemo(
    () => displayAccounts.filter((account) =>
      tierFilter === 'ALL' || resolveTierGroup(quotas[account.id], account.status) === tierFilter),
    [displayAccounts, tierFilter, quotas]
  );

  const orderResetKey = JSON.stringify([modelTab, searchQuery, selectedTag, tierFilter, sortMode, sortDirection]);
  const renderedAccounts = useCoalescedGridOrder(visibleAccounts, orderResetKey);
  const gridContainerRef = useFlipGridAnimation(renderedAccounts, {
    animate: true,
    skipPlacement: searchQuery.trim() !== '',
    durationMs: 380,
    resetKey: orderResetKey,
  });
  const transitionRef = useAccountsTransition({
    modelTab,
    isCompactMode,
    tierFilter,
  });

  // ── 真实操作函数 ──

  const beginSwitchFeedback = (accountId: string): number => {
    const id = ++switchFeedbackSequence.current;
    setSwitchFeedbackByAccountId((prev) => ({
      ...prev,
      [accountId]: { id, message: t('accountsSwitching'), kind: null },
    }));
    return id;
  };

  const finishSwitchFeedback = (
    accountId: string,
    id: number,
    message: string,
    kind: 'SUCCESS' | 'WARNING' | 'ERROR'
  ) => {
    setSwitchFeedbackByAccountId((prev) => {
      if (prev[accountId]?.id !== id) return prev;
      return { ...prev, [accountId]: { id, message, kind } };
    });
    const existing = feedbackTimersRef.current.get(accountId);
    if (existing) window.clearTimeout(existing);
    const timer = window.setTimeout(() => {
      feedbackTimersRef.current.delete(accountId);
      setSwitchFeedbackByAccountId((prev) => {
        if (prev[accountId]?.id !== id) return prev;
        const next = { ...prev };
        delete next[accountId];
        return next;
      });
    }, 2400);
    feedbackTimersRef.current.set(accountId, timer);
  };

  // 刷新所有账号配额
  const handleRefreshAllQuotas = async () => {
    if (useAccountStore.getState().isRefreshingAll) return;
    notify.info(t('accountsRefreshingTooltip' as never) || '正在刷新全部账号额度...');
    try {
      const results = Object.values(await useAccountStore.getState().refreshQuotas());
      const failures = results.filter((result) => !result.success);
      if (failures.length > 0) {
        const message = t('noticeQuotasRefreshSummary', {
          successCount: results.length - failures.length,
          failedCount: failures.length,
        });
        const details = failures.map((result) =>
          `${isPrivacyMode ? maskEmail(result.email) : result.email || result.accountId}: ${result.message || t('commonError')}`
        ).join('\n');
        notify[failures.length === results.length ? 'error' : 'warning'](`${message}\n${details}`);
      } else if (results.length > 0) {
        notify.success(t('noticeQuotasUpdatedAll'));
      } else {
        notify.info(t('noticeQuotasRefreshEmpty'));
      }
    } catch (err: any) {
      notify.error(t('noticeQuotasUpdateFailedAll', { error: err?.message || t('commonError') }));
    }
  };

  // 单号立即刷新
  const handleRefreshSingleAccount = async (accountId: string) => {
    const state = useAccountStore.getState();
    if (state.refreshingAccountIds.has(accountId) || state.isRefreshingAll) return;
    try {
      const result = await state.refreshAccountQuota(accountId);
      if (!result.success) {
        notify.error(t('noticeQuotaRefreshFailedSingle', { error: result.message || t('commonError') }));
        return;
      }
      notify.success(t('noticeQuotaRefreshedSingle'));
    } catch (err: any) {
      notify.error(t('noticeQuotaRefreshFailedSingle', { error: err?.message || t('commonError') }));
    }
  };

  // 删除账号
  const handleDeleteAccount = (acc: AccountInfo) => {
    const rawEmail = acc.profile?.email || acc.id;
    const email = isPrivacyMode ? maskEmail(rawEmail) : rawEmail;
    const template =
      t('accountsDeleteConfirmMsg') ||
      (language === 'en-US'
        ? 'Are you sure you want to remove $email?\n\nIt will no longer participate in scheduling, and quota monitoring will stop.'
        : '确定移除账号 $email 吗？\n\n移除后该账号将不再参与调度，同时停止配额刷新与监控。');
    const parts = template.split('$email');

    notify.confirm({
      title: t('accountsDeleteConfirmTitle' as never) || '删除账号',
      message: (
        <>
          {parts[0]}
          <span
            className="font-medium select-all"
            style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
          >
            {email}
          </span>
          {parts[1] ?? ''}
        </>
      ),
      isDestructive: true,
      onConfirm: async () => {
        try {
          await StudioApi.deleteAccount(acc.id);
          onRefresh();
          notify.success(t('noticeAccountRemoved' as never) || '账号凭据与本地快照已成功删除。');
        } catch (err: any) {
          notify.error(err?.message || t('commonError' as never) || '无法删除账号。');
        }
      },
    });
  };

  // 切换置顶
  const handleTogglePin = async (accountId: string) => {
    try {
      await StudioApi.togglePinAccount(accountId);
      onRefresh();
      notify.success(t('noticePinUpdated' as never) || '账号置顶状态已更新');
    } catch (err: any) {
      notify.error(err?.message || t('commonError' as never) || '置顶操作失败');
    }
  };

  // 一键清理失效账号
  const handleCleanInvalidAccounts = async () => {
    try {
      const removed = await StudioApi.cleanInvalidAccounts();
      if (removed > 0) {
        notify.success(`${t('noticeCleanAccountsSuccess' as never) || '已成功清理失效账号'}: ${removed}`);
      } else {
        notify.info(t('noticeCleanAccountsNone' as never) || '没有需要清理的失效账号');
      }
      onRefresh();
    } catch (err: any) {
      notify.error(err?.message || t('noticeCleanAccountsFailed' as never) || '清理失效账号失败');
    }
  };

  const saveRelayConfig = async (
    next: AccountPoolRelayConfig,
    expectedRevision: number,
    successMessage = t('accountsRelayConfigSaved'),
  ): Promise<boolean> => {
    // 同页整份 relay 草稿只允许一个写入，防止快速操作用旧快照覆盖前一次保存。
    if (relaySavePending.current) return false;
    relaySavePending.current = true;
    setRelaySaving(true);
    try {
      await StudioApi.setRelayConfig(next, expectedRevision);
      await useModelStore.getState().fetchConfig();
      notify.success(successMessage);
      // 保存已经提交；刷新失败不能变成保存失败，也不应阻止弹窗关闭。
      void refreshServingState().catch((error) => {
        console.warn('[AccountsScreen] relay saved, refresh failed:', error);
      });
      return true;
    } finally {
      relaySavePending.current = false;
      setRelaySaving(false);
    }
  };

  const refreshRelayConfig = async () => {
    const config = await StudioApi.getConfig();
    useModelStore.getState().applyConfig(config);
    const latest = useModelStore.getState().config;
    if (!latest?.account_pool_relay_config || latest.config_revision == null) {
      throw new Error(t('accountsRelayConfigUnavailable'));
    }
    return { config: latest.account_pool_relay_config as AccountPoolRelayConfig, revision: latest.config_revision };
  };

  const handleQuickRelaySave = (next: AccountPoolRelayConfig, successMessage?: string) =>
    runConfigSave(
      () => {
        if (configRevision === null) throw new Error(t('accountsRelayConfigUnavailable'));
        return saveRelayConfig(next, configRevision, successMessage);
      },
      () => {},
      (error) => notify.error(t('accountsRelayConfigSaveFailed', { error: configSaveErrorMessage(error) })),
    );

  const handleSelectStrategy = (strategy: AccountPoolRelayStrategy) =>
    handleQuickRelaySave(
      { ...relayConfig, enabled: relayDisableReason !== null ? false : relayConfig.enabled, strategy },
      `${t('accountsPoolStrategyLabel' as never) || '调度策略已切换'}: ${accountPoolStrategyLabel(strategy, t, language)}`,
    );

  const handleToggleRelayEnabled = (enabled: boolean) => {
    if (enabled && relayDisableReason !== null) return Promise.resolve(false);
    return handleQuickRelaySave({ ...relayConfig, enabled });
  };

  const handleUpdateCandidateMinPercent = (percent: number) =>
    handleQuickRelaySave(
      { ...relayConfig, enabled: relayDisableReason !== null ? false : relayConfig.enabled, candidate_min_percent: percent },
      `${t('accountsPoolThreshold' as never) || '换号阈值已更新为'} ${percent}%`,
    );

  const exportAccountCount = accounts.filter((account) => account.has_refresh_token === true).length;
  const handleAccountExport = async (format: AccountExportFormat): Promise<boolean> => {
    if (!exportMode) return false;
    try {
      if (exportMode === 'file') {
        const title = format === 'cpa' && exportAccountCount > 1
          ? t('accountsExportDirectoryDialogTitle')
          : t('accountsExportDialogTitle');
        const path = await StudioApi.exportAccountsToFile(format, title);
        if (!path) return false;
        notify.success(t('accountsExportSuccessNotice', { filename: path }));
        return true;
      }
      const content = await StudioApi.exportAccountsForFormat(format);
      return await copyTextToClipboard(content, t('accountsExportCopiedNotice', { count: exportAccountCount }));
    } catch (error) {
      const key = exportMode === 'file' ? 'accountsExportFailedNotice' : 'accountsExportCopyFailedNotice';
      notify.error(t(key, { error: configSaveErrorMessage(error) }));
      return false;
    }
  };

  const unimportedHostEmail = useMemo(() => {
    const activeEmails = Object.values(resolvedHostEmails).filter(Boolean);

    const accountEmails = new Set(
      accounts.map((a) => (a.profile?.email || '').trim().toLowerCase()).filter(Boolean)
    );

    for (const email of activeEmails) {
      if (!accountEmails.has(email)) {
        return email;
      }
    }
    return null;
  }, [resolvedHostEmails, accounts]);

  const handlersRef = useRef<AccountCardHandlers>({} as AccountCardHandlers);
  handlersRef.current = {
    onSetActive: (acc) => {
      setAccountToSwitch(acc);
      setShowSwitchModal(true);
    },
    onRefresh: handleRefreshSingleAccount,
    onCopyToken: async (acc) => {
      try {
        const token = await StudioApi.getAccountToken(acc.id);
        await copyTextToClipboard(token, t('accountsExportCopiedNotice', { count: 1 }));
      } catch (error) {
        notify.error(t('accountsExportCopyFailedNotice', { error: configSaveErrorMessage(error) }));
      }
    },
    onDelete: handleDeleteAccount,
    onTogglePin: handleTogglePin,
    onCopyEmail: (acc) => {
      const email = acc.profile?.email || acc.id;
      copyTextToClipboard(email, '已复制邮箱地址');
    },
    onConfigureProxy: (acc) => {
      setAccountForProxy(acc);
      setShowProxyModal(true);
    },
    onWake: (accountId) => {
      setWakeAccountId(accountId);
      setShowWakeModal(true);
    },
    onManageTags: (acc) => {
      setAccountForTags(acc);
      setShowTagsModal(true);
    },
    onScreenClaude: (accountId) => {
      setClaudeScreeningAccountId(accountId);
      setShowClaudeScreeningModal(true);
    },
    onNavigateToSession: (sessionId) => onNavigateToSession?.(sessionId),
    onDebugAPI: (acc) => setDebugAccount({ id: acc.id, email: acc.profile?.email || acc.id }),
    onOpenAnomaly: (acc) => {
      setAccountForAnomaly(acc);
      setShowAnomalyModal(true);
    },
  };

  const stableHandlers = useMemo<AccountCardHandlers>(() => ({
    onSetActive: (acc) => handlersRef.current.onSetActive(acc),
    onRefresh: (id) => handlersRef.current.onRefresh(id),
    onCopyToken: (acc) => handlersRef.current.onCopyToken(acc),
    onDelete: (acc) => handlersRef.current.onDelete(acc),
    onTogglePin: (id) => handlersRef.current.onTogglePin(id),
    onCopyEmail: (acc) => handlersRef.current.onCopyEmail(acc),
    onConfigureProxy: (acc) => handlersRef.current.onConfigureProxy(acc),
    onWake: (id) => handlersRef.current.onWake(id),
    onManageTags: (acc) => handlersRef.current.onManageTags(acc),
    onScreenClaude: (id) => handlersRef.current.onScreenClaude(id),
    onNavigateToSession: (sid) => handlersRef.current.onNavigateToSession(sid),
    onDebugAPI: (acc) => handlersRef.current.onDebugAPI(acc),
    onOpenAnomaly: (acc) => handlersRef.current.onOpenAnomaly(acc),
  }), []);
  const hasNavigateToSession = Boolean(onNavigateToSession);

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent select-none">
      {/* 顶部吸顶区域（Header + 一体化 TopBar）：绝对固定在顶部，支持拖拽与双击最大化，滚动时纹丝不动 */}
      <div className="shrink-0 px-8 pt-5 pb-2 space-y-3 z-20">
        {/* 1. 顶部 Header 行（1:1 对齐 CMP PageHeader，支持窗口拖动与双击最大化） */}
        <div
          className="flex flex-wrap items-center justify-between gap-3 app-region-drag cursor-default"
          data-app-region="drag"
          style={dragRegionStyle}
        >
          <div className="flex min-w-0 items-center gap-3">
            <h1
              className="shrink-0 text-2xl font-bold tracking-tight"
              style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
            >
              {s.navAccounts || '账号'}
            </h1>

            {/* 订阅层级筛选条（点击只看该层级，再点回到全部） */}
            <div className="min-w-0" style={noDragStyle}>
              <TierFilterChips
                options={tierFilterOptions}
                value={tierFilter}
                onChange={setTierFilter}
              />
            </div>
          </div>
        </div>


        {/* 2. 一体化合并顶栏卡片 (搜索 + 排序 + 调度池合并为单一卡片整体，1:1 对齐 CMP) */}
        <AccountsTopBar
          searchQuery={searchQuery}
          onSearchQueryChange={setSearchQuery}
          sortMode={sortMode}
          onSortModeChange={(mode) => {
            setSortMode(mode);
            setSortDirection(SORT_MODE_DEFAULT_DIRECTION[mode]);
          }}
          direction={sortDirection}
          onDirectionChange={setSortDirection}
          modelTab={modelTab}
          onAddAccountClick={() => setShowAddModal(true)}
          isRefreshingQuotas={isRefreshingAll}
          onRefreshAllQuotas={handleRefreshAllQuotas}
          quotaAutoRefreshEnabled={quotaAutoRefreshEnabled}
          quotaActiveIntervalSeconds={quotaActiveIntervalSeconds}
          quotaBackgroundIntervalSeconds={quotaBackgroundIntervalSeconds}
          onOpenQuotaRefreshConfigDialog={() => setShowQuotaRefreshModal(true)}
          isPrivacyMode={isPrivacyMode}
          onTogglePrivacyMode={togglePrivacyMode}
          isCompactMode={isCompactMode}
          onToggleCompactMode={toggleCompactMode}
          accounts={targetScopeAccounts}
          allAvailableTags={allAvailableTags}
          tagCounts={tagCounts}
          selectedTag={selectedTag}
          onSelectTag={setSelectedTag}
          onManageTags={() => setShowManageTagsModal(true)}
          onOpenWakeDialog={() => {
            setWakeAccountId(null);
            setShowWakeModal(true);
          }}
          isWakeRunning={accountWakeProgress?.is_running ?? false}
          wakeFinishedCount={accountWakeProgress?.finished_count ?? 0}
          wakeTotalCount={accountWakeProgress?.total_count ?? 0}
          onOpenClaudeScreening={() => {
            setClaudeScreeningAccountId(null);
            setShowClaudeScreeningModal(true);
          }}
          isClaudeScreeningRunning={claudeScreeningProgress?.is_running ?? false}
          claudeScreeningFinishedCount={claudeScreeningProgress?.finished_count ?? 0}
          claudeScreeningTotalCount={claudeScreeningProgress?.total_count ?? 0}
          exportAccountCount={exportAccountCount}
          onCopyAllAccounts={() => setExportMode('copy')}
          onExportAccountsToFile={() => setExportMode('file')}
          onCleanInvalidAccounts={handleCleanInvalidAccounts}
          isDark={isDark}
          poolRelayContent={
            <fieldset disabled={relaySaving || showRelayConfigModal} aria-busy={relaySaving} className="m-0 min-w-0 border-0 p-0">
              <AccountPoolDashboard
                totalAccountCount={accounts.length}
                poolAccountCount={poolAccountCount}
                relayDisableReason={relayDisableReason}
                relayConfig={relayConfig}
                onToggleEnabled={handleToggleRelayEnabled}
                onSelectStrategy={handleSelectStrategy}
                onUpdateCandidateMinPercent={handleUpdateCandidateMinPercent}
                onOpenSettings={() => {
                  if (!relaySavePending.current) setShowRelayConfigModal(true);
                }}
                modelTab={modelTab}
                onSelectModelTab={handleSelectModelTab}
                geminiCount={geminiCount}
                claudeCount={claudeCount}
                accounts={targetScopeAccounts}
                quotas={quotas}
                isDark={isDark}
              />
            </fieldset>
          }
        />
      </div>

      {/* 3. 独立内部滚动区域 (只滚动卡片列表，下滑时卡片穿入吸顶栏下方) */}
      <div className="flex-1 overflow-y-auto px-8 pb-8 pt-2 min-h-0">
        <div ref={transitionRef} className="w-full min-h-full">
        {unimportedHostEmail && (
          <div
            className="mb-3 flex items-center gap-2 rounded-lg border px-3.5 py-2 text-xs font-medium"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, transparent)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 25%, transparent)',
              color: 'var(--studio-text-primary, #0F172A)',
            }}
          >
            <RefreshCw size={14} className="animate-spin shrink-0 text-[var(--md-sys-color-primary,#0284C7)]" />
            <span>{t('accountsHostUnimportedNotice', { email: unimportedHostEmail })}</span>
          </div>
        )}
        {visibleAccounts.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-20 text-slate-400">
            <p className="text-sm">
              {tierFilter === 'ALL' ? '没有匹配的账号' : t('accountsTierFilteredEmpty')}
            </p>
            <button
              type="button"
              onClick={() => {
                setSearchQuery('');
                setSelectedTag(null);
                setTierFilter('ALL');

              }}
              className="mt-3 text-xs text-[var(--studio-text-accent)] underline cursor-pointer"
            >
              {t('accountsTierClearFilters')}
            </button>
          </div>
        ) : (
          <div
            ref={gridContainerRef}
            className={
              isCompactMode
                ? "grid grid-cols-1 min-[540px]:grid-cols-2 min-[880px]:grid-cols-3 min-[1240px]:grid-cols-4 min-[1600px]:grid-cols-5 gap-3 pb-12"
                : "grid grid-cols-1 min-[640px]:grid-cols-2 min-[1000px]:grid-cols-3 min-[1480px]:grid-cols-4 gap-4 pb-12"
            }
          >
          {renderedAccounts.map((acc) => {
            const snap = quotas[acc.id] || null;
            const isSingleRefreshing = quotaRefreshStates[acc.id]?.isRefreshing ?? refreshingAccountIds.has(acc.id);
            const accEmail = (acc.profile?.email || '').trim().toLowerCase();
            const matchesHostEmail = (email: string) => Boolean(accEmail && accEmail === email);
            const isIdeActive = matchesHostEmail(resolvedHostEmails.ide);
            const isAppActive = matchesHostEmail(resolvedHostEmails.app);
            const isAppCliActive = [resolvedHostEmails.app, resolvedHostEmails.cli, resolvedHostEmails.vscode, resolvedHostEmails.app_cli]
              .some(matchesHostEmail);

            const activity = accountActivity.get(acc.id);
            const isGeminiActive = activity?.gemini ?? false;
            const isArgonActive = activity?.argon ?? false;
            const isClaudeActive = activity?.claude ?? false;
            const isActivelyServing = modelTab === 'GEMINI' ? isGeminiActive || isArgonActive : isClaudeActive;
            const servingModelFamily = modelTab === 'GEMINI' && isArgonActive && !isGeminiActive ? 'gemini-argon' : targetFamily;
            const isInPool = isAccountPoolMember(acc, snap ?? undefined, excludedAccountSet);
            const quotaRefreshFailed = quotaRefreshFailures[acc.id] !== undefined &&
              (!snap || snap.fetchedAt <= quotaRefreshFailures[acc.id]);

            return (
              <AccountCardItem
                key={acc.id}
                acc={acc}
                snap={snap}
                isSingleRefreshing={isSingleRefreshing}
                quotaRefreshState={quotaRefreshStates[acc.id]}
                quotaRefreshFailed={quotaRefreshFailed}
                availabilityNowSeconds={availabilityNowSeconds}
                isPrivacyMode={isPrivacyMode}
                isIdeActive={isIdeActive}
                isAppCliActive={isAppCliActive}
                isAppActive={isAppActive}
                isSwitching={switchingAccountId === acc.id}
                switchFeedback={switchFeedbackByAccountId[acc.id] ?? null}
                relayByGroup={relayByGroupByAccountId.get(acc.id) ?? EMPTY_RELAY_BY_GROUP}
                rawAccountSessions={activity?.sessions ?? EMPTY_SESSIONS}
                isInPool={isInPool}
                isActivelyServing={isActivelyServing}
                servingModelFamily={servingModelFamily}
                isGeminiActive={isGeminiActive}
                isArgonActive={isArgonActive}
                isClaudeActive={isClaudeActive}
                isDebugMode={isDebugMode}
                modelTab={modelTab}
                isDark={isDark}
                isCompactMode={isCompactMode}
                hasNavigateToSession={hasNavigateToSession}
                handlers={stableHandlers}
                s={s}
              />
            );
          })}
        </div>
      )}
        </div>
      </div>

      {/* ── 5. 全量 8 大 Dialog 挂载（Suspense 懒加载包装，按需挂载） ── */}
      <React.Suspense fallback={null}>
        {exportMode && (
          <AccountExportDialog
            mode={exportMode}
            accountCount={exportAccountCount}
            onConfirm={handleAccountExport}
            onDismiss={() => setExportMode(null)}
          />
        )}
        {/* 添加账号弹窗 */}
        {showAddModal && (
          <AddAccountModal
            isOpen={showAddModal}
            onClose={() => setShowAddModal(false)}
            onSuccess={() => {
              setShowAddModal(false);
              onRefresh();
            }}
          />
        )}


      {/* 账号切换前确认需要重启的宿主 */}
      {showSwitchModal && accountToSwitch && (() => {

        return (
          <AccountSwitchDialog
            targetAccount={accountToSwitch}
            tier={resolveAccountTier(quotas[accountToSwitch.id])}
            hosts={hosts}
            onRefreshHosts={refreshSwitchHosts}
            isPrivacyMode={isPrivacyMode}
            isSwitching={false}
            isDark={isDark}
            onConfirm={async (payload) => {
              const acc = accountToSwitch;
              if (!acc || switchingAccountId !== null) return;

              const switchedAccountId = acc.id;
              const feedbackId = beginSwitchFeedback(switchedAccountId);
              setSwitchingAccountId(switchedAccountId);
              setShowSwitchModal(false);
              setAccountToSwitch(null);
              notify.info(
                t('accountsSwitchStarted', { email: isPrivacyMode ? maskEmail(acc.profile?.email || '') : acc.profile?.email || acc.id })
              );
              try {
                const report = await StudioApi.switchAccount({
                  targetAccountId: acc.id,
                  applyToIde: payload.applyToIde,
                  applyToAppCli: payload.applyToAppCli,
                  restartIde: payload.restartIde,
                  restartApp: payload.restartApp,
                  restartVsCode: payload.restartVsCode,
                });

                const hasFailedTarget = Object.values(report?.targets ?? {}).some((target) => target.status === 'FAILED');
                const switched = report?.primaryAccountUpdated && report.overallStatus !== 'ERROR';
                const kind = switched ? (hasFailedTarget ? 'WARNING' : 'SUCCESS') : 'ERROR';
                const summary = switched
                  ? t(hasFailedTarget ? 'noticeSwitchPartial' : 'accountsHostSwitchSuccess')
                  : t(report?.overallStatus === 'WARNING' ? 'accountsSwitchPrimaryNotUpdated' : 'accountsHostSwitchFailed');

                if (kind === 'SUCCESS') notify.success(summary);
                else if (kind === 'WARNING') notify.warning(summary);
                else notify.error(summary);
                finishSwitchFeedback(switchedAccountId, feedbackId, summary, kind);

                await StudioApi.syncHostAccounts().catch(() => []);
                await Promise.all([
                  useOverviewStore.getState().fetchHosts(),
                  refreshHostActiveEmails().catch(() => {}),
                  refreshServingState(),
                ]);
                if (
                  report &&
                  (report.ide.status === 'CONFIRMED' ||
                    report.ide.status === 'PENDING_RESTART' ||
                    report.appCli.status === 'CONFIRMED' ||
                    report.appCli.status === 'PENDING_RESTART')
                ) {
                  await StudioApi.syncOfficialModels().catch(() => {});
                }
                await useModelStore.getState().fetchConfig();
                onRefresh();
              } catch {
                const message = t('accountsHostSwitchFailed');
                notify.error(message);
                finishSwitchFeedback(switchedAccountId, feedbackId, message, 'ERROR');
                await StudioApi.syncHostAccounts().catch(() => []);
                await Promise.all([
                  useOverviewStore.getState().fetchHosts(),
                  refreshHostActiveEmails().catch(() => {}),
                  refreshServingState(),
                ]);
                onRefresh();
              } finally {
                setSwitchingAccountId(null);
              }
            }}
            onDismiss={() => {
              setShowSwitchModal(false);
              setAccountToSwitch(null);
            }}
          />
        );
      })()}

      {isDebugMode && debugAccount && accounts.some((acc) => acc.id === debugAccount.id) && (
        <AccountAPIDebugDialog
          key={debugAccount.id}
          accountId={debugAccount.id}
          accountEmail={isPrivacyMode ? maskEmail(debugAccount.email) : debugAccount.email}
          onDismiss={() => setDebugAccount(null)}
        />
      )}

      {/* 异常诊断弹窗 */}
      {showAnomalyModal && accountForAnomaly && (
        <AccountAnomalyDialog
          anomaly={
            resolveAccountAnomaly(
              toUiModel(accountForAnomaly),
              quotas[accountForAnomaly.id],
              s
            ) || {
              badgeLabel: '异常',
              title: '账号异常',
              rawError: accountForAnomaly.last_error_message || '未知异常',
              suggestion: '请尝试重新授权或刷新配额。',
            }
          }
          accountEmail={accountForAnomaly.profile?.email || accountForAnomaly.id}
          onDismiss={() => {
            setShowAnomalyModal(false);
            setAccountForAnomaly(null);
          }}
          onRefresh={() => {
            if (accountForAnomaly) handleRefreshSingleAccount(accountForAnomaly.id);
          }}
        />
      )}

      {/* 单账号标签编辑弹窗 */}
      {showTagsModal && accountForTags && (
        <AccountTagsDialog
          account={accountForTags}
          allAvailableTags={allAvailableTags}
          onDismiss={() => {
            setShowTagsModal(false);
            setAccountForTags(null);
          }}
          onSave={async (tags, note) => {
            for (const tag of tags) {
              await StudioApi.createCustomTag(tag).catch(() => {});
            }
            await StudioApi.updateAccountTags(accountForTags.id, tags, note || '');
            setShowTagsModal(false);
            setAccountForTags(null);
            notify.success(t('accountsTagSaveSuccess' as never) || '标签更新成功');
            onRefresh();
          }}
        />
      )}

      {/* 全局标签管理弹窗 (1:1 对齐 CMP ManageAccountTagsDialog) */}
      {showManageTagsModal && (
        <ManageAccountTagsDialog
          open={showManageTagsModal}
          onClose={() => setShowManageTagsModal(false)}
          tags={allAvailableTags}
          tagCounts={tagCounts}
          onCreateTag={async (tag) => {
            await StudioApi.createCustomTag(tag);
            await useAccountStore.getState().fetchCustomTags();
            onRefresh();
          }}
          onRenameTag={async (oldTag, newTag) => {
            await StudioApi.renameCustomTag(oldTag, newTag);
            if (selectedTag === oldTag) {
              setSelectedTag(newTag.trim());
            }
            await useAccountStore.getState().fetchCustomTags();
            onRefresh();
          }}
          onDeleteTag={async (tag) => {
            await StudioApi.deleteCustomTag(tag);
            if (selectedTag === tag) {
              setSelectedTag(null);
            }
            await useAccountStore.getState().fetchCustomTags();
            onRefresh();
          }}
          isDark={isDark}
        />
      )}

      {/* 单账号代理配置弹窗 */}
      {showProxyModal && accountForProxy && (
        <AccountProxyConfigDialog
          account={accountForProxy}
          onDismiss={() => {
            setShowProxyModal(false);
            setAccountForProxy(null);
          }}
          onSave={async (cfg) => {
            await StudioApi.updateAccountProxyConfig(accountForProxy.id, cfg);
            setShowProxyModal(false);
            setAccountForProxy(null);
            onRefresh();
          }}
        />
      )}

      {/* 三步唤醒向导弹窗 */}
      {showWakeModal && (
        <AccountWakeDialog
          accounts={accounts}
          quotas={quotas}
          isPrivacyMode={isPrivacyMode}
          initialSelectedAccountId={wakeAccountId}
          onDismiss={() => {
            setShowWakeModal(false);
            setWakeAccountId(null);
            onRefresh();
          }}
        />
      )}

      {/* 自动换号与接力配置弹窗 */}
      {showRelayConfigModal && (
        <AccountPoolRelayConfigDialog
          open={showRelayConfigModal}
          onClose={() => setShowRelayConfigModal(false)}
          config={relayConfig}
          configRevision={configRevision}
          onRefreshConfig={refreshRelayConfig}
          accounts={accounts}
          quotas={quotas}
          topRelayAccounts={topRelayAccounts}
          previewGroup={relayPreviewGroup}
          onPreviewGroupChange={setRelayPreviewGroup}
          activeHostEmails={Object.values(resolvedHostEmails)}
          isPrivacyMode={isPrivacyMode}
          onSave={saveRelayConfig}
          isDark={isDark}
        />
      )}

      {/* 配额自动刷新周期弹窗 (真实持久化至 config.v2.json) */}
      {showQuotaRefreshModal && (
        <QuotaRefreshConfigDialog
          open={showQuotaRefreshModal}
          onClose={() => setShowQuotaRefreshModal(false)}
          enabled={quotaAutoRefreshEnabled}
          activeIntervalSeconds={quotaActiveIntervalSeconds}
          backgroundIntervalSeconds={quotaBackgroundIntervalSeconds}
          onSave={async (cfg) => {
            await StudioApi.updateQuotaRefreshConfig(
              cfg.enabled,
              cfg.activeIntervalSeconds,
              cfg.backgroundIntervalSeconds
            );
            await useModelStore.getState().fetchConfig();
            notify.success(t('accountsQuotaRefreshConfigSaved' as never) || '配额刷新设置已更新并生效');
          }}
          isDark={isDark}
        />
      )}

      {/* Claude 权限批量筛查弹窗 */}
      {showClaudeScreeningModal && (
        <ClaudeScreeningDialog
          accounts={targetScopeAccounts}
          isPrivacyMode={isPrivacyMode}
          initialSelectedAccountId={claudeScreeningAccountId}
          onDismiss={() => {
            setShowClaudeScreeningModal(false);
            setClaudeScreeningAccountId(null);
          }}
          onApplied={() => {
            onRefresh();
          }}
        />
      )}
      </React.Suspense>
    </div>
  );
};
